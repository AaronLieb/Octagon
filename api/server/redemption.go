package server

import (
	"net/http"
	"path"

	"github.com/AaronLieb/octagon/results"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

type redemptionOffersResponse struct {
	Entrants int `json:"entrants"` // in singles
	// DeepRun is the placement players must finish below to be offered redemption.
	DeepRun int               `json:"deepRun"`
	Players []redemptionOffer `json:"players"`
}

type redemptionOffer struct {
	PlayerID  string `json:"playerId"`
	Name      string `json:"name"`
	Placement int    `json:"placement"`
}

type redemptionHandler struct {
	results   *resultsHandler
	attendees *attendeesHandler
}

// offers lists who is out of singles but not in redemption, for a TO to offer it to.
func (h *redemptionHandler) offers(c *gin.Context) {
	ctx, short := c.Request.Context(), tournamentParam(c)
	main, err := h.results.event(ctx, short, false)
	if err != nil {
		serverError(c, "fetch results", err)
		return
	}
	reg, err := h.attendees.fetch(ctx, short)
	if err != nil {
		serverError(c, "fetch attendees", err)
		return
	}
	inRedemption := map[string]bool{}
	for _, p := range reg.participants {
		for _, e := range p.Events {
			if path.Base(e.Slug) == startgg.EventRedemptionBracket {
				inRedemption[startgg.ToString(p.Player.Id)] = true
			}
		}
	}

	out := redemptionOffersResponse{Entrants: len(main.Standings), DeepRun: results.DeepRun(len(main.Standings)), Players: []redemptionOffer{}}
	for _, s := range results.OfferRedemption(main.Standings, inRedemption) {
		out.Players = append(out.Players, redemptionOffer{PlayerID: s.PlayerID, Name: s.Tag, Placement: s.Placement})
	}
	c.JSON(http.StatusOK, out)
}
