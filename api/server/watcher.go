package server

import (
	"net/http"
	"sync"
	"time"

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
	// Games are the winners so far, 1 or 2 for entrant 1 or 2.
	Games []int `json:"games"`
	// Problem says why it has stopped reporting the set, for a TO to finish.
	Problem string    `json:"problem,omitempty"`
	At      time.Time `json:"at"`
}

// watchers keeps the stream watchers' statuses, and the sides TOs have set.
type watchers struct {
	mu       sync.Mutex
	statuses map[int]watcherStatus // by stream
	swapped  map[int]bool          // by set
	lengths  *setLengths
	now      func() time.Time
}

func newWatchers(lengths *setLengths) *watchers {
	return &watchers{statuses: map[int]watcherStatus{}, swapped: map[int]bool{}, lengths: lengths, now: time.Now}
}

// watcherAnswer is what a TO has said about the watcher's set.
type watcherAnswer struct {
	// Swapped means entrant 1 plays on the right of the screen.
	Swapped bool `json:"swapped"`
	// BestOf is how many games the set is the best of.
	BestOf int `json:"bestOf"`
}

// post takes a watcher's status and answers which way round its set's
// players are, as a TO last said (until one does, as the watcher has them),
// and how many games the set is the best of.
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
	bestOf := defaultBestOf
	if s.SetID != 0 {
		n, err := w.lengths.get(s.SetID)
		if err != nil {
			// The watcher keeps the length it had.
			serverError(c, "read set length", err)
			return
		}
		bestOf = n
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	s.At = w.now()
	if swapped, ok := w.swapped[s.SetID]; ok && s.SetID != 0 {
		s.Swapped = swapped
	}
	w.statuses[s.StreamID] = s
	c.JSON(http.StatusOK, watcherAnswer{Swapped: s.Swapped, BestOf: bestOf})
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
			s.Swapped = req.Swapped
			w.statuses[id] = s
		}
	}
	log.Info("Sides swapped", "set", req.SetID, "swapped", req.Swapped)
	c.JSON(http.StatusOK, gin.H{"swapped": req.Swapped})
}
