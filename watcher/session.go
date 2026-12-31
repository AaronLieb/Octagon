package watcher

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/characters"
	"github.com/charmbracelet/log"
)

const (
	// clipDelay lets the clip show the blast; a moment within it pushes the
	// save back, so one clip covers both.
	clipDelay = 3 * time.Second
	koLead    = 6 * time.Second
	spikeLead = 2 * time.Second
	// longestClip must stay under what OBS's replay buffer keeps.
	stringLead  = time.Second
	longestClip = 20 * time.Second
	// afterMoment is how long a clip runs on after its KO or last hit: long
	// enough to see the blast, short of the dead air after.
	afterMoment = 1500 * time.Millisecond
	// afterGame shows GAME!, which ends about 2 s after the last KO.
	afterGame   = 2 * time.Second
	statusEvery = 2 * time.Second
	retryEvery  = 10 * time.Second
	// cameraAfter counts from when the HUD went, goneAfter before the
	// tracker calls the game.
	cameraAfter = 5 * time.Second
	sceneRetry  = 2 * time.Second
)

// Set is a set on the watcher's stream.
type Set struct {
	ID                 int
	Entrant1, Entrant2 int
	Player1, Player2   string
	// BestOf is 3 or 5, from the API: start.gg's bestOf isn't set by TOs.
	BestOf int
}

// toWin takes a set of unknown length, as from an older API, to be a best of 5.
func (s Set) toWin() int {
	if s.BestOf == 3 {
		return 2
	}
	return 3
}

// Game is a game of a set.
type Game struct {
	// Winner is 1 or 2.
	Winner int
	// Stocks are the stocks each entrant had left; both 0 if unknown.
	Stocks [2]int
	// P1Char and P2Char are start.gg character names, "" if unknown.
	P1Char, P2Char string
}

// Settings are what a TO has said about the set on stream.
type Settings = wire.WatcherAnswer

// ErrReported means start.gg already has the set as finished.
var ErrReported = errors.New("the set has already been reported")

// Octagon is the Octagon API the watcher reports through.
type Octagon interface {
	OnStream(ctx context.Context) (Set, bool, error)
	Progress(ctx context.Context, set Set) ([]Game, error)
	// Save saves a set's games so far, or with final reports it.
	Save(ctx context.Context, set Set, games []Game, final bool) error
	Status(ctx context.Context, s Status) (Settings, error)
}

// Clipper saves and plays clips of the stream.
type Clipper interface {
	Save() (string, error)
	Play(clips []Clip) error
	Delete(file string) error
}

// Scenes switches the stream between the game and the players' camera. Each
// method leaves a scene a TO picked alone.
type Scenes interface {
	ShowCamera() error
	ShowGame() error
}

type shot int

const (
	noShot shot = iota
	cameraShot
	gameShot
)

// Clip is a saved moment of a set.
type Clip struct {
	ID int
	// Game counts from 1.
	Game    int
	File    string
	Caption string
	// Last is how much of the end of the file to play from, and Cut how
	// much of its end to leave off: the clip plays for Last-Cut.
	Last, Cut time.Duration
	// From orders clips, which can be saved out of order.
	From time.Time
	Moment
}

// Moment is what a clip shows, for the stream page's timeline.
type Moment struct {
	Kind wire.ClipKind
	// Side of who did it: 0 left, 1 right.
	Side int
	// Dealt is the damage of the string that led to it, KOPercent the
	// percent of a KO: -1 if unknown or (KOPercent) a combo.
	Dealt, KOPercent int
	// KOEstimated means no read was sure of KOPercent, so of Dealt.
	KOEstimated bool
	Took        time.Duration
	In          time.Duration
}

// Status is what the watcher sees, for the stream page.
type Status = wire.WatcherStatus

// ClipInfo is a saved clip, as the stream page shows it.
type ClipInfo = wire.Clip

// Retrying is a save the watcher keeps trying.
type Retrying = wire.Retrying

