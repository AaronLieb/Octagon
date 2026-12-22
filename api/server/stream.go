package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// tournamentStreams returns a tournament's streams. They're only offered on the
// report page, so failing to get them doesn't fail the request.
func (h *setsHandler) tournamentStreams(ctx context.Context, tournamentSlug string) []tournament.Stream {
	streams, err := h.streams.get(ctx, tournamentSlug, func(ctx context.Context) ([]tournament.Stream, error) {
		return tournament.Streams(ctx, tournamentSlug)
	})
	if err != nil {
		log.Warn("Couldn't load the tournament's streams", "tournament", tournamentSlug, "err", err)
	}
	return streams
}

// currentSet refetches a set the client picked, answering for it if the set is
// gone or its players have changed since.
func (h *setsHandler) currentSet(c *gin.Context, setID, entrant1, entrant2 int) (tournament.Set, bool) {
	set, err := tournament.FetchSet(c.Request.Context(), setID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "this set no longer exists or is missing a player. Go back and pick it again"})
		return set, false
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return set, false
	}
	if set.Entrant1 != entrant1 || set.Entrant2 != entrant2 {
		c.JSON(http.StatusConflict, gin.H{"error": "the players in this set have changed. Reload the page and pick it again"})
		return set, false
	}
	return set, true
}

type assignStreamRequest struct {
	SetID    int `json:"setId"`
	Entrant1 int `json:"entrant1"`
	Entrant2 int `json:"entrant2"`
	StreamID int `json:"streamId"` // 0 takes the set off stream
}

// assignStream puts a set on one of the tournament's streams, or takes it off.
func (h *setsHandler) assignStream(c *gin.Context) {
	var req assignStreamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if req.StreamID < 0 {
		badRequest(c, "unknown stream")
		return
	}
	if _, ok := h.currentSet(c, req.SetID, req.Entrant1, req.Entrant2); !ok {
		return
	}
	err := tournament.AssignStream(context.WithoutCancel(c.Request.Context()), req.SetID, req.StreamID)
	h.sets.clear()
	if err != nil {
		serverError(c, "assign stream", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Stream changed"})
}

// savedGames returns the games saved on a set so far, to carry on reporting it.
func (h *setsHandler) savedGames(c *gin.Context) {
	setID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		badRequest(c, "unknown set")
		return
	}
	entrant1, _ := strconv.Atoi(c.Query("entrant1"))
	entrant2, _ := strconv.Atoi(c.Query("entrant2"))
	set, ok := h.currentSet(c, setID, entrant1, entrant2)
	if !ok {
		return
	}
	progress, err := tournament.FetchProgress(c.Request.Context(), set)
	if err != nil {
		serverError(c, "fetch games", err)
		return
	}
	response := make([]gameResult, len(progress.Games))
	for i, game := range progress.Games {
		response[i] = gameResult{Winner: game.Winner, P1Char: game.P1Char, P2Char: game.P2Char}
	}
	// bestOf is 0 if start.gg wasn't told how long the set is.
	c.JSON(http.StatusOK, gin.H{"games": response, "bestOf": progress.BestOf})
}
