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
	Ratio      float64 `json:"ratio"`
	Reason     string  `json:"reason"`
	Expiration *string `json:"expiration"`
}

// getBiases lists the rating biases that haven't expired, newest first.
func getBiases(c *gin.Context) {
	out := []biasBody{}
	for _, b := range slices.Backward(config.ActiveBiases()) {
		body := biasBody{PlayerID: b.PlayerID, Name: b.Name, Ratio: b.Ratio, Reason: b.Reason}
		if b.Expiration != nil {
			expiration := b.Expiration.Format(time.RFC3339)
			body.Expiration = &expiration
		}
		out = append(out, body)
	}
	c.JSON(http.StatusOK, gin.H{"biases": out})
}

// addBias saves a player's rating bias, replacing any they had.
func addBias(c *gin.Context) {
	var req biasBody
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if req.PlayerID == "" {
		badRequest(c, "Choose a player")
		return
	}
	if req.Ratio <= 0 || req.Ratio > 10 {
		badRequest(c, "The multiplier must be more than 0 and at most 10, like 1.2 to seed them higher")
		return
	}
	bias := config.Bias{PlayerID: req.PlayerID, Name: req.Name, Ratio: req.Ratio, Reason: req.Reason}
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
	c.JSON(http.StatusOK, gin.H{"message": "Bias saved"})
}

func deleteBias(c *gin.Context) {
	err := config.DeleteBias(c.Param("playerId"))
	if errors.Is(err, config.ErrNoBias) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That bias no longer exists: refresh the list"})
		return
	}
	if err != nil {
		serverError(c, "delete bias", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Bias deleted"})
}
