package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// tournamentStreams logs failures instead of failing the request: streams are optional.
func (h *setsHandler) tournamentStreams(ctx context.Context, tournamentSlug string) []wire.Stream {
	streams, err := h.streams.get(ctx, tournamentSlug, func(ctx context.Context) ([]tournament.Stream, error) {
		return tournament.Streams(ctx, tournamentSlug)
	})
	if err != nil {
		log.Warn("Couldn't load the tournament's streams", "tournament", tournamentSlug, "err", err)
	}
	out := make([]wire.Stream, len(streams))
	for i, s := range streams {
		out[i] = wire.Stream(s)
	}
	return out
}

// currentSet refetches a set the client picked, and responds with an error if it's gone or its players changed.
func (h *setsHandler) currentSet(c *gin.Context, setID, entrant1, entrant2 int) (tournament.Set, bool) {
	set, err := tournament.FetchSet(c.Request.Context(), setID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		notFound(c, "this set no longer exists or is missing a player. Go back and pick it again")
		return set, false
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return set, false
	}
	if set.Entrant1 != entrant1 || set.Entrant2 != entrant2 {
		conflict(c, "the players in this set have changed. Reload the page and pick it again")
		return set, false
	}
	return set, true
}

type assignStreamRequest struct {
	SetID    int `json:"setId" binding:"required"`
	Entrant1 int `json:"entrant1" binding:"required"`
	Entrant2 int `json:"entrant2" binding:"required"`
	StreamID int `json:"streamId"` // 0 takes the set off stream
}

func (h *setsHandler) assignStream(c *gin.Context) {
	var req assignStreamRequest
	if !bindJSON(c, &req) {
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
	h.changed()
	if err != nil {
		serverError(c, "assign stream", err)
		return
	}
	acknowledge(c, "Stream changed")
}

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
	games, err := tournament.FetchSavedGames(c.Request.Context(), set)
	if err != nil {
		serverError(c, "fetch games", err)
		return
	}
	c.JSON(http.StatusOK, wire.GamesResponse{Games: gameResults(games)})
}
