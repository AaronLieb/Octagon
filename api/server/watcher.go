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

const watcherStale = 30 * time.Second

// watcherStatus is what `octagon stream watch` says it sees.
type watcherStatus struct {
	StreamID int `json:"streamId"`
	SetID    int `json:"setId"`
	// Swapped means entrant 1 plays on the right of the screen.
	Swapped bool `json:"swapped"`
	// Stocks, Characters and Percents are left side first.
	Playing    bool      `json:"playing"`
	Stocks     [2]int    `json:"stocks"`
	Characters [2]string `json:"characters"` // start.gg names, "" if unknown
	// Percents are -1 if not shown.
	Percents [2]int     `json:"percents"`
	Started  *time.Time `json:"started,omitempty"`
	// Games are the winners so far, 1 or 2.
	Games []int `json:"games"`
	// Lengths are in seconds, 0 if the game wasn't seen.
	Lengths []int  `json:"lengths"`
	Problem string `json:"problem,omitempty"`
	// Unsure is the game whose end the watcher couldn't make out, 0 for none.
	Unsure   int       `json:"unsure,omitempty"`
	Retrying *retrying `json:"retrying,omitempty"`
	// Clips are the last set's, in the order they happened, kept until the watcher takes on the next set.
	Clips     []clipInfo `json:"clips"`
	ClipsOf   int        `json:"clipsOf,omitempty"`
	Replaying bool       `json:"replaying,omitempty"`
	// CheckSides is set when the characters don't tell the sides and no TO has said.
	CheckSides bool      `json:"checkSides,omitempty"`
	At         time.Time `json:"at"`
}

type clipInfo struct {
	ID      int       `json:"id"`
	Game    int       `json:"game"`
	Caption string    `json:"caption"`
	Seconds int       `json:"seconds"`
	At      time.Time `json:"at"`
	// Kind is "stock", "game" or "combo": empty from an older watcher, which sends none of what follows.
	Kind    string `json:"kind,omitempty"`
	Entrant int    `json:"entrant,omitempty"`
	// Dealt and KOPercent are -1 if unknown.
	Dealt       int  `json:"dealt"`
	KOPercent   int  `json:"koPercent"`
	KOEstimated bool `json:"koEstimated,omitempty"`
	StringMs    int  `json:"stringMs"`
	InGame      int  `json:"inGame"` // seconds
}

type retrying struct {
	Since time.Time `json:"since"`
	Tries int       `json:"tries"`
	Error string    `json:"error"`
}

// watchers is kept in memory only, so a restart loses swaps and replay answers.
type watchers struct {
	mu       sync.Mutex
	statuses map[int]watcherStatus // by stream
	swapped  map[int]bool          // by set
	replayed map[int]int           // by set
	picked   map[int][]int         // by stream, until the watcher hears
	cleared  map[int]int           // by stream, until the watcher hears
	players  map[int][2]int        // by set
	guessed  map[int]sides         // by set
	now      func() time.Time
}

type sides struct {
	swapped, sure bool
}

func newWatchers() *watchers {
	return &watchers{
		statuses: map[int]watcherStatus{}, swapped: map[int]bool{}, replayed: map[int]int{}, picked: map[int][]int{}, cleared: map[int]int{},
		players: map[int][2]int{}, guessed: map[int]sides{}, now: time.Now,
	}
}

func (w *watchers) onStream(setID int, players [2]int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.players[setID] = players
}

// guess is only worked out until the set's first game counts: after that the sides stay unless a TO swaps them.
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

type watcherAnswer struct {
	Swapped bool `json:"swapped"`
	// Replayed is a game a TO said was replayed, so didn't count: 0 for none.
	Replayed int `json:"replayed,omitempty"`
	// Play and Clear are each sent once.
	Play  []int `json:"play,omitempty"`
	Clear int   `json:"clear,omitempty"`
}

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
		// Only once a game is on, as the VS screen comes first.
		s.CheckSides = !g.sure && (s.Playing || len(s.Games) > 0)
	}
	replayed := w.replayed[s.SetID]
	if s.Unsure != 0 && s.Unsure == replayed {
		s.Unsure, s.Problem = 0, ""
	}
	clear := w.cleared[s.StreamID]
	delete(w.cleared, s.StreamID)
	if clear != 0 && s.ClipsOf == clear {
		// Sent before the watcher heard of the clear.
		s.Clips, s.ClipsOf = nil, 0
	}
	w.statuses[s.StreamID] = s
	play := w.picked[s.StreamID]
	delete(w.picked, s.StreamID)
	c.JSON(http.StatusOK, watcherAnswer{Swapped: s.Swapped, Replayed: replayed, Play: play, Clear: clear})
}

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

func (w *watchers) status(streamID int) (watcherStatus, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.statuses[streamID]
	return s, ok && w.now().Sub(s.At) < watcherStale
}

// sides returns whether entrant 1 is on the right: as a TO last said, else as the watcher has it.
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
