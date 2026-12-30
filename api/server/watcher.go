package server

import (
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/played"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// watcherStale is how long a stream watcher's status is shown after it last
// sent one. It sends one every few seconds while it runs.
const watcherStale = 30 * time.Second

// watcherStatus is what a stream watcher (octagon stream watch) says it sees.
type watcherStatus struct {
	StreamID int `json:"streamId"`
	// SetID is the set it is reporting, 0 for none.
	SetID int `json:"setId"`
	// Swapped means entrant 1 plays on the right of the screen.
	Swapped bool `json:"swapped"`
	// Playing is whether a game is on, and Stocks each side's stocks in it:
	// the left of the screen, then the right.
	Playing bool   `json:"playing"`
	Stocks  [2]int `json:"stocks"`
	// Characters are the fighters in the game, left then right, by
	// start.gg name: "" if unknown.
	Characters [2]string `json:"characters"`
	// Percents are each side's percent, left then right: -1 if not shown.
	Percents [2]int `json:"percents"`
	// Started is when the game being played started.
	Started *time.Time `json:"started,omitempty"`
	// Games are the winners so far, 1 or 2 for entrant 1 or 2.
	Games []int `json:"games"`
	// Lengths are how long each game took in seconds, 0 if it wasn't seen.
	Lengths []int `json:"lengths"`
	// Problem says why it has stopped reporting the set, for a TO to finish.
	Problem string `json:"problem,omitempty"`
	// Unsure is the game whose end the watcher couldn't make out, 0 for none.
	Unsure int `json:"unsure,omitempty"`
	// Retrying is set while start.gg refuses the score for a passing reason.
	Retrying *retrying `json:"retrying,omitempty"`
	// Clips are the last set's saved clips, in the order they happened:
	// they stay until the watcher takes on the next set.
	Clips []clipInfo `json:"clips"`
	// ClipsOf is the set they are of.
	ClipsOf int `json:"clipsOf,omitempty"`
	// Replaying is set while replays play on stream.
	Replaying bool `json:"replaying,omitempty"`
	// CheckSides is set when the characters played don't tell who is on which
	// side, and no TO has said: the stream page asks one to check.
	CheckSides bool      `json:"checkSides,omitempty"`
	At         time.Time `json:"at"`
}

// clipInfo is a clip the watcher saved, for a TO to play on stream.
type clipInfo struct {
	ID      int    `json:"id"`
	Game    int    `json:"game"`
	Caption string `json:"caption"`
	// Seconds is how long it plays.
	Seconds int       `json:"seconds"`
	At      time.Time `json:"at"`
	// Kind is "stock", "game" or "combo": empty from a watcher before the
	// timeline, which sends none of what follows.
	Kind string `json:"kind,omitempty"`
	// Entrant is who did it, 1 or 2.
	Entrant int `json:"entrant,omitempty"`
	// Dealt is the damage of the string before it, -1 if unknown;
	// KOPercent the percent a stock was taken at, -1 if unknown.
	Dealt     int `json:"dealt"`
	KOPercent int `json:"koPercent"`
	// KOEstimated is whether they were estimated: no read was sure of them.
	KOEstimated bool `json:"koEstimated,omitempty"`
	StringMs    int  `json:"stringMs"`
	// InGame is how many seconds into its game it happened.
	InGame int `json:"inGame"`
}

// retrying is a save the watcher keeps trying.
type retrying struct {
	Since time.Time `json:"since"`
	Tries int       `json:"tries"`
	Error string    `json:"error"`
}

// watchers keeps the stream watchers' statuses, and the sides TOs have set.
type watchers struct {
	mu       sync.Mutex
	statuses map[int]watcherStatus // by stream
	swapped  map[int]bool          // by set
	replayed map[int]int           // by set: the game a TO said was replayed
	picked   map[int][]int         // by stream: clips a TO picked to play, until the watcher hears
	cleared  map[int]int           // by stream: a set whose clips a TO deleted, until the watcher hears
	players  map[int][2]int        // by set: its players' start.gg IDs, entrant 1's first
	guessed  map[int]sides         // by set: which way round its characters say the players are
	now      func() time.Time
}

// sides is which way round a set's players are, as their characters say.
type sides struct {
	swapped, sure bool
}

func newWatchers() *watchers {
	return &watchers{
		statuses: map[int]watcherStatus{}, swapped: map[int]bool{}, replayed: map[int]int{}, picked: map[int][]int{}, cleared: map[int]int{},
		players: map[int][2]int{}, guessed: map[int]sides{}, now: time.Now,
	}
}

// onStream notes the players of a set on stream, for the watcher's sides.
func (w *watchers) onStream(setID int, players [2]int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.players[setID] = players
}

// guess works out which way round a set's players are from the characters on
// screen, from what each has played. It's only worked out until the set's
// first game counts: after that the sides stay, unless a TO swaps them.
func (w *watchers) guess(s watcherStatus) (sides, bool) {
	if g, ok := w.guessed[s.SetID]; ok && len(s.Games) > 0 {
		return g, true
	}
	players, ok := w.players[s.SetID]
	if !ok || len(s.Games) > 0 {
		return sides{}, false
	}
	var ids [2]int
	for i, name := range s.Characters {
		ids[i], _ = characters.GetCharacterID(name)
	}
	first, err1 := played.Of(players[0])
	second, err2 := played.Of(players[1])
	if err := errors.Join(err1, err2); err != nil {
		log.Warn("Couldn't read the characters played", "err", err)
	}
	var g sides
	g.swapped, g.sure = played.Sides(first, second, ids[0], ids[1])
	if old, ok := w.guessed[s.SetID]; !ok || old != g {
		log.Info("Sides from the characters", "set", s.SetID, "characters", s.Characters, "swapped", g.swapped, "sure", g.sure)
	}
	w.guessed[s.SetID] = g
	return g, true
}

// watcherAnswer is what a TO has said about the watcher's set.
type watcherAnswer struct {
	// Swapped means entrant 1 plays on the right of the screen.
	Swapped bool `json:"swapped"`
	// Replayed is a game the watcher wasn't sure of that a TO said was
	// replayed, so didn't count: 0 for none.
	Replayed int `json:"replayed,omitempty"`
	// Play are clips a TO picked to play on stream, by ID: each is sent once.
	Play []int `json:"play,omitempty"`
	// Clear is a set whose clips a TO deleted, sent once: 0 for none.
	Clear int `json:"clear,omitempty"`
}

// post takes a watcher's status and answers which way round its set's
// players are, as a TO last said: until one does, as the watcher has them.
func (w *watchers) post(c *gin.Context) {
	var s watcherStatus
	if err := c.ShouldBindJSON(&s); err != nil {
		badRequest(c, err.Error())
		return
	}
	if s.StreamID <= 0 {
		badRequest(c, "unknown stream")
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	s.At = w.now()
	if swapped, ok := w.swapped[s.SetID]; ok && s.SetID != 0 {
		s.Swapped = swapped
	} else if g, ok := w.guess(s); ok && s.SetID != 0 {
		s.Swapped = g.swapped
		// Asked once a game is on: the VS screen comes before.
		s.CheckSides = !g.sure && (s.Playing || len(s.Games) > 0)
	}
	replayed := w.replayed[s.SetID]
	if s.Unsure != 0 && s.Unsure == replayed {
		// Answered: the watcher carries on once it hears.
		s.Unsure, s.Problem = 0, ""
	}
	clear := w.cleared[s.StreamID]
	delete(w.cleared, s.StreamID)
	if clear != 0 && s.ClipsOf == clear {
		// Sent before the watcher heard: they're as good as gone.
		s.Clips, s.ClipsOf = nil, 0
	}
	w.statuses[s.StreamID] = s
	play := w.picked[s.StreamID]
	delete(w.picked, s.StreamID)
	c.JSON(http.StatusOK, watcherAnswer{Swapped: s.Swapped, Replayed: replayed, Play: play, Clear: clear})
}

// active counts the watchers running.
func (w *watchers) active() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, s := range w.statuses {
		if w.now().Sub(s.At) < watcherStale {
			n++
		}
	}
	return n
}

// status returns the status of the watcher on a stream, if one is running.
func (w *watchers) status(streamID int) (watcherStatus, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.statuses[streamID]
	return s, ok && w.now().Sub(s.At) < watcherStale
}

// sides returns whether entrant 1 of a set is on the right of the screen: as
// a TO last said, or else as the stream's watcher has them.
func (w *watchers) sides(streamID, setID int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if swapped, ok := w.swapped[setID]; ok {
		return swapped
	}
	s := w.statuses[streamID]
	return s.SetID == setID && s.Swapped
}

type swapRequest struct {
	SetID   int  `json:"setId"`
	Swapped bool `json:"swapped"`
}

// swap sets which way round a set's players are: Swapped means entrant 1 is
// on the right of the screen. The watcher picks it up with its next status.
func (w *watchers) swap(c *gin.Context) {
	var req swapRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if req.SetID <= 0 {
		badRequest(c, "unknown set")
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.swapped[req.SetID] = req.Swapped
	for id, s := range w.statuses {
		if s.SetID == req.SetID {
			s.Swapped, s.CheckSides = req.Swapped, false
			w.statuses[id] = s
		}
	}
	log.Info("Sides swapped", "set", req.SetID, "swapped", req.Swapped)
	c.JSON(http.StatusOK, gin.H{"swapped": req.Swapped})
}

type replayedRequest struct {
	SetID int `json:"setId"`
	Game  int `json:"game"`
}

// replay says a game the watcher wasn't sure of was replayed, so it didn't
// count and the watcher can carry on. It hears with its next status.
func (w *watchers) replay(c *gin.Context) {
	var req replayedRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if req.SetID <= 0 || req.Game <= 0 {
		badRequest(c, "unknown set or game")
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.replayed[req.SetID] = req.Game
	for id, s := range w.statuses {
		if s.SetID == req.SetID && s.Unsure == req.Game {
			s.Unsure, s.Problem = 0, ""
			w.statuses[id] = s
		}
	}
	log.Info("Game replayed", "set", req.SetID, "game", req.Game)
	c.JSON(http.StatusOK, gin.H{"replayed": req.Game})
}

type playRequest struct {
	StreamID int `json:"streamId"`
	SetID    int `json:"setId"`
	Clip     int `json:"clip"`
}

// play asks a stream's watcher to play one of its clips on stream. It hears
// with its next status, within a few seconds.
func (w *watchers) play(c *gin.Context) {
	var req playRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.statuses[req.StreamID]
	if !ok || w.now().Sub(s.At) >= watcherStale {
		c.JSON(http.StatusConflict, gin.H{"error": "No stream watcher is running on this stream: start octagon stream watch on the stream PC."})
		return
	}
	if s.ClipsOf != req.SetID || !slices.ContainsFunc(s.Clips, func(clip clipInfo) bool { return clip.ID == req.Clip }) {
		c.JSON(http.StatusConflict, gin.H{"error": "The watcher no longer has that clip: it keeps the last set's until the next set starts."})
		return
	}
	if !slices.Contains(w.picked[req.StreamID], req.Clip) {
		w.picked[req.StreamID] = append(w.picked[req.StreamID], req.Clip)
	}
	log.Info("Replay picked", "stream", req.StreamID, "clip", req.Clip)
	c.JSON(http.StatusOK, gin.H{"clip": req.Clip})
}

type clearRequest struct {
	StreamID int `json:"streamId"`
	SetID    int `json:"setId"`
}

// clear asks a stream's watcher to delete a set's clips. They go from the
// stream page at once; the watcher deletes their files with its next status.
func (w *watchers) clear(c *gin.Context) {
	var req clearRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if req.SetID <= 0 {
		badRequest(c, "unknown set")
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.statuses[req.StreamID]
	if !ok || w.now().Sub(s.At) >= watcherStale {
		c.JSON(http.StatusConflict, gin.H{"error": "No stream watcher is running on this stream: start octagon stream watch on the stream PC."})
		return
	}
	if s.ClipsOf == req.SetID {
		s.Clips, s.ClipsOf = nil, 0
		w.statuses[req.StreamID] = s
		delete(w.picked, req.StreamID)
	}
	w.cleared[req.StreamID] = req.SetID
	log.Info("Replays cleared", "stream", req.StreamID, "set", req.SetID)
	c.JSON(http.StatusOK, gin.H{"cleared": req.SetID})
}
