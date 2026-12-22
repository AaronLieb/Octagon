package watcher

import (
	"context"
	"errors"
	"fmt"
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
	Play(files []string) error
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
	Games      []int     `json:"games"`
	Problem    string    `json:"problem,omitempty"`
}

// Session reports the sets played on one stream from the events of its games.
type Session struct {
	api      Octagon
	clipper  Clipper // nil for no clips
	streamID int

	set     *Set // the set being reported, nil for none
	games   []Game
	sides   []int    // the side of the screen each game's winner played on, -1 if it was saved before
	left    [][2]int // the stocks each side had left at the end of each game, as the watcher saw
	chars   [][2]int // each game's fighters on each side, 0 if unknown
	swapped bool     // entrant 1 is on the right
	problem string
	done    bool // the set has been reported
	pending bool // a save start.gg failed, to retry

	playing  bool
	stocks   [2]int
	fighters [2]int // the game's fighters on each side, 0 if unknown

	mu      sync.Mutex // guards clips, which are saved in the background
	clips   []string
	clipDue time.Time
	saving  sync.WaitGroup // clips being saved

	lastStatus, lastTry time.Time
}

// NewSession reports what is played on a stream through api, saving and
// playing clips with clipper if it isn't nil.
func NewSession(api Octagon, clipper Clipper, streamID int) *Session {
	return &Session{api: api, clipper: clipper, streamID: streamID}
}

// Handle acts on what happened in the game.
func (s *Session) Handle(ctx context.Context, events []Event) {
	for _, e := range events {
		switch e.Kind {
		case GameStarted:
			s.playing, s.stocks, s.fighters = true, [2]int{e.Stocks, e.Stocks}, e.Characters
			s.adopt(ctx)
		case StockLost:
			s.stocks[e.Side] = e.Stocks
			s.clipSoon(e.At)
		case Spike:
			s.clipSoon(e.At)
		case GameWon:
			s.playing = false
			s.won(ctx, e)
		case Unclear:
			s.playing = false
			if s.set != nil && !s.done && s.problem == "" {
				s.problem = fmt.Sprintf("Game %d: %s. Report this set by hand.", len(s.games)+1, e.Reason)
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
		return
	}
	games, err := s.api.Progress(ctx, set)
	if err != nil {
		log.Warn("Couldn't read the set's saved games", "set", set.ID, "err", err)
		s.set, s.games, s.sides, s.left, s.chars = nil, nil, nil, nil, nil
		s.problem = "Couldn't read the games saved on the set on stream: this game won't be reported."
		return
	}
	s.set, s.games = &set, games
	s.sides, s.left, s.chars = make([]int, len(games)), make([][2]int, len(games)), make([][2]int, len(games))
	for i := range s.sides {
		s.sides[i] = -1
	}
	s.swapped, s.done, s.pending, s.problem = false, false, false, ""
	s.mu.Lock()
	s.clips = nil
	s.mu.Unlock()
	log.Info("Watching set", "set", set.ID, "left", set.Player1, "right", set.Player2, "games", s.winners())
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
func (s *Session) winners() []int {
	out := make([]int, len(s.games))
	for i, g := range s.games {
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
		s.pending = true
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

// clipSoon saves a clip shortly after a moment worth replaying.
func (s *Session) clipSoon(at time.Time) {
	if s.clipper == nil || s.set == nil || s.done {
		return
	}
	s.mu.Lock()
	s.clipDue = at.Add(clipDelay)
	s.mu.Unlock()
}

// playClips plays the set's clips on stream, in the background, once any
// that are due have been saved.
func (s *Session) playClips() {
	if s.clipper == nil {
		return
	}
	go func() {
		s.mu.Lock()
		due := !s.clipDue.IsZero()
		s.clipDue = time.Time{}
		s.mu.Unlock()
		if due {
			s.saveClip()
		}
		s.saving.Wait()
		s.mu.Lock()
		clips := s.clips
		s.clips = nil
		s.mu.Unlock()
		if len(clips) == 0 {
			return
		}
		if err := s.clipper.Play(clips); err != nil {
			log.Warn("Couldn't play the replays", "err", err)
		}
	}()
}

// saveClip saves the replay buffer as a clip of the set.
func (s *Session) saveClip() {
	file, err := s.clipper.Save()
	if err != nil {
		log.Warn("Couldn't save a clip", "err", err)
		return
	}
	s.mu.Lock()
	s.clips = append(s.clips, file)
	s.mu.Unlock()
}

// Tick does what is due at a time: saving a clip, retrying a save, telling
// the stream page what the watcher sees, and between games looking for the
// set on stream.
func (s *Session) Tick(ctx context.Context, now time.Time) {
	s.mu.Lock()
	due := !s.clipDue.IsZero() && !now.Before(s.clipDue)
	if due {
		s.clipDue = time.Time{}
	}
	s.mu.Unlock()
	if due {
		s.saving.Add(1)
		go func() {
			defer s.saving.Done()
			s.saveClip()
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
	st := Status{StreamID: s.streamID, Swapped: s.swapped, Playing: s.playing, Stocks: s.stocks, Games: s.winners(), Problem: s.problem}
	for side, id := range s.fighters {
		st.Characters[side], _ = characters.Name(id)
	}
	if s.set != nil {
		st.SetID = s.set.ID
	}
	settings, err := s.api.Status(ctx, st)
	if err != nil {
		log.Debug("Couldn't send the watcher's status", "err", err)
		return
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
