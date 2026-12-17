package server

import (
	"context"
	"net/http"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/seeding"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

type seedRequest struct {
	Tournament string `json:"tournament"`
	Redemption bool   `json:"redemption"`
}

type publishRequest struct {
	Tournament string       `json:"tournament"`
	Redemption bool         `json:"redemption"`
	Players    []seedResult `json:"players"`
}

type seedResult struct {
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
	Seed   int     `json:"seed"`
	ID     string  `json:"id"`
}

func runSeeding(c *gin.Context) {
	var req seedRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	tournamentSlug, ok := resolveTournament(c, req.Tournament)
	if !ok {
		return
	}

	event := startgg.EventName(req.Redemption)
	players, err := seeding.GenerateSeeding(c.Request.Context(), tournamentSlug, event, nil)
	if err != nil {
		serverError(c, "generate seeding", err)
		return
	}

	results := make([]seedResult, len(players))
	for i, player := range players {
		results[i] = seedResult{
			Name:   player.Name,
			Rating: player.Rating,
			Seed:   i + 1,
			ID:     startgg.ToString(player.ID),
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"tournament": tournamentSlug,
		"event":      event,
		"seeds":      results,
	})
}

func publishSeeding(c *gin.Context) {
	var req publishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if len(req.Players) == 0 {
		badRequest(c, "No players to publish: generate the seeding first")
		return
	}

	tournamentSlug, ok := resolveTournament(c, req.Tournament)
	if !ok {
		return
	}

	players := make([]brackets.Player, len(req.Players))
	for i, p := range req.Players {
		players[i] = brackets.Player{Name: p.Name, ID: startgg.ToID(p.ID), Rating: p.Rating}
	}

	// Finish publishing even if the browser disconnects.
	ctx := context.WithoutCancel(c.Request.Context())
	if err := seeding.PublishSeeding(ctx, startgg.EventSlug(tournamentSlug, startgg.EventName(req.Redemption)), players); err != nil {
		serverError(c, "publish seeding", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Seeding published successfully"})
}