// Session reports the sets played on one stream from the events of its games.
type Session struct {
	// autoPlay plays the set's clips on stream once it is reported (see the const).
	autoPlay bool
	api      Octagon
	clipper  Clipper // nil for no clips
	streamID int

	set     *Set
	games   []Game
	sides   []int // each game's winner's side, -1 if saved before the watcher took on the set
	left    [][2]int
	chars   [][2]int // 0 if unknown
	lengths []int    // seconds, 0 if not seen
	swapped bool
	problem string
	unsure  int // 0 for none
	done    bool
	pending bool
	retry   Retrying

	playing  bool
	started  time.Time
	stocks   [2]int
	percents [2]int
	fighters [2]int // 0 if unknown

	mu      sync.Mutex // guards clips, which are saved in the background
	clips   []Clip
	clipDue time.Time
	next    moment
	saving  sync.WaitGroup
	clipID  int // never reused, even for another set
	clipsOf int

	replay    sync.Mutex // held while replays play
	replaying bool       // guarded by mu

	scenes  Scenes // nil to leave the scenes alone
	shot    shot   // the switch still to make
	shotDue time.Time

	lastStatus, lastTry time.Time
}

// NewSession reports a stream's sets through api; clipper may be nil.
func NewSession(api Octagon, clipper Clipper, streamID int) *Session {
	return &Session{api: api, clipper: clipper, streamID: streamID, autoPlay: autoPlay}
}

// UseScenes shows the players' camera between the games of a set.
func (s *Session) UseScenes(scenes Scenes) { s.scenes = scenes }

// Seen takes each side's percent, left then right, for the stream page.
// A rise in the percent of a combo's victim, while its clip is due, means
// the combo goes on, and the clip with it.
func (s *Session) Seen(at time.Time, percents [2]int) {
	s.mu.Lock()
	if side := s.next.onto; !s.clipDue.IsZero() && side >= 0 && s.percents[side] >= 0 && percents[side] > s.percents[side] {
		s.next.until = latest(s.next.until, at.Add(afterMoment))
	}
	s.mu.Unlock()
	s.percents = percents
}

// Handle acts on the game's events.
func (s *Session) Handle(ctx context.Context, events []Event) {
	for _, e := range events {
		switch e.Kind {
		case GameStarted:
			s.playing, s.started, s.stocks, s.fighters = true, e.At, [2]int{e.Stocks, e.Stocks}, e.Characters
			s.switchTo(gameShot, e.At)
			s.switchScene(e.At) // first, as the API can be slow
			s.adopt(ctx)
		case StockLost:
			s.stocks[e.Side] = e.Stocks
			s.clipSoon(e.At, s.knockOut(e))
		case Spike:
			s.clipSoon(e.At, s.combo(e))
		case GameWon, Unclear:
			s.playing = false
			if e.ButtonCheck && s.set != nil && len(s.games) == 0 && s.problem == "" {
				log.Info("Button check: not a game of the set", "set", s.set.ID)
				s.dropClips()
				continue
			}
			if e.Kind == GameWon {
				s.won(ctx, e)
			} else if s.set != nil && !s.done && s.problem == "" {
				s.unsure = len(s.games) + 1
				s.problem = fmt.Sprintf("Game %d: %s", s.unsure, e.Reason)
				if !strings.HasSuffix(s.problem, "?") {
					s.problem += "."
				}
				log.Warn("Stopped reporting the set", "set", s.set.ID, "reason", e.Reason)
			}
		}
	}
}

func (s *Session) adopt(ctx context.Context) {
	set, ok, err := s.api.OnStream(ctx)
	if err != nil {
		log.Warn("Couldn't look up the set on stream", "err", err)
		if s.set == nil {
			s.problem = "Couldn't look up the set on stream: this game won't be reported."
		}
		return
	}
	if !ok {
		s.set, s.games, s.sides, s.left, s.chars, s.done = nil, nil, nil, nil, nil, false
		s.problem = "No set is on this stream on start.gg: put one on it to report this game."
		return
	}
	if s.set != nil && s.set.ID == set.ID && !s.done {
		s.set.BestOf = set.BestOf
		s.catchUp(ctx)
		return
	}
	games, err := s.api.Progress(ctx, set)
	if err != nil {
		log.Warn("Couldn't read the set's saved games", "set", set.ID, "err", err)
		s.set, s.games, s.sides, s.left, s.chars = nil, nil, nil, nil, nil
		s.problem = "Couldn't read the games saved on the set on stream: this game won't be reported."
		return
	}
	s.set = &set
	s.take(games)
	s.swapped, s.done, s.pending = false, false, false
	s.mu.Lock()
	s.clips, s.clipsOf = nil, set.ID
	s.mu.Unlock()
	log.Info("Watching set", "set", set.ID, "left", set.Player1, "right", set.Player2, "games", s.winners())
}

