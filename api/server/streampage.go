package server

import (
	"context"
	"fmt"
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
}

type streamResponse struct {
	Streams []tournament.Stream `json:"streams"`
	// StreamID is the stream shown, 0 if the tournament has none.
	StreamID int `json:"streamId"`
	// Current is the set being played on the stream, or the next to be: the
	// one the watcher reports.
	Current *setResponse `json:"current"`
	// Games are the games saved on Current so far.
	Games []gameResult `json:"games"`
	// Swapped means Current's entrant 1 plays on the right of the screen.
	Swapped bool `json:"swapped"`
	// Queue are the sets on the stream after Current, in order.
	Queue []setResponse `json:"queue"`
	// Sets are the other sets not finished, to put on the stream.
	Sets []setResponse `json:"sets"`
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

	out := streamResponse{Streams: h.sets.tournamentStreams(ctx, tournamentSlug), Games: []gameResult{}, Queue: []setResponse{}, Sets: []setResponse{}, Warning: result.warning}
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

	for i, s := range tournament.StreamOrder(result.sets, out.StreamID, queue) {
		if i > 0 {
			out.Queue = append(out.Queue, newSetResponse(s))
			continue
		}
		current := newSetResponse(s)
		out.Current = &current
		out.Swapped = h.watchers.sides(out.StreamID, s.ID)
		if s.State == tournament.StateInProgress {
			games, err := h.sets.games.get(ctx, strconv.Itoa(s.ID), func(ctx context.Context) ([]tournament.GameResult, error) {
				return tournament.FetchSavedGames(ctx, s)
			})
			if err != nil {
				log.Warn("failed to fetch the games of the set on stream", "set", s.ID, "err", err)
			}
			out.Games = gameResults(games)
		}
	}
	for _, s := range result.sets {
		if s.Stream.ID != out.StreamID || out.StreamID == 0 {
			out.Sets = append(out.Sets, newSetResponse(s))
		}
	}
	if status, ok := h.watchers.status(out.StreamID); ok && out.StreamID != 0 {
		out.Watcher = &status
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

type finishRequest struct {
	SetID    int `json:"setId"`
	Entrant1 int `json:"entrant1"`
	Entrant2 int `json:"entrant2"`
}

// finish reports a set with the games saved on it so far, as when it was
// played as a best of 3 and the watcher waited for a third win.
func (h *streamHandler) finish(c *gin.Context) {
	var req finishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	set, ok := h.sets.currentSet(c, req.SetID, req.Entrant1, req.Entrant2)
	if !ok {
		return
	}
	if set.State == tournament.StateCompleted {
		h.sets.changed()
		c.JSON(http.StatusConflict, gin.H{"error": "this set has already been reported"})
		return
	}
	ctx := context.WithoutCancel(c.Request.Context())
	games, err := tournament.FetchSavedGames(ctx, set)
	if err != nil {
		serverError(c, "fetch games", err)
		return
	}
	if err := tournament.ValidateSetScore(games); err != nil {
		p1, p2 := 0, 0
		for _, g := range games {
			if g.Winner == 1 {
				p1++
			} else {
				p2++
			}
		}
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("start.gg has the set at %d - %d, which can't finish it: someone needs 2 or 3 wins. Report it from the report page", p1, p2)})
		return
	}
	err = tournament.ReportSet(ctx, set, games)
	h.sets.changed()
	if err != nil {
		serverError(c, "report set", err)
		return
	}
	log.Info("Set finished from the stream page", "set", set.ID, "games", len(games))
	c.JSON(http.StatusOK, gin.H{"message": "Set reported", "games": gameResults(games)})
}
