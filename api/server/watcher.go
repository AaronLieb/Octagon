package server

import (
	"net/http"
	"sync"
	"time"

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
	now      func() time.Time
}

func newWatchers() *watchers {
	return &watchers{statuses: map[int]watcherStatus{}, swapped: map[int]bool{}, now: time.Now}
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
	}
	w.statuses[s.StreamID] = s
	c.JSON(http.StatusOK, gin.H{"swapped": s.Swapped})
}

// list returns the statuses of the watchers running now.
func (w *watchers) list(c *gin.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := []watcherStatus{}
	for _, s := range w.statuses {
		if w.now().Sub(s.At) < watcherStale {
			out = append(out, s)
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"watchers": out})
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
	c.JSON(http.StatusOK, gin.H{"swapped": req.Swapped})
}
