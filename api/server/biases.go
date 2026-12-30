package server

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/AaronLieb/octagon/config"
	"github.com/gin-gonic/gin"
)

type biasBody struct {
	PlayerID   string  `json:"playerId"`
	Name       string  `json:"name"`
	SPR        float64 `json:"spr"`
	Reason     string  `json:"reason"`
	Expiration *string `json:"expiration"`
}

type biasesResponse struct {
	Biases []biasBody `json:"biases"`
}

func getBiases(c *gin.Context) {
	out := []biasBody{}
	for _, b := range slices.Backward(config.ActiveBiases()) {
		body := biasBody{PlayerID: b.PlayerID, Name: b.Name, SPR: b.SPR, Reason: b.Reason}
		if b.Expiration != nil {
			expiration := b.Expiration.Format(time.RFC3339)
			body.Expiration = &expiration
		}
		out = append(out, body)
	}
	c.JSON(http.StatusOK, biasesResponse{Biases: out})
}

func addBias(c *gin.Context) {
	var req biasBody
	if !bindJSON(c, &req) {
		return
	}
	if req.PlayerID == "" {
		badRequest(c, "Choose a player")
		return
	}
	if err := config.CheckBiasSPR(req.SPR); err != nil {
		badRequest(c, err.Error()+", like 1 to seed them a group higher")
		return
	}
	bias := config.Bias{PlayerID: req.PlayerID, Name: req.Name, SPR: req.SPR, Reason: req.Reason}
	if req.Expiration != nil && *req.Expiration != "" {
		// The offset is required: the server's time zone isn't the TO's.
		expiration, err := time.Parse(time.RFC3339, *req.Expiration)
		if err != nil {
			badRequest(c, "Invalid expiration: refresh the page and try again")
			return
		}
		bias.Expiration = &expiration
	}
	if err := config.SaveBias(bias); err != nil {
		serverError(c, "save bias", err)
		return
	}
	acknowledge(c, "Bias saved")
}

func deleteBias(c *gin.Context) {
	err := config.DeleteBias(c.Param("playerId"))
	if errors.Is(err, config.ErrNoBias) {
		notFound(c, "That bias no longer exists: refresh the list")
		return
	}
	if err != nil {
		serverError(c, "delete bias", err)
		return
	}
	acknowledge(c, "Bias deleted")
}
