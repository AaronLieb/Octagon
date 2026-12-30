package watcher

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/characters"
	"github.com/charmbracelet/log"
)

const (
	// clipDelay is how long after a stock is lost or a cool moment the replay
	// buffer is saved, so the clip shows the blast too. Another moment within
	// it pushes the save back, so one clip covers both.
	clipDelay = 3 * time.Second
	// koLead and spikeLead are how much of a clip plays before its moment:
	// before the KO, and before the rise began.
	koLead    = 6 * time.Second
	spikeLead = 2 * time.Second
	// stringLead is how much of a KO's clip plays before its string's
	// first hit, and longestClip the most a clip plays: the replay buffer
	// keeps more.
	stringLead  = time.Second
	longestClip = 20 * time.Second
	// statusEvery is how often the watcher tells the stream page what it sees.
	statusEvery = 2 * time.Second
	// retryEvery is how often a report start.gg refused for a passing reason is retried.
	retryEvery = 10 * time.Second
)

// toWin is how many games win a set: every set is taken to be a best of 5.
// One played as a best of 3 is finished by a TO, from the stream page.
const toWin = 3

// Set is a set on the watcher's stream.
type Set struct {
	ID                 int
	Entrant1, Entrant2 int
	Player1, Player2   string
}

// Game is a game of a set.
type Game struct {
	// Winner is 1 or 2, for entrant 1 or 2.
	Winner int
	// Stocks are the stocks entrant 1 and 2 had left, 0 for the loser; both 0
	// if unknown.
	Stocks [2]int
	// P1Char and P2Char are the entrants' characters, by start.gg name, ""
	// if unknown: the ones saved on start.gg for games saved before, kept
	// when they are saved again, and the ones the VS screen named for games
	// the watcher saw.
	P1Char, P2Char string
}

// Settings are what a TO has said about the set on stream.
type Settings struct {
	// Swapped means entrant 1 is on the right of the screen.
	Swapped bool
	// Replayed is a game the watcher wasn't sure of that a TO said was
	// replayed, so didn't count: 0 for none.
	Replayed int
	// Play are clips a TO picked to play on stream, by ID.
	Play []int
	// Clear is a set whose clips a TO deleted, 0 for none.
	Clear int
}

// ErrReported means start.gg already has the set as finished, such as when a
// TO reported it by hand.
var ErrReported = errors.New("the set has already been reported")

// Octagon is the Octagon API the watcher reports through.
type Octagon interface {
	// OnStream returns the set being played on the stream, or next to be, if any.
	OnStream(ctx context.Context) (Set, bool, error)
	// Progress returns the games saved on a set so far.
	Progress(ctx context.Context, set Set) ([]Game, error)
	// Save saves a set's games so far, or with final reports the set.
	Save(ctx context.Context, set Set, games []Game, final bool) error
	// Status tells the stream page what the watcher sees, and returns what a
	// TO has said about the set.
	Status(ctx context.Context, s Status) (Settings, error)
}

// Clipper saves and plays clips of the stream.
type Clipper interface {
	// Save saves the last seconds of the stream and returns the file.
	Save() (string, error)
	// Play plays clips on stream, one after another.
	Play(clips []Clip) error
	// Delete deletes a saved clip.
	Delete(file string) error
}

// Clip is a saved moment of a set.
type Clip struct {
	// ID tells it from the watcher's other clips, for a TO to pick.
	ID int
	// Game is the game of the set it's from, counted from 1.
	Game int
	File string
	// Caption says what it shows, like "GAME 2 · CLUNE TAKES A STOCK".
	Caption string
	// Last is how much of the end of the file shows the moment: a replay
	// buffer keeps more.
	Last time.Duration
	// From is when the moment began: clips play in this order, whatever
	// order they were saved in.
	From time.Time
	Moment
}

// Moment is what a clip shows, for the stream page's timeline.
type Moment struct {
	// Kind is "stock", "game" (the game's last stock) or "combo".
	Kind string
	// Side is the side of the screen of the player who did it: 0 left, 1 right.
	Side int
	// Dealt is the damage of the string, or combo, that led to it: -1 if
	// unknown. KOPercent is the percent a stock was taken at, -1 if unknown
	// or a combo.
	Dealt, KOPercent int
	// KOEstimated is whether the KO's percent, and so Dealt, was estimated:
	// no read was sure of it.
	KOEstimated bool
	// Took is how long the string took, first hit to last.
	Took time.Duration
	// In is how far into the game it happened.
	In time.Duration
}

