package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

const streamBreak = 60 * time.Second

type streamHandler struct {
	sets     *setsHandler
	watchers *watchers

	mu   sync.Mutex
	seen map[int]seenSet // by stream, in memory: lost on restart
	now  func() time.Time
}

func newStreamHandler(sets *setsHandler, watchers *watchers) *streamHandler {
	return &streamHandler{sets: sets, watchers: watchers, seen: map[int]seenSet{}, now: time.Now}
}

type seenSet struct {
	set     *tournament.Set
	swapped bool
	ended   *wire.EndedSet
}

// get serves ?stream= by ID, or the tournament's first stream if missing.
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

	out := wire.StreamResponse{Streams: h.sets.tournamentStreams(ctx, tournamentSlug), Games: []wire.Game{}, Manual: []wire.ManualGame{}, Queue: []wire.Set{}, Sets: []wire.Set{}, Future: futureResponses(result.future, result.plans), Warning: result.warning}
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

	var current *tournament.Set
	for i, s := range tournament.StreamOrder(result.sets, out.StreamID, queue) {
		response := newSetResponse(s)
		response.BestOf = h.watchers.bestOfSet(s)
		if i > 0 {
			out.Queue = append(out.Queue, response)
			continue
		}
		current = &s
		out.Current = &response
		h.watchers.onStream(s.ID, [2]int{s.Player1.ID, s.Player2.ID})
		out.Swapped = h.watchers.sides(out.StreamID, s.ID)
		out.Manual, out.Watched = h.sets.manual.of(s.ID)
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
	if out.StreamID != 0 {
		out.Ended = h.ended(ctx, out.StreamID, current, out.Swapped, result.sets)
	}
	if status, ok := h.watchers.status(out.StreamID); ok && out.StreamID != 0 {
		out.Watcher = &status
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

func (h *streamHandler) ended(ctx context.Context, streamID int, current *tournament.Set, swapped bool, unfinished []tournament.Set) *wire.EndedSet {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	seen := h.seen[streamID]
	if seen.ended != nil && !now.Before(seen.ended.Until) {
		seen.ended = nil
	}
	last := seen.set
	if last != nil && last.State == tournament.StateInProgress && (current == nil || current.ID != last.ID) &&
		!slices.ContainsFunc(unfinished, func(s tournament.Set) bool { return s.ID == last.ID }) {
		// Its last game may not have been saved before it was reported.
		games, err := tournament.FetchSavedGames(ctx, *last)
		if err != nil {
			log.Warn("failed to fetch the games of the set that ended on stream", "set", last.ID, "err", err)
		}
		seen.ended = &wire.EndedSet{Set: newSetResponse(*last), Games: gameResults(games), Swapped: seen.swapped, Until: now.Add(streamBreak)}
		seen.ended.Set.State = tournament.StateCompleted
		seen.ended.Set.BestOf = h.watchers.bestOfSet(*last)
	}
	seen.set, seen.swapped = current, swapped
	h.seen[streamID] = seen
	return seen.ended
}

type finishRequest struct {
	SetID    int `json:"setId" binding:"required"`
	Entrant1 int `json:"entrant1" binding:"required"`
	Entrant2 int `json:"entrant2" binding:"required"`
}

type finishResponse struct {
	Message string      `json:"message"`
	Games   []wire.Game `json:"games"`
}

// finish reports a set with its saved games, for one the watcher didn't finish.
func (h *streamHandler) finish(c *gin.Context) {
	var req finishRequest
	if !bindJSON(c, &req) {
		return
	}
	set, ok := h.sets.currentSet(c, req.SetID, req.Entrant1, req.Entrant2)
	if !ok {
		return
	}
	if set.State == tournament.StateCompleted {
		h.sets.changed()
		alreadyReported(c, "this set has already been reported")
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
		conflict(c, fmt.Sprintf("start.gg has the set at %d - %d, which can't finish it: someone needs 2 or 3 wins. Report it from the report page", p1, p2))
		return
	}
	err = tournament.ReportSet(ctx, set, games, false)
	h.sets.changed()
	if err != nil {
		serverError(c, "report set", err)
		return
	}
	h.sets.manual.forget(set.ID)
	log.Info("Set finished from the stream page", "set", set.ID, "games", len(games))
	c.JSON(http.StatusOK, finishResponse{Message: "Set reported", Games: gameResults(games)})
}
