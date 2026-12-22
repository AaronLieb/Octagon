package server

import (
	"context"
	"net/http"
	"strconv"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// streamHandler serves the stream page, and the stream watcher.
type streamHandler struct {
	sets     *setsHandler
	watchers *watchers
	lengths  *setLengths
}

// streamSet is a set as the stream page shows it.
type streamSet struct {
	setResponse
	// BestOf is how many games the set is the best of.
	BestOf int `json:"bestOf"`
}

type streamResponse struct {
	Streams []tournament.Stream `json:"streams"`
	// StreamID is the stream shown, 0 if the tournament has none.
	StreamID int `json:"streamId"`
	// Current is the set being played on the stream, or the next to be: the
	// one the watcher reports.
	Current *streamSet `json:"current"`
	// Swapped means Current's entrant 1 plays on the right of the screen.
	Swapped bool `json:"swapped"`
	// Queue are the sets on the stream after Current, in order.
	Queue []streamSet `json:"queue"`
	// Sets are the other sets not finished, to put on the stream.
	Sets []streamSet `json:"sets"`
	// Watcher is what the stream's watcher sees, if one is running.
	Watcher *watcherStatus `json:"watcher"`
	Warning string         `json:"warning,omitempty"`
}

// get returns what is on a stream (?stream=, by ID; the tournament's first
// if missing), what is queued after it, and the sets that could be.
func (h *streamHandler) get(c *gin.Context) {
	ctx := c.Request.Context()
	short := tournamentParam(c)
	tournamentSlug, err := h.sets.slugs.get(ctx, short, func(ctx context.Context) (string, error) {
		return startgg.GetTournamentSlug(ctx, short)
	})
	if err != nil {
		serverError(c, "resolve tournament", err)
		return
	}
	result, err := h.sets.fetch(ctx, tournamentSlug, false, false)
	if err != nil {
		serverError(c, "fetch sets", err)
		return
	}
	lengths, err := h.lengths.all()
	if err != nil {
		serverError(c, "read set lengths", err)
		return
	}

	out := streamResponse{Streams: h.sets.tournamentStreams(ctx, tournamentSlug), Queue: []streamSet{}, Sets: []streamSet{}, Warning: result.warning}
	if out.Streams == nil {
		out.Streams = []tournament.Stream{}
	}
	want, _ := strconv.Atoi(c.Query("stream"))
	for _, s := range out.Streams {
		if s.ID == want || out.StreamID == 0 {
			out.StreamID = s.ID
		}
	}

	var queue []int
	if out.StreamID != 0 {
		queues, err := h.sets.queues.get(ctx, tournamentSlug, func(ctx context.Context) (map[int][]int, error) {
			return tournament.StreamQueues(ctx, tournamentSlug)
		})
		if err != nil {
			// The sets on the stream are still known, just not their order.
			log.Warn("failed to fetch the stream queues", "tournament", tournamentSlug, "err", err)
		}
		queue = queues[out.StreamID]
	}

	show := func(s tournament.Set) streamSet {
		return streamSet{setResponse: newSetResponse(s), BestOf: lengthOf(lengths, s.ID)}
	}
	onStream := tournament.StreamOrder(result.sets, out.StreamID, queue)
	for i, s := range onStream {
		if i == 0 {
			current := show(s)
			out.Current = &current
			out.Swapped = h.watchers.sides(out.StreamID, s.ID)
			continue
		}
		out.Queue = append(out.Queue, show(s))
	}
	for _, s := range result.sets {
		if s.Stream.ID != out.StreamID || out.StreamID == 0 {
			out.Sets = append(out.Sets, show(s))
		}
	}
	if status, ok := h.watchers.status(out.StreamID); ok && out.StreamID != 0 {
		out.Watcher = &status
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

type bestOfRequest struct {
	SetID  int `json:"setId"`
	BestOf int `json:"bestOf"`
}

// setBestOf says how many games a set is the best of. The watcher picks it
// up with its next status, and finishes the set if it is now won.
func (h *streamHandler) setBestOf(c *gin.Context) {
	var req bestOfRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if req.SetID <= 0 {
		badRequest(c, "unknown set")
		return
	}
	if req.BestOf != 3 && req.BestOf != 5 {
		badRequest(c, "a set is best of 3 or 5")
		return
	}
	if err := h.lengths.set(req.SetID, req.BestOf); err != nil {
		serverError(c, "save set length", err)
		return
	}
	log.Info("Set length changed", "set", req.SetID, "bestOf", req.BestOf)
	c.JSON(http.StatusOK, gin.H{"bestOf": req.BestOf})
}