// Status is what the watcher sees, for the stream page.
type Status struct {
	StreamID int    `json:"streamId"`
	SetID    int    `json:"setId"`
	Swapped  bool   `json:"swapped"`
	Playing  bool   `json:"playing"`
	Stocks   [2]int `json:"stocks"`
	// Characters are the fighters in the game, left then right, by start.gg
	// name: "" if unknown.
	Characters [2]string `json:"characters"`
	// Percents are each side's percent, left then right: -1 if not shown.
	Percents [2]int `json:"percents"`
	// Started is when the game being played started.
	Started *time.Time `json:"started,omitempty"`
	Games   []int      `json:"games"`
	// Lengths are how long each game took, in seconds: 0 for games the
	// watcher didn't see, such as ones saved before it took on the set.
	Lengths []int  `json:"lengths"`
	Problem string `json:"problem,omitempty"`
	// Unsure is the game whose end the watcher couldn't make out, 0 for
	// none. Once a TO reports it, or says it was replayed, it carries on.
	Unsure int `json:"unsure,omitempty"`
	// Retrying is set while start.gg refuses the score for a passing reason.
	Retrying *Retrying `json:"retrying,omitempty"`
	// Clips are the last set's saved clips, in the order they happened, for
	// a TO to play on stream. They stay until the watcher takes on the next
	// set, at its first game.
	Clips []ClipInfo `json:"clips"`
	// ClipsOf is the set the clips are of, 0 for none.
	ClipsOf int `json:"clipsOf,omitempty"`
	// Replaying is set while replays play on stream.
	Replaying bool `json:"replaying,omitempty"`
}

// ClipInfo is a saved clip, as the stream page shows it.
type ClipInfo struct {
	ID      int    `json:"id"`
	Game    int    `json:"game"`
	Caption string `json:"caption"`
	// Seconds is how long it plays.
	Seconds int `json:"seconds"`
	// At is when its moment began.
	At time.Time `json:"at"`
	// Kind is "stock", "game" or "combo".
	Kind string `json:"kind"`
	// Entrant is who did it, 1 or 2, as the sides are now.
	Entrant int `json:"entrant"`
	// Dealt is the damage of the string that led to it, -1 if unknown;
	// KOPercent the percent a stock was taken at, -1 if unknown.
	Dealt     int `json:"dealt"`
	KOPercent int `json:"koPercent"`
	// KOEstimated is whether they were estimated: no read was sure of them.
	KOEstimated bool `json:"koEstimated,omitempty"`
	// StringMs is how long the string took, first hit to last.
	StringMs int `json:"stringMs"`
	// InGame is how many seconds into its game it happened.
	InGame int `json:"inGame"`
}

// Retrying is a save the watcher keeps trying.
type Retrying struct {
	// Since is when the first try failed.
	Since time.Time `json:"since"`
	Tries int       `json:"tries"`
	Error string    `json:"error"`
}

// Session reports the sets played on one stream from the events of its games.
type Session struct {
	// autoPlay plays the set's clips on stream once it is reported (see the const).
	autoPlay bool
	api      Octagon
	clipper  Clipper // nil for no clips
	streamID int

	set     *Set // the set being reported, nil for none
	games   []Game
	sides   []int    // the side of the screen each game's winner played on, -1 if it was saved before
	left    [][2]int // the stocks each side had left at the end of each game, as the watcher saw
	chars   [][2]int // each game's fighters on each side, 0 if unknown
	lengths []int    // how long each game took in seconds, 0 if not seen
	swapped bool     // entrant 1 is on the right
	problem string
	unsure  int  // the game the watcher couldn't make out, 0 for none
	done    bool // the set has been reported
	pending bool // a save start.gg failed, to retry
	retry   Retrying

	playing  bool
	started  time.Time // when the game being played started
	stocks   [2]int
	percents [2]int
	fighters [2]int // the game's fighters on each side, 0 if unknown

	mu      sync.Mutex // guards clips, which are saved in the background
	clips   []Clip
	clipDue time.Time
	next    moment         // what the clip due shows
	saving  sync.WaitGroup // clips being saved
	clipID  int            // the last clip's ID: IDs aren't reused, even for another set
	clipsOf int            // the set the clips are of

	replay    sync.Mutex // held while replays play, so one waits for another
	replaying bool       // guarded by mu

	lastStatus, lastTry time.Time
}

