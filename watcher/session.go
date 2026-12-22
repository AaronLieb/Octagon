package watcher

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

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

// defaultBestOf is how many games a set is the best of until the Octagon API
// says otherwise.
const defaultBestOf = 5

// Set is a set on the watcher's stream.
type Set struct {
	ID                 int
	Entrant1, Entrant2 int
	Player1, Player2   string
	// BestOf is how many games the set is the best of: 3 or 5.
	BestOf int
}

// Settings are what a TO has said about the set on stream.
type Settings struct {
	// Swapped means entrant 1 is on the right of the screen.
	Swapped bool
	// BestOf is how many games the set is the best of, 0 if unknown.
	BestOf int
}

// ErrReported means start.gg already has the set as finished, such as when a
// TO reported it by hand.
var ErrReported = errors.New("the set has already been reported")

// Octagon is the Octagon API the watcher reports through.
type Octagon interface {
	// OnStream returns the set being played on the stream, or next to be, if any.
	OnStream(ctx context.Context) (Set, bool, error)
	// Progress returns the winners (1 or 2, for entrant 1 or 2) of the games
	// saved on a set so far.
	Progress(ctx context.Context, set Set) (winners []int, err error)
	// Save saves a set's games so far, or with final reports the set.
	Save(ctx context.Context, set Set, winners []int, final bool) error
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
	Games    []int  `json:"games"`
	Problem  string `json:"problem,omitempty"`
}

// Session reports the sets played on one stream from the events of its games.
type Session struct {
	api      Octagon
	clipper  Clipper // nil for no clips
	streamID int

	set     *Set // the set being reported, nil for none
	bestOf  int
	winners []int // in entrant terms: 1 or 2
	sides   []int // the side of the screen each game's winner played on, -1 if it was saved before
	swapped bool  // entrant 1 is on the right
	problem string
	done    bool // the set has been reported
	pending bool // a save start.gg failed, to retry

	playing bool
	stocks  [2]int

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
			s.playing, s.stocks = true, [2]int{e.Stocks, e.Stocks}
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
				s.problem = fmt.Sprintf("Game %d: %s. Report this set by hand.", len(s.winners)+1, e.Reason)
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
		s.set, s.winners, s.sides, s.done = nil, nil, nil, false
		s.problem = "No set is on this stream on start.gg: put one on it to report this game."
		return
	}
	if s.set != nil && s.set.ID == set.ID && !s.done {
		return
	}
	winners, err := s.api.Progress(ctx, set)
	if err != nil {
		log.Warn("Couldn't read the set's saved games", "set", set.ID, "err", err)
		s.set, s.winners, s.sides = nil, nil, nil
		s.problem = "Couldn't read the games saved on the set on stream: this game won't be reported."
		return
	}
	s.set, s.winners, s.bestOf = &set, winners, set.BestOf
	if s.bestOf == 0 {
		s.bestOf = defaultBestOf
	}
	s.sides = make([]int, len(winners))
	for i := range s.sides {
		s.sides[i] = -1
	}
	s.swapped, s.done, s.pending, s.problem = false, false, false, ""
	s.mu.Lock()
	s.clips = nil
	s.mu.Unlock()
	log.Info("Watching set", "set", set.ID, "left", set.Player1, "right", set.Player2, "games", winners, "bestOf", s.bestOf)
}

// won records a game's winner and saves it, or reports the set once someone
// has won it.
func (s *Session) won(ctx context.Context, e Event) {
	if s.set == nil || s.done || s.problem != "" {
		return
	}
	s.winners = append(s.winners, s.entrant(e.Side))
	s.sides = append(s.sides, e.Side)
	log.Info("Game won", "set", s.set.ID, "entrant", s.winners[len(s.winners)-1], "games", s.winners)
	s.save(ctx, e.At)
}

// entrant is 1 or 2, the entrant playing on a side of the screen.
func (s *Session) entrant(side int) int {
	if (side == 0) != s.swapped {
		return 1
	}
	return 2
}

// over reports whether someone has won the set.
func (s *Session) over() bool {
	var wins [3]int
	for _, w := range s.winners {
		wins[w]++
	}
	return max(wins[1], wins[2]) > s.bestOf/2
}

func (s *Session) save(ctx context.Context, now time.Time) {
	final := s.over()
	err := s.api.Save(ctx, *s.set, s.winners, final)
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
			log.Info("Set reported", "set", s.set.ID, "games", s.winners)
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
// swap of the players' sides or change of the set's length.
func (s *Session) status(ctx context.Context, now time.Time) {
	st := Status{StreamID: s.streamID, Swapped: s.swapped, Playing: s.playing, Stocks: s.stocks, Games: s.winners, Problem: s.problem}
	if s.set != nil {
		st.SetID = s.set.ID
	}
	settings, err := s.api.Status(ctx, st)
	if err != nil {
		log.Debug("Couldn't send the watcher's status", "err", err)
		return
	}
	if s.set == nil {
		return
	}
	if settings.BestOf != 0 && settings.BestOf != s.bestOf {
		s.bestOf = settings.BestOf
		log.Info("Set length changed", "set", s.set.ID, "bestOf", s.bestOf)
		// A best of 3 that is now won is reported.
		if !s.done && s.problem == "" && s.over() {
			s.save(ctx, now)
		}
	}
	if settings.Swapped == s.swapped {
		return
	}
	s.swapped = settings.Swapped
	changed := false
	for i, side := range s.sides {
		if side >= 0 && s.winners[i] != s.entrant(side) {
			s.winners[i] = s.entrant(side)
			changed = true
		}
	}
	if !changed {
		return
	}
	log.Info("Players swapped sides", "set", s.set.ID, "games", s.winners)
	if s.done {
		s.problem = "The players were swapped after the set was reported: correct it by hand."
		return
	}
	if s.problem == "" {
		s.save(ctx, now)
	}
}
