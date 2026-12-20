package server

import (
	"context"
	"net/http"

	"github.com/AaronLieb/octagon/results"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

// resultsResponse is how everyone in an event is doing.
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
	// Placement is final once they're out or have won; until then it is the
	// worst they can finish. 0 before the bracket starts.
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
	Losers   bool   `json:"losers,omitempty"` // lost in the losers bracket
}

// resultsHandler serves the results page.
type resultsHandler struct {
	slugs  *memo[string]
	events *memo[results.Event]
}

func newResultsHandler() *resultsHandler {
	return &resultsHandler{slugs: newMemo[string](slugTTL), events: newMemo[results.Event](setsTTL)}
}

// get returns the standings of one of a tournament's events.
func (h *resultsHandler) get(c *gin.Context) {
	short := tournamentParam(c)
	tournamentSlug, err := h.slugs.get(c.Request.Context(), short, func(ctx context.Context) (string, error) {
		return startgg.GetTournamentSlug(ctx, short)
	})
	if err != nil {
		serverError(c, "resolve tournament", err)
		return
	}
	slug := startgg.EventSlug(tournamentSlug, startgg.EventName(c.Query("redemption") == "true"))
	event, err := h.events.get(c.Request.Context(), slug, func(ctx context.Context) (results.Event, error) {
		return results.Fetch(ctx, slug)
	})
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
			r.LostTo = append(r.LostTo, resultLoss{Opponent: l.Opponent, Round: l.Round, Score: l.Score, DQ: l.DQ, Losers: l.Losers})
		}
		out.Standings = append(out.Standings, r)
	}
	c.JSON(http.StatusOK, out)
}
