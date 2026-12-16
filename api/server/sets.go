package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

type setResponse struct {
	ID           int    `json:"id"`
	Player1      player `json:"player1"`
	Player2      player `json:"player2"`
	Round        string `json:"round"`
	Entrant1     int    `json:"entrant1"`
	Entrant2     int    `json:"entrant2"`
	P1Char       string `json:"p1Char,omitempty"`
	P2Char       string `json:"p2Char,omitempty"`
	IsRedemption bool   `json:"isRedemption"`
}

type player struct {
	Name string `json:"name"`
	ID   int    `json:"id"`
}

type gameResult struct {
	Winner int    `json:"winner"`
	P1Char string `json:"p1Char"`
	P2Char string `json:"p2Char"`
}

type reportSetRequest struct {
	SetID int          `json:"setId"`
	Games []gameResult `json:"games"`
}

// fetchSets returns the sets from both of a tournament's events. One event
// failing is only logged, so that the other stays usable; it is an error if
// both fail.
func fetchSets(ctx context.Context, tournamentSlug string, includeCompleted bool) ([]tournament.Set, error) {
	var sets []tournament.Set
	var errs []error
	events := []string{startgg.EventUltimateSingles, startgg.EventRedemptionBracket}
	for _, event := range events {
		eventSets, err := tournament.FetchReportableSets(ctx, startgg.EventSlug(tournamentSlug, event), includeCompleted)
		if err != nil {
			log.Error("failed to fetch sets", "event", event, "err", err)
			errs = append(errs, err)
			continue
		}
		sets = append(sets, eventSets...)
	}
	if len(errs) == len(events) {
		return nil, errors.Join(errs...)
	}
	return sets, nil
}

func getSets(c *gin.Context) {
	respondWithSets(c, c.Query("includeCompleted") == "true", func(tournament.Set) bool { return true })
}

// getReadySets lists the sets that can be called: both players are known, and
// it hasn't started.
func getReadySets(c *gin.Context) {
	respondWithSets(c, false, func(s tournament.Set) bool { return s.State == tournament.StateNotStarted })
}

func respondWithSets(c *gin.Context, includeCompleted bool, keep func(tournament.Set) bool) {
	tournamentSlug, ok := resolveTournament(c, c.Query("tournament"))
	if !ok {
		return
	}
	sets, err := fetchSets(c.Request.Context(), tournamentSlug, includeCompleted)
	if err != nil {
		serverError(c, "fetch sets", err)
		return
	}

	responses := []setResponse{}
	for _, set := range sets {
		if !keep(set) {
			continue
		}
		// Missing from the cache just means no character to suggest.
		p1Char, _ := cache.GetPlayerCharacter(set.Player1.ID)
		p2Char, _ := cache.GetPlayerCharacter(set.Player2.ID)
		responses = append(responses, setResponse{
			ID:           set.ID,
			Player1:      player{Name: set.Player1.Name, ID: set.Player1.ID},
			Player2:      player{Name: set.Player2.Name, ID: set.Player2.ID},
			Round:        set.Round,
			Entrant1:     set.Entrant1,
			Entrant2:     set.Entrant2,
			P1Char:       p1Char,
			P2Char:       p2Char,
			IsRedemption: set.IsRedemption,
		})
	}

	c.JSON(http.StatusOK, gin.H{"sets": responses})
}

func reportSet(c *gin.Context) {
	var req reportSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	games := make([]tournament.GameResult, len(req.Games))
	for i, game := range req.Games {
		// GetCharacterID returns 0, meaning "not reported", for an empty name.
		p1CharID, _ := characters.GetCharacterID(game.P1Char)
		p2CharID, _ := characters.GetCharacterID(game.P2Char)
		games[i] = tournament.GameResult{
			Winner:   game.Winner,
			P1Char:   game.P1Char,
			P2Char:   game.P2Char,
			P1CharID: p1CharID,
			P2CharID: p2CharID,
		}
	}

	if err := tournament.ValidateSetScore(games); err != nil {
		badRequest(c, err.Error())
		return
	}

	tournamentSlug, ok := resolveTournament(c, c.Query("tournament"))
	if !ok {
		return
	}
	sets, err := fetchSets(c.Request.Context(), tournamentSlug, true)
	if err != nil {
		serverError(c, "fetch sets", err)
		return
	}

	for _, set := range sets {
		if set.ID != req.SetID {
			continue
		}
		// Finish reporting even if the browser disconnects, so that a completed
		// set can't be left reset with no result.
		if err := tournament.ReportSet(context.WithoutCancel(c.Request.Context()), set, games); err != nil {
			serverError(c, "report set", err)
			return
		}
		rememberCharacters(set, games)
		c.JSON(http.StatusOK, gin.H{"message": "Set reported successfully"})
		return
	}

	c.JSON(http.StatusNotFound, gin.H{"error": "Set not found"})
}

// rememberCharacters caches the last character each player used, so that it can
// be suggested next time. Failing to is not worth failing the request over.
func rememberCharacters(set tournament.Set, games []tournament.GameResult) {
	remember := func(playerID int, character string) {
		if character == "" {
			return
		}
		if err := cache.SetPlayerCharacter(playerID, character); err != nil {
			log.Warn("failed to cache character", "player", playerID, "err", err)
		}
	}
	for _, game := range games {
		remember(set.Player1.ID, game.P1Char)
		remember(set.Player2.ID, game.P2Char)
	}
}