// NewSession reports what is played on a stream through api, saving and
// playing clips with clipper if it isn't nil.
func NewSession(api Octagon, clipper Clipper, streamID int) *Session {
	return &Session{api: api, clipper: clipper, streamID: streamID, autoPlay: autoPlay}
}

// Seen takes each side's percent in the game being played, left then right,
// for the stream page.
func (s *Session) Seen(percents [2]int) { s.percents = percents }

// Handle acts on what happened in the game.
func (s *Session) Handle(ctx context.Context, events []Event) {
	for _, e := range events {
		switch e.Kind {
		case GameStarted:
			s.playing, s.started, s.stocks, s.fighters = true, e.At, [2]int{e.Stocks, e.Stocks}, e.Characters
			s.adopt(ctx)
		case StockLost:
			s.stocks[e.Side] = e.Stocks
			s.clipSoon(e.At, s.knockOut(e))
		case Spike:
			s.clipSoon(e.At, s.combo(e))
		case GameWon, Unclear:
			s.playing = false
			if e.ButtonCheck && s.set != nil && len(s.games) == 0 && s.problem == "" {
				// Players checking their controllers before game 1.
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

// adopt takes on the set on stream when a game starts, unless it is the one
// already being reported.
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

// take starts from games saved on start.gg, which the watcher didn't see.
func (s *Session) take(games []Game) {
	s.games = games
	s.sides, s.left, s.chars, s.lengths = make([]int, len(games)), make([][2]int, len(games)), make([][2]int, len(games)), make([]int, len(games))
	for i := range s.sides {
		s.sides[i] = -1
	}
	s.problem, s.unsure = "", 0
}

// catchUp takes on games a TO saved on the set since the watcher last did,
// as when they reported a game it wasn't sure of: start.gg has the score.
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

// sameWinners reports whether two lists of games have the same winners.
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

// won records a game's winner and saves it, or reports the set once someone
// has won it.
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
}

// entrant is 1 or 2, the entrant playing on a side of the screen.
func (s *Session) entrant(side int) int {
	if (side == 0) != s.swapped {
		return 1
	}
	return 2
}

// watched is game i, which the watcher saw, as the sides now are.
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

// winners are the winners of the set's games, 1 or 2.
func (s *Session) winners() []int { return winners(s.games) }

func winners(games []Game) []int {
	out := make([]int, len(games))
	for i, g := range games {
		out[i] = g.Winner
	}
	return out
}

// over reports whether someone has won the set.
func (s *Session) over() bool {
	var wins [3]int
	for _, g := range s.games {
		wins[g.Winner]++
	}
	return max(wins[1], wins[2]) >= toWin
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

// moment is what a clip shows: the most important moment in it gives its
// caption, and it starts before the first.
type moment struct {
	game    int
	caption string
	rank    int // a game-winning KO 3, a KO 2, a combo 1
	from    time.Time
	Moment
}

// knockOut is the moment a stock was taken.
func (s *Session) knockOut(e Event) moment {
	name, game := s.nameOn(1-e.Side), len(s.games)+1
	from, at := e.At.Add(-koLead), e.At
	m := Moment{Kind: "stock", Side: 1 - e.Side, Dealt: -1, KOPercent: -1}
	if str := e.String; str.On {
		// The KO was when the percent vanished: the stock is counted at the
		// respawn. Show the whole string.
		at = str.KO
		from = earliest(from, str.Start.Add(-stringLead))
		m.Dealt, m.KOPercent, m.Took, m.KOEstimated = str.Dealt(), str.To, str.Last.Sub(str.Start), str.Estimated
	}
	m.In = s.inGame(at)
	if e.Stocks == 0 {
		m.Kind = "game"
		return moment{game, fmt.Sprintf("GAME %d · %s WINS IT", game, name), 3, from, m}
	}
	return moment{game, fmt.Sprintf("GAME %d · %s TAKES A STOCK", game, name), 2, from, m}
}

// combo is the moment a player's percent rose quickly: the other player's.
func (s *Session) combo(e Event) moment {
	game := len(s.games) + 1
	m := Moment{Kind: "combo", Side: 1 - e.Side, Dealt: e.To - e.From, KOPercent: -1, Took: spikeWithin, In: s.inGame(e.At)}
	return moment{game, fmt.Sprintf("GAME %d · %s · %d%% COMBO", game, s.nameOn(1-e.Side), e.To-e.From),
		1, e.At.Add(-spikeWithin - spikeLead), m}
}

// inGame is how far into the game being played a time is.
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

// nameOn is the name of the player on a side of the screen, short enough for
// a caption.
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

// clipSoon saves a clip shortly after a moment worth replaying. A moment
// soon after another joins its clip.
func (s *Session) clipSoon(at time.Time, m moment) {
	if s.clipper == nil || s.set == nil || s.done {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.clipDue.IsZero() && at.After(s.clipDue) {
		// The last clip is overdue, as no tick has saved it: save it now.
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
			// The bigger moment says what the clip is: a combo that ends
			// in a stock is the stock's string.
			s.next.caption, s.next.rank, s.next.Moment = m.caption, m.rank, m.Moment
		}
		if m.from.Before(s.next.from) {
			s.next.from = m.from
		}
	}
	s.clipDue = at.Add(clipDelay)
}

// autoPlay is whether new sessions play a set's clips on stream once it is
// reported. Off for now: it was buggy at a live event. Clips are still saved,
// for a TO to play one.
const autoPlay = false

// playClips plays the set's clips on stream, in the background, once any
// that are due have been saved. Without autoPlay it only saves them.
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
		// They stay, for a TO to play again until the next set.
		s.play(s.savedClips())
	}()
}

// savedClips are the set's clips saved so far, in the order they happened.
func (s *Session) savedClips() []Clip {
	s.mu.Lock()
	defer s.mu.Unlock()
	clips := slices.Clone(s.clips)
	slices.SortStableFunc(clips, func(a, b Clip) int { return a.From.Compare(b.From) })
	return clips
}

// play plays clips on stream, after any playing.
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

// clear deletes a set's clips, as a TO asked: their files too. Clips of a
// moment still to be saved are saved as usual.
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

// pick plays the clips a TO picked, in the background.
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

// dropClips forgets the clips saved so far, and any due.
func (s *Session) dropClips() {
	s.mu.Lock()
	s.clips, s.clipDue = nil, time.Time{}
	s.mu.Unlock()
}

// saveClip saves the replay buffer as a clip of the set, showing m. The
// file ends about when it's saved, at, and keeps at most longestClip.
func (s *Session) saveClip(m moment, at time.Time) {
	m.from = latest(m.from, at.Add(-longestClip))
	file, err := s.clipper.Save()
	if err != nil {
		log.Warn("Couldn't save a clip", "err", err)
		return
	}
	s.mu.Lock()
	s.clipID++
	s.clips = append(s.clips, Clip{ID: s.clipID, Game: m.game, File: file, Caption: m.caption, Last: at.Sub(m.from), From: m.from, Moment: m.Moment})
	s.mu.Unlock()
}

// Tick does what is due at a time: saving a clip, retrying a save, telling
// the stream page what the watcher sees, and between games looking for the
// set on stream.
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
			// The buffer ends now, which can be long after the moment: the
			// game's last stock is counted only once the HUD has gone.
			s.saveClip(next, now)
		}()
	}

	if s.pending && now.Sub(s.lastTry) >= retryEvery {
		s.save(ctx, now)
	}

	if now.Sub(s.lastStatus) >= statusEvery {
		s.lastStatus = now
		s.status(ctx, now)
	}
}

// status tells the stream page what the watcher sees, and picks up a TO's
// swap of the players' sides.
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
			ID: c.ID, Game: c.Game, Caption: c.Caption, Seconds: int(c.Last.Round(time.Second) / time.Second), At: c.From,
			Kind: c.Kind, Entrant: s.entrant(c.Side), Dealt: c.Dealt, KOPercent: c.KOPercent, KOEstimated: c.KOEstimated,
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
