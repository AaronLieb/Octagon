package server

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

const (
	// setsTTL is shorter than the report page's refresh interval, so each refresh
	// gets new data, but several open pages don't multiply the start.gg requests.
	setsTTL = 5 * time.Second
	// slugTTL bounds how long the page shows last week's tournament after the
	// "octagon" slug moves to the next one.
	slugTTL = time.Minute
)

type setResponse struct {
	ID           int    `json:"id"`
	Player1      player `json:"player1"`
	Player2      player `json:"player2"`
	Round        string `json:"round"`
	State        int    `json:"state"`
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

// reportSetRequest carries the entrants the client saw, because game winners are
// given as player 1 or 2.
type reportSetRequest struct {
	SetID    int          `json:"setId"`
	Entrant1 int          `json:"entrant1"`
	Entrant2 int          `json:"entrant2"`
	Replace  bool         `json:"replace"` // overwrite the result of a completed set
	DQ       int          `json:"dq"`      // disqualified player, 1 or 2; Games is then ignored
	Games    []gameResult `json:"games"`
}

// setsHandler serves the report page.
type setsHandler struct {
	slugs *memo[string]
	sets  *memo[tournament.EventSets]
}

func newSetsHandler() *setsHandler {
	return &setsHandler{slugs: newMemo[string](slugTTL), sets: newMemo[tournament.EventSets](setsTTL)}
}

// fetch returns the sets from both of a tournament's events. If only one event
// fails, the other's sets are returned with a warning to show the TO.
// building lists the events that start.gg is still making the sets of.
func (h *setsHandler) fetch(ctx context.Context, tournamentSlug string, includeCompleted bool) (sets []tournament.Set, building []string, warning string, err error) {
	events := []struct{ name, title string }{
		{startgg.EventUltimateSingles, "Ultimate Singles"},
		{startgg.EventRedemptionBracket, "Redemption Bracket"},
	}
	results := make([]tournament.EventSets, len(events))
	errs := make([]error, len(events))

	var wg sync.WaitGroup
	for i, event := range events {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slug := startgg.EventSlug(tournamentSlug, event.name)
			key := slug
			if includeCompleted {
				key += " with completed"
			}
			results[i], errs[i] = h.sets.get(ctx, key, func(ctx context.Context) (tournament.EventSets, error) {
				return tournament.FetchEventSets(ctx, slug, includeCompleted)
			})
		}()
	}
	wg.Wait()

	failed := 0
	for i, event := range events {
		if errs[i] != nil {
			log.Error("failed to fetch sets", "event", event.name, "err", errs[i])
			warning = "Couldn't load the " + event.title + " sets, so they're missing from this list."
			failed++
		}
		sets = append(sets, results[i].Sets...)
		if results[i].Building {
			building = append(building, event.title)
		}
	}
	if failed == len(events) {
		return nil, nil, "", errors.Join(errs...)
	}
	return sets, building, warning, nil
}

// list returns the sets that can be reported on.
func (h *setsHandler) list(c *gin.Context) {
	short := tournamentParam(c)
	tournamentSlug, err := h.slugs.get(c.Request.Context(), short, func(ctx context.Context) (string, error) {
		return startgg.GetTournamentSlug(ctx, short)
	})
	if err != nil {
		serverError(c, "resolve tournament", err)
		return
	}
	sets, building, warning, err := h.fetch(c.Request.Context(), tournamentSlug, c.Query("includeCompleted") == "true")
	if err != nil {
		serverError(c, "fetch sets", err)
		return
	}

	responses := make([]setResponse, len(sets))
	for i, set := range sets {
		// Missing from the cache just means no character to suggest.
		p1Char, _ := cache.GetPlayerCharacter(set.Player1.ID)
		p2Char, _ := cache.GetPlayerCharacter(set.Player2.ID)
		responses[i] = setResponse{
			ID:           set.ID,
			Player1:      player{Name: set.Player1.Name, ID: set.Player1.ID},
			Player2:      player{Name: set.Player2.Name, ID: set.Player2.ID},
			Round:        set.Round,
			State:        set.State,
			Entrant1:     set.Entrant1,
			Entrant2:     set.Entrant2,
			P1Char:       p1Char,
			P2Char:       p2Char,
			IsRedemption: set.IsRedemption,
		}
	}

	body := gin.H{"sets": responses}
	if warning != "" {
		body["warning"] = warning
	}
	if len(building) > 0 {
		body["building"] = building
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, body)
}

// report submits a set's result. It checks the set's current state first, because
// the page it came from may be out of date.
func (h *setsHandler) report(c *gin.Context) {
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

	if req.DQ < 0 || req.DQ > 2 {
		badRequest(c, "dq must be 1 or 2")
		return
	}
	if req.DQ == 0 {
		if err := tournament.ValidateSetScore(games); err != nil {
			badRequest(c, err.Error())
			return
		}
	}

	set, err := tournament.FetchSet(c.Request.Context(), req.SetID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "this set no longer exists or is missing a player. Go back and pick it again"})
		return
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return
	}
	if set.Entrant1 != req.Entrant1 || set.Entrant2 != req.Entrant2 {
		c.JSON(http.StatusConflict, gin.H{"error": "the players in this set have changed. Reload the page and pick it again"})
		return
	}
	if set.State == tournament.StateCompleted && !req.Replace {
		h.sets.clear()
		c.JSON(http.StatusConflict, gin.H{"error": `this set has already been reported. To change the result, go back and open it from "Include completed sets"`})
		return
	}

	// Finish reporting even if the browser disconnects, so that a completed set
	// can't be left reset with no result.
	ctx := context.WithoutCancel(c.Request.Context())
	if req.DQ != 0 {
		err = tournament.ReportDQ(ctx, set, req.DQ)
	} else {
		err = tournament.ReportSet(ctx, set, games)
	}
	h.sets.clear()
	if err != nil {
		serverError(c, "report set", err)
		return
	}
	if req.DQ == 0 {
		rememberCharacters(set, games)
	}
	c.JSON(http.StatusOK, gin.H{"message": "Set reported successfully"})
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

// startSetRequest carries the entrants the client saw, like reportSetRequest.
type startSetRequest struct {
	SetID    int `json:"setId"`
	Entrant1 int `json:"entrant1"`
	Entrant2 int `json:"entrant2"`
}

// start marks a set as in progress, once its players have been called to play it.
func (h *setsHandler) start(c *gin.Context) {
	var req startSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	set, err := tournament.FetchSet(c.Request.Context(), req.SetID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "this set no longer exists or is missing a player"})
		return
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return
	}
	switch {
	case set.Entrant1 != req.Entrant1 || set.Entrant2 != req.Entrant2:
		c.JSON(http.StatusConflict, gin.H{"error": "the players in this set have changed. Check the list again"})
		return
	case set.State == tournament.StateCompleted:
		h.sets.clear()
		c.JSON(http.StatusConflict, gin.H{"error": "this set has already been reported"})
		return
	case set.State == tournament.StateInProgress:
		h.sets.clear()
		c.JSON(http.StatusOK, gin.H{"message": "Set already started"})
		return
	}

	err = tournament.StartSet(context.WithoutCancel(c.Request.Context()), set.ID)
	h.sets.clear()
	if err != nil {
		serverError(c, "start set", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Set started"})
}