func (s *Session) take(games []Game) {
	s.games = games
	s.sides, s.left, s.chars, s.lengths = make([]int, len(games)), make([][2]int, len(games)), make([][2]int, len(games)), make([]int, len(games))
	for i := range s.sides {
		s.sides[i] = -1
	}
	s.problem, s.unsure = "", 0
}

// catchUp takes on games a TO saved since, as after an unsure game.
func (s *Session) catchUp(ctx context.Context) {
	if s.pending {
		return // the watcher's own score isn't saved yet
	}
	games, err := s.api.Progress(ctx, *s.set)
	if err != nil {
		log.Warn("Couldn't read the set's saved games", "set", s.set.ID, "err", err)
		return
	}
	if sameWinners(games, s.games) {
		return
	}
	log.Info("Taking on the games a TO saved", "set", s.set.ID, "games", winners(games))
	s.take(games)
}

func sameWinners(a, b []Game) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Winner != b[i].Winner {
			return false
		}
	}
	return true
}

func (s *Session) won(ctx context.Context, e Event) {
	if s.set == nil || s.done || s.problem != "" {
		return
	}
	var left [2]int
	left[e.Side] = e.Stocks
	if e.OnTime {
		left[1-e.Side] = e.LoserStocks
	}
	s.sides = append(s.sides, e.Side)
	s.left = append(s.left, left)
	s.chars = append(s.chars, s.fighters)
	s.lengths = append(s.lengths, int(e.At.Sub(s.started).Round(time.Second)/time.Second))
	s.games = append(s.games, s.watched(len(s.games)))
	log.Info("Game won", "set", s.set.ID, "entrant", s.games[len(s.games)-1].Winner, "stocks", left, "onTime", e.OnTime, "games", s.winners())
	s.save(ctx, e.At)
	if !s.done && !s.over() {
		s.switchTo(cameraShot, e.At.Add(cameraAfter-goneAfter))
	}
}

func (s *Session) switchTo(to shot, due time.Time) {
	if s.scenes != nil {
		s.shot, s.shotDue = to, due
	}
}

// switchScene makes the switch that is due. Replays go back to the scene they
// came from when they end, so it waits for them.
func (s *Session) switchScene(now time.Time) {
	if s.shot == noShot || now.Before(s.shotDue) {
		return
	}
	if s.shot == cameraShot && (s.done || s.over()) {
		s.shot = noShot // a TO ended the set since
		return
	}
	if !s.replay.TryLock() {
		return
	}
	defer s.replay.Unlock()
	show := s.scenes.ShowGame
	if s.shot == cameraShot {
		show = s.scenes.ShowCamera
	}
	if err := show(); err != nil {
		log.Warn("Couldn't switch scenes; will try again: or switch in OBS", "err", err)
		s.shotDue = now.Add(sceneRetry)
		return
	}
	s.shot = noShot
}

func (s *Session) entrant(side int) int {
	if (side == 0) != s.swapped {
		return 1
	}
	return 2
}

// watched is game i as the sides now are.
func (s *Session) watched(i int) Game {
	g := Game{Winner: s.entrant(s.sides[i])}
	for side, n := range s.left[i] {
		g.Stocks[s.entrant(side)-1] = n
	}
	for side, id := range s.chars[i] {
		name, _ := characters.Name(id)
		if s.entrant(side) == 1 {
			g.P1Char = name
		} else {
			g.P2Char = name
		}
	}
	return g
}

