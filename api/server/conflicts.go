package server

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

type conflictPlayer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type conflictRequest struct {
	Players []conflictPlayer `json:"players"`
	Reason  string           `json:"reason"`
	// Priority is 1 to 3 to keep the players apart, or -1 to -3 to make two of them play.
	Priority   int     `json:"priority"`
	Expiration *string `json:"expiration"`
	Round      *string `json:"round"`
}

type conflictResponse struct {
	ID         string           `json:"id"`
	Players    []conflictPlayer `json:"players"`
	Reason     string           `json:"reason"`
	Priority   int              `json:"priority"`
	Expiration string           `json:"expiration"`
	Created    string           `json:"created"`
	Round      *string          `json:"round"`
}

// getConflicts lists the saved conflicts, newest first.
func getConflicts(c *gin.Context) {
	saved := conflicts.GetConflicts(nil)

	responses := make([]conflictResponse, 0, len(saved))
	for _, con := range slices.Backward(saved) {
		resp := conflictResponse{ID: con.Key(), Reason: con.Reason, Priority: con.Priority, Players: []conflictPlayer{}}
		for _, p := range con.Players {
			resp.Players = append(resp.Players, conflictPlayer{ID: startgg.ToString(p.ID), Name: p.Name})
		}
		if con.Expiration != nil {
			resp.Expiration = con.Expiration.Format(time.RFC3339)
		}
		if con.Created != nil {
			resp.Created = con.Created.Format(time.RFC3339)
		}
		if con.Round != nil {
			round := con.Round.String()
			resp.Round = &round
		}
		responses = append(responses, resp)
	}

	c.JSON(http.StatusOK, gin.H{"conflicts": responses})
}

func addConflict(c *gin.Context) {
	var req conflictRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	con := conflicts.Conflict{Priority: req.Priority, Reason: req.Reason}
	seen := map[string]bool{}
	for _, p := range req.Players {
		if p.ID == "" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		con.Players = append(con.Players, conflicts.Player{Name: p.Name, ID: startgg.ToID(p.ID)})
	}
	switch {
	case len(con.Players) < 2:
		badRequest(c, "Choose at least two different players")
		return
	case req.Priority == 0 || req.Priority > 3 || req.Priority < -3:
		badRequest(c, "Priority must be 1, 2 or 3")
		return
	case req.Priority < 0 && len(con.Players) != 2:
		badRequest(c, "Players who must play are chosen two at a time")
		return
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
	err := conflicts.DeleteConflict(c.Param("id"))
	if errors.Is(err, conflicts.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That conflict no longer exists: refresh the list"})
		return
	}
	if err != nil {
		serverError(c, "delete conflict", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Conflict deleted successfully"})
}
