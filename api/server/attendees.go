package server

import (
	"net/http"

	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

type attendee struct {
	ID        string `json:"id"`
	GamerTag  string `json:"gamerTag"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	PlayerID  string `json:"playerId"`
}

func getAttendees(c *gin.Context) {
	name, participants, err := startgg.AllParticipants(c.Request.Context(), c.DefaultQuery("tournament", defaultTournament))
	if err != nil {
		serverError(c, "fetch attendees", err)
		return
	}

	attendees := make([]attendee, len(participants))
	for i, p := range participants {
		attendees[i] = attendee{
			ID:        startgg.ToString(p.Id),
			GamerTag:  p.GamerTag,
			FirstName: p.ContactInfo.NameFirst,
			LastName:  p.ContactInfo.NameLast,
			PlayerID:  startgg.ToString(p.Player.Id),
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"tournament": name,
		"attendees":  attendees,
	})
}

func getCharacters(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=3600")
	c.JSON(http.StatusOK, gin.H{"characters": characters.Characters})
}
