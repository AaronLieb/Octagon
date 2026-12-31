package server

import (
	"context"
	"fmt"
	"net/http"

	"github.com/AaronLieb/octagon/results"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

type resultsResponse struct {
	Started   bool             `json:"started"`
	Finished  bool             `json:"finished"`
	Standings []resultStanding `json:"standings"`
}

type resultStanding struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Seed   int            `json:"seed,omitempty"`
	Status results.Status `json:"status"`
	// Placement is the worst they can finish until they're out or have won; 0 before the bracket starts.
	Placement int          `json:"placement,omitempty"`
	SPR       int          `json:"spr"`
	SPRFinal  bool         `json:"sprFinal"`
	Wins      int          `json:"wins"`
	Losses    int          `json:"losses"`
	LostTo    []resultLoss `json:"lostTo"`
}

type resultLoss struct {
	Opponent string `json:"opponent"`
	Round    string `json:"round"`
	Score    string `json:"score"`
	DQ       bool   `json:"dq,omitempty"`
}

type resultsHandler struct {
	slugs  *memo[string]
	events *memo[results.Event]
}

func newResultsHandler() *resultsHandler {
	return &resultsHandler{slugs: newMemo[string](slugTTL), events: newMemo[results.Event](setsTTL)}
}

func (h *resultsHandler) eventSlug(ctx context.Context, short string, redemption bool) (string, error) {
	tournamentSlug, err := h.slugs.get(ctx, short, func(ctx context.Context) (string, error) {
		return startgg.GetTournamentSlug(ctx, short)
	})
	if err != nil {
		return "", fmt.Errorf("resolving the tournament: %w", err)
	}
	return startgg.EventSlug(tournamentSlug, startgg.EventName(redemption)), nil
}

// event reads singles' or redemption's standings in the tournament with the short slug.
func (h *resultsHandler) event(ctx context.Context, short string, redemption bool) (results.Event, error) {
	slug, err := h.eventSlug(ctx, short, redemption)
	if err != nil {
		return results.Event{}, err
	}
	return h.events.get(ctx, slug, func(ctx context.Context) (results.Event, error) {
		return results.Fetch(ctx, slug)
	})
}

func (h *resultsHandler) get(c *gin.Context) {
	event, err := h.event(c.Request.Context(), tournamentParam(c), c.Query("redemption") == "true")
	if err != nil {
		serverError(c, "fetch results", err)
		return
	}

	out := resultsResponse{Started: event.Started, Finished: event.Finished, Standings: []resultStanding{}}
	for _, s := range event.Standings {
		r := resultStanding{
			ID: s.PlayerID, Name: s.Tag, Seed: s.Seed, Status: s.Status, Placement: s.Placement,
			SPR: s.SPR, SPRFinal: s.SPRFinal, Wins: s.Wins, Losses: s.Losses, LostTo: []resultLoss{},
		}
		for _, l := range s.LostTo {
			r.LostTo = append(r.LostTo, resultLoss{Opponent: l.Opponent, Round: l.Round, Score: l.Score, DQ: l.DQ})
		}
		out.Standings = append(out.Standings, r)
	}
	c.JSON(http.StatusOK, out)
}
