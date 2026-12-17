package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

type conflictRequest struct {
	Player1    string  `json:"player1"`
	Player2    string  `json:"player2"`
	Player1ID  string  `json:"player1Id"`
	Player2ID  string  `json:"player2Id"`
	Reason     string  `json:"reason"`
	Priority   int     `json:"priority"`
	Expiration *string `json:"expiration"`
	Round      *string `json:"round"`
}

type conflictResponse struct {
	Player1    string  `json:"player1"`
	Player2    string  `json:"player2"`
	Reason     string  `json:"reason"`
	Priority   int     `json:"priority"`
	Expiration string  `json:"expiration"`
	Round      *string `json:"round"`
}

func getConflicts(c *gin.Context) {
	saved := conflicts.GetConflicts(nil)

	responses := make([]conflictResponse, len(saved))
	for i, con := range saved {
		resp := conflictResponse{Reason: con.Reason, Priority: con.Priority}
		if len(con.Players) >= 2 {
			resp.Player1, resp.Player2 = con.Players[0].Name, con.Players[1].Name
		}
		if con.Expiration != nil {
			resp.Expiration = con.Expiration.Format(time.RFC3339)
		}
		if con.Round != nil {
			round := con.Round.String()
			resp.Round = &round
		}
		responses[i] = resp
	}

	c.JSON(http.StatusOK, gin.H{"conflicts": responses})
}

func addConflict(c *gin.Context) {
	var req conflictRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	con := conflicts.Conflict{
		Players: []conflicts.Player{
			{Name: req.Player1, ID: startgg.ToID(req.Player1ID)},
			{Name: req.Player2, ID: startgg.ToID(req.Player2ID)},
		},
		Priority: req.Priority,
		Reason:   req.Reason,
	}

	if req.Expiration != nil && *req.Expiration != "" {
		// The offset is required: the server's time zone isn't the TO's.
		expiration, err := time.Parse(time.RFC3339, *req.Expiration)
		if err != nil {
			badRequest(c, "Invalid expiration: refresh the page and try again")
			return
		}
		con.Expiration = &expiration
	}

	if req.Round != nil && *req.Round != "" {
		round, err := brackets.ParseRound(*req.Round)
		if err != nil {
			badRequest(c, "Invalid round format (e.g., WR1, LR2)")
			return
		}
		con.Round = &round
	}

	if err := conflicts.SaveConflict(con); err != nil {
		serverError(c, "save conflict", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Conflict added successfully"})
}

func deleteConflict(c *gin.Context) {
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil {
		badRequest(c, "Invalid index")
		return
	}

	err = conflicts.DeleteConflict(index)
	if errors.Is(err, conflicts.ErrIndexOutOfRange) {
		badRequest(c, "Index out of range")
		return
	}
	if err != nil {
		serverError(c, "delete conflict", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Conflict deleted successfully"})
}