func (s *Session) winners() []wire.Entrant { return winners(s.games) }

func winners(games []Game) []wire.Entrant {
	out := make([]wire.Entrant, len(games))
	for i, g := range games {
		out[i] = wire.Entrant(g.Winner)
	}
	return out
}

func (s *Session) over() bool {
	var wins [3]int
	for _, g := range s.games {
		wins[g.Winner]++
	}
	return max(wins[1], wins[2]) >= s.set.toWin()
}

func (s *Session) save(ctx context.Context, now time.Time) {
	final := s.over()
	err := s.api.Save(ctx, *s.set, s.games, final)
	s.lastTry = now
	switch {
	case errors.Is(err, ErrReported):
		s.done, s.pending = true, false
		s.problem = "A TO has reported this set, so the watcher has stopped."
	case err != nil:
		if !s.pending {
			s.retry = Retrying{Since: now}
		}
		s.pending = true
		s.retry.Tries++
		s.retry.Error = err.Error()
		log.Warn("Couldn't save the score; will try again", "set", s.set.ID, "err", err)
	default:
		s.pending = false
		if final {
			s.done = true
			log.Info("Set reported", "set", s.set.ID, "games", s.winners())
			s.playClips()
		}
	}
}

// playTo takes what a TO said the set is played to, 0 for nothing, and reports the set if that ends it.
func (s *Session) playTo(ctx context.Context, bestOf int, now time.Time) {
	if s.set == nil || bestOf == 0 || bestOf == s.set.BestOf {
		return
	}
	s.set.BestOf = bestOf
	log.Info("A TO says how many games the set is", "set", s.set.ID, "bestOf", bestOf)
	if !s.done && !s.pending && s.problem == "" && len(s.games) > 0 && s.over() {
		s.save(ctx, now)
	}
}

// moment is what a clip shows: its biggest moment gives the caption.
type moment struct {
	game    int
	caption string
	rank    int // a game-winning KO 3, a KO 2, a combo 1
	// from and until are when the clip starts and ends.
	from, until time.Time
	// onto is the side whose percent rising pushes until back, -1 for none.
	onto int
	Moment
}

func (s *Session) knockOut(e Event) moment {
	name, game := s.nameOn(1-e.Side), len(s.games)+1
	from, at := e.At.Add(-koLead), e.At
	m := Moment{Kind: wire.ClipStock, Side: 1 - e.Side, Dealt: -1, KOPercent: -1}
	if str := e.String; str.On {
		// The stock is counted at the respawn, after the KO.
		at = str.KO
		from = earliest(from, str.Start.Add(-stringLead))
		m.Dealt, m.KOPercent, m.Took, m.KOEstimated = str.Dealt(), str.To, str.Last.Sub(str.Start), str.Estimated
	}
	m.In = s.inGame(at)
	if e.Stocks == 0 {
		m.Kind = wire.ClipGame
		return moment{game, fmt.Sprintf("GAME %d · %s WINS IT", game, name), 3, from, at.Add(afterGame), -1, m}
	}
	return moment{game, fmt.Sprintf("GAME %d · %s TAKES A STOCK", game, name), 2, from, at.Add(afterMoment), -1, m}
}

// combo credits a spike in one side's percent to the other side.
func (s *Session) combo(e Event) moment {
	game := len(s.games) + 1
	m := Moment{Kind: wire.ClipCombo, Side: 1 - e.Side, Dealt: e.To - e.From, KOPercent: -1, Took: spikeWithin, In: s.inGame(e.At)}
	return moment{game, fmt.Sprintf("GAME %d · %s · %d%% COMBO", game, s.nameOn(1-e.Side), e.To-e.From),
		1, e.At.Add(-spikeWithin - spikeLead), e.At.Add(afterMoment), e.Side, m}
}

func (s *Session) inGame(at time.Time) time.Duration {
	if s.started.IsZero() || at.Before(s.started) {
		return 0
	}
	return at.Sub(s.started)
}

