package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// planRetry is how long a failed stream plan waits before start.gg is asked again,
// so pages polling every few seconds don't spend its request limit.
const planRetry = 30 * time.Second

// streamPlans keeps polls from applying the same plans at once, and spaces out retries.
type streamPlans struct {
	mu sync.Mutex

	retryMu sync.Mutex
	retryAt map[string]time.Time // by tournament slug
}

func (p *streamPlans) waiting(tournamentSlug string) bool {
	p.retryMu.Lock()
	defer p.retryMu.Unlock()
	return time.Now().Before(p.retryAt[tournamentSlug])
}

func (p *streamPlans) failed(tournamentSlug string) {
	p.retryMu.Lock()
	defer p.retryMu.Unlock()
	if p.retryAt == nil {
		p.retryAt = map[string]time.Time{}
	}
	p.retryAt[tournamentSlug] = time.Now().Add(planRetry)
}

// applyStreamPlans puts planned sets that now have both players on their streams,
// updates shown to match, and returns the plans still waiting.
func (h *setsHandler) applyStreamPlans(ctx context.Context, tournamentSlug string, all, shown []tournament.Set) []tournament.StreamPlan {
	if !h.plans.waiting(tournamentSlug) && h.plans.mu.TryLock() {
		applied, err := tournament.ApplyStreamPlans(context.WithoutCancel(ctx), tournamentSlug, all)
		h.plans.mu.Unlock()
		if err != nil {
			log.Warn("Couldn't put planned sets on stream", "tournament", tournamentSlug, "err", err)
			h.plans.failed(tournamentSlug)
		}
		if len(applied) > 0 {
			h.changed()
		}
		for _, plan := range applied {
			log.Info("Put a planned set on stream", "set", plan.SetID, "stream", plan.Stream.Name)
			if i := slices.IndexFunc(shown, func(s tournament.Set) bool { return s.ID == plan.SetID }); i >= 0 {
				shown[i].Stream = plan.Stream
			}
		}
	}
	plans, err := tournament.StreamPlans(tournamentSlug)
	if err != nil {
		log.Warn("Couldn't read the stream plans", "tournament", tournamentSlug, "err", err)
	}
	return plans
}

func futureResponses(sets []tournament.FutureSet, plans []tournament.StreamPlan) []wire.FutureSet {
	out := make([]wire.FutureSet, len(sets))
	for i, s := range sets {
		r := wire.FutureSet{ID: s.ID, Round: s.Round, IsRedemption: s.IsRedemption, Event: s.Event, SideBracket: s.SideBracket, Pool: s.Pool, Stream: streamOf(s.Stream)}
		if j := slices.IndexFunc(plans, func(p tournament.StreamPlan) bool { return p.SetID == s.ID }); j >= 0 && s.Stream.ID == 0 {
			r.Stream, r.Planned = streamOf(plans[j].Stream), true
		}
		for k, slot := range s.Slots {
			r.Slots[k].Source = slot.Source
			if slot.Player.ID != 0 {
				r.Slots[k].Player = &wire.Player{Name: slot.Player.Name, ID: slot.Player.ID}
			}
		}
		out[i] = r
	}
	return out
}

type futureStreamRequest struct {
	Tournament string `json:"tournament,omitempty"`
	SetID      int    `json:"setId" binding:"required"`
	StreamID   int    `json:"streamId"` // 0 takes the set off stream
}

type futureStreamResponse struct {
	Message string `json:"message"`
	// Planned means start.gg wouldn't take the stream yet: the set goes on it once both players are in.
	Planned bool `json:"planned"`
}

// planStream puts a set still waiting on a player on a stream, or plans to.
func (h *setsHandler) planStream(c *gin.Context) {
	var req futureStreamRequest
	if !bindJSON(c, &req) {
		return
	}
	short := req.Tournament
	if short == "" {
		short = defaultTournament
	}
	tournamentSlug, err := h.slugs.get(c.Request.Context(), short, func(ctx context.Context) (string, error) {
		return startgg.GetTournamentSlug(ctx, short)
	})
	if err != nil {
		serverError(c, "resolve tournament", err)
		return
	}
	var stream tournament.Stream
	if req.StreamID != 0 {
		streams := h.tournamentStreams(c.Request.Context(), tournamentSlug)
		i := slices.IndexFunc(streams, func(s wire.Stream) bool { return s.ID == req.StreamID })
		if i < 0 {
			badRequest(c, "unknown stream")
			return
		}
		stream = tournament.Stream{ID: streams[i].ID, Name: streams[i].Name}
	}

	planned, err := tournament.PlanStream(context.WithoutCancel(c.Request.Context()), tournamentSlug, req.SetID, stream)
	h.changed()
	switch {
	case errors.Is(err, tournament.ErrSetNotFound):
		notFound(c, "this set no longer exists. Reload the page and pick it again")
	case errors.Is(err, tournament.ErrSetFinished):
		alreadyReported(c, "this set has already been reported")
	case err != nil:
		serverError(c, "assign stream", err)
	case planned:
		c.JSON(http.StatusOK, futureStreamResponse{Message: "It goes on " + stream.Name + " once both players are in", Planned: true})
	case stream.ID == 0:
		c.JSON(http.StatusOK, futureStreamResponse{Message: "Taken off stream"})
	default:
		c.JSON(http.StatusOK, futureStreamResponse{Message: "Stream changed"})
	}
}
