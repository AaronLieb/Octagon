package server

import (
	"errors"

	"github.com/AaronLieb/octagon/alts"
	"github.com/gin-gonic/gin"
)

type altBody struct {
	PlayerID  string `json:"playerId" binding:"required"`
	Character int    `json:"character" binding:"required"`
	Costume   int    `json:"costume" binding:"required"`
}

func setAlt(c *gin.Context) {
	var req altBody
	if !bindJSON(c, &req) {
		return
	}
	err := alts.Set(req.PlayerID, req.Character, req.Costume)
	switch {
	case errors.Is(err, alts.ErrUnknownCharacter):
		badRequest(c, "That character isn't known: reload the page and try again")
	case errors.Is(err, alts.ErrNoCostume):
		badRequest(c, "That character has no such costume: pick one of those shown")
	case err != nil:
		serverError(c, "save costume", err)
	default:
		acknowledge(c, "Costume saved")
	}
}