func earliest(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func (s *Session) nameOn(side int) string {
	name := ""
	if s.set != nil {
		name = s.set.Player1
		if (side == 1) != s.swapped {
			name = s.set.Player2
		}
	}
	if name == "" {
		name = [2]string{"LEFT", "RIGHT"}[side]
	}
	if r := []rune(strings.ToUpper(name)); len(r) > 14 {
		name = string(r[:13]) + "…"
	}
	return strings.ToUpper(name)
}

func (s *Session) clipSoon(at time.Time, m moment) {
	if s.clipper == nil || s.set == nil || s.done {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.clipDue.IsZero() && at.After(s.clipDue) {
		overdue := s.next
		s.saving.Add(1)
		go func() {
			defer s.saving.Done()
			s.saveClip(overdue, at)
		}()
		s.clipDue = time.Time{}
	}
	if s.clipDue.IsZero() {
		s.next = m
	} else {
		if m.rank >= s.next.rank {
			s.next.caption, s.next.rank, s.next.Moment = m.caption, m.rank, m.Moment
		}
		if m.from.Before(s.next.from) {
			s.next.from = m.from
		}
		s.next.until = latest(s.next.until, m.until)
		s.next.onto = m.onto
	}
	s.clipDue = at.Add(clipDelay)
}

// autoPlay is off: playing clips by itself was buggy live, so a TO picks them.
const autoPlay = false

// playClips saves any clip due and, with autoPlay, plays the set's clips.
func (s *Session) playClips() {
	if s.clipper == nil {
		return
	}
	go func() {
		s.mu.Lock()
		due, next, at := !s.clipDue.IsZero(), s.next, s.clipDue
		s.clipDue = time.Time{}
		s.mu.Unlock()
		if due {
			s.saveClip(next, at)
		}
		s.saving.Wait()
		if !s.autoPlay {
			return
		}
		s.play(s.savedClips())
	}()
}

func (s *Session) savedClips() []Clip {
	s.mu.Lock()
	defer s.mu.Unlock()
	clips := slices.Clone(s.clips)
	slices.SortStableFunc(clips, func(a, b Clip) int { return a.From.Compare(b.From) })
	return clips
}

func (s *Session) play(clips []Clip) {
	if len(clips) == 0 {
		return
	}
	s.replay.Lock()
	defer s.replay.Unlock()
	s.mu.Lock()
	s.replaying = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.replaying = false
		s.mu.Unlock()
	}()
	if err := s.clipper.Play(clips); err != nil {
		log.Warn("Couldn't play the replays", "err", err)
	}
}

// clear deletes a set's clips and files; a clip still due is saved as usual.
func (s *Session) clear(setID int) {
	if setID == 0 || s.clipper == nil {
		return
	}
	s.mu.Lock()
	if s.clipsOf != setID {
		s.mu.Unlock()
		return
	}
	clips := s.clips
	s.clips = nil
	s.mu.Unlock()
	for _, c := range clips {
		if err := s.clipper.Delete(c.File); err != nil {
			log.Warn("Couldn't delete a clip", "file", c.File, "err", err)
		}
	}
	log.Info("A TO deleted the set's replays", "set", setID, "clips", len(clips))
}

func (s *Session) pick(ids []int) {
	if s.clipper == nil || len(ids) == 0 {
		return
	}
	var clips []Clip
	for _, id := range ids {
		for _, c := range s.savedClips() {
			if c.ID == id {
				clips = append(clips, c)
			}
		}
	}
	if len(clips) == 0 {
		log.Warn("A TO picked a clip the watcher doesn't have", "clips", ids)
		return
	}
	log.Info("Playing a replay a TO picked", "caption", clips[0].Caption)
	go s.play(clips)
}

func (s *Session) dropClips() {
	s.mu.Lock()
	s.clips, s.clipDue = nil, time.Time{}
	s.mu.Unlock()
}

// saveClip saves the replay buffer, which ends about at.
func (s *Session) saveClip(m moment, at time.Time) {
	m.from = latest(m.from, at.Add(-longestClip))
	file, err := s.clipper.Save()
	if err != nil {
		log.Warn("Couldn't save a clip", "err", err)
		return
	}
	s.mu.Lock()
	s.clipID++
	s.clips = append(s.clips, Clip{ID: s.clipID, Game: m.game, File: file, Caption: m.caption,
		Last: at.Sub(m.from), Cut: cutAfter(m.from, m.until, at), From: m.from, Moment: m.Moment})
	s.mu.Unlock()
}

// cutAfter is how much of the end of a replay saved at saved to leave off,
// so it ends at until: 0 if the moment was over before the replay starts.
func cutAfter(from, until, saved time.Time) time.Duration {
	if until.Before(from) || !until.Before(saved) {
		return 0
	}
	return saved.Sub(until)
}

// Tick saves due clips, retries saves, switches scenes and sends the status.
func (s *Session) Tick(ctx context.Context, now time.Time) {
	s.mu.Lock()
	due, next := !s.clipDue.IsZero() && !now.Before(s.clipDue), s.next
	if due {
		s.clipDue = time.Time{}
	}
	s.mu.Unlock()
	if due {
		s.saving.Add(1)
		go func() {
			defer s.saving.Done()
			// Can be long after the moment: a last stock counts once the HUD goes.
			s.saveClip(next, now)
		}()
	}

	if s.pending && now.Sub(s.lastTry) >= retryEvery {
		s.save(ctx, now)
	}
	s.switchScene(now)

	if now.Sub(s.lastStatus) >= statusEvery {
		s.lastStatus = now
		s.status(ctx, now)
	}
}

func (s *Session) status(ctx context.Context, now time.Time) {
	st := Status{
		StreamID: s.streamID, Swapped: s.swapped, Playing: s.playing, Stocks: s.stocks, Percents: [2]int{-1, -1},
		Games: s.winners(), Lengths: append([]int{}, s.lengths...), Problem: s.problem, Unsure: s.unsure,
	}
	if s.playing {
		st.Percents = s.percents
		started := s.started
		st.Started = &started
	}
	for side, id := range s.fighters {
		st.Characters[side], _ = characters.Name(id)
	}
	if s.pending {
		retry := s.retry
		st.Retrying = &retry
	}
	if s.set != nil {
		st.SetID = s.set.ID
	}
	st.Clips = []ClipInfo{}
	for _, c := range s.savedClips() {
		st.Clips = append(st.Clips, ClipInfo{
			ID: c.ID, Game: c.Game, Caption: c.Caption, Seconds: int((c.Last - c.Cut).Round(time.Second) / time.Second), At: c.From,
			Kind: c.Kind, Entrant: wire.Entrant(s.entrant(c.Side)), Dealt: c.Dealt, KOPercent: c.KOPercent, KOEstimated: c.KOEstimated,
			StringMs: int(c.Took.Milliseconds()), InGame: int(c.In.Round(time.Second) / time.Second),
		})
	}
	s.mu.Lock()
	st.Replaying = s.replaying
	if len(st.Clips) > 0 {
		st.ClipsOf = s.clipsOf
	}
	s.mu.Unlock()
	settings, err := s.api.Status(ctx, st)
	if err != nil {
		log.Debug("Couldn't send the watcher's status", "err", err)
		return
	}
	s.clear(settings.Clear)
	s.pick(settings.Play)
	if s.unsure != 0 && settings.Replayed == s.unsure {
		log.Info("A TO says the game was replayed; carrying on", "set", s.set.ID, "game", s.unsure)
		s.problem, s.unsure = "", 0
	}
	s.playTo(ctx, settings.BestOf, now)
	if s.set == nil || settings.Swapped == s.swapped {
		return
	}
	s.swapped = settings.Swapped
	changed := false
	for i, side := range s.sides {
		if side >= 0 && s.games[i] != s.watched(i) {
			s.games[i] = s.watched(i)
			changed = true
		}
	}
	if !changed {
		return
	}
	log.Info("Players swapped sides", "set", s.set.ID, "games", s.winners())
	if s.done {
		s.problem = "The players were swapped after the set was reported: correct it by hand."
		return
	}
	if s.problem == "" {
		s.save(ctx, now)
	}
}
