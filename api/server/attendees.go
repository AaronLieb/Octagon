package server

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"time"

	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/payments"
	"github.com/AaronLieb/octagon/players"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// attendeesTTL is how long registrations from start.gg are reused. Payments are
// always read fresh.
const attendeesTTL = 15 * time.Second

type attendee struct {
	ID        string           `json:"id"`
	GamerTag  string           `json:"gamerTag"`
	FirstName string           `json:"firstName"`
	LastName  string           `json:"lastName"`
	PlayerID  string           `json:"playerId"`
	Events    []event          `json:"events"`
	Payment   payments.Payment `json:"payment"` // empty if not checked in
	Notes     string           `json:"notes"`
}

type event = startgg.EventInfo

type registrations struct {
	tournament   startgg.TournamentInfo
	participants []startgg.Participant
}

type attendeesHandler struct {
	registrations *memo[registrations]
	session       *sessionHandler
}

func newAttendeesHandler(session *sessionHandler) *attendeesHandler {
	return &attendeesHandler{registrations: newMemo[registrations](attendeesTTL), session: session}
}

// fetch returns a tournament's registrations, and saves its players' tags for
// later searches if it is an Octagon.
func (h *attendeesHandler) fetch(ctx context.Context, short string) (registrations, error) {
	return h.registrations.get(ctx, short, func(ctx context.Context) (registrations, error) {
		info, participants, err := startgg.AllParticipants(ctx, short)
		if err == nil && info.Slug == "" {
			err = fmt.Errorf("no tournament found for %q: check the tournament slug", short)
		}
		if err == nil {
			if err := players.RecordTournament(info, participants); err != nil {
				log.Error("couldn't save the players' tags", "tournament", info.Name, "err", err)
			}
		}
		return registrations{info, participants}, err
	})
}

func (h *attendeesHandler) list(c *gin.Context) {
	reg, err := h.fetch(c.Request.Context(), tournamentParam(c))
	if err != nil {
		serverError(c, "fetch attendees", err)
		return
	}
	records, err := payments.ForTournament(reg.tournament.Slug)
	if err != nil {
		serverError(c, "read payments", err)
		return
	}

	attendees := make([]attendee, len(reg.participants))
	for i, p := range reg.participants {
		events := make([]event, len(p.Events))
		for j, e := range p.Events {
			events[j] = event{Name: e.Name, Slug: path.Base(e.Slug)}
		}
		playerID := startgg.ToString(p.Player.Id)
		attendees[i] = attendee{
			ID:        startgg.ToString(p.Id),
			GamerTag:  p.GamerTag,
			FirstName: p.ContactInfo.NameFirst,
			LastName:  p.ContactInfo.NameLast,
			PlayerID:  playerID,
			Events:    events,
			Payment:   records[playerID].Payment,
			Notes:     records[playerID].Notes,
		}
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"tournament": reg.tournament.Name,
		"slug":       reg.tournament.Slug,
		"events":     reg.tournament.Events,
		"attendees":  attendees,
	})
}

type paymentRequest struct {
	Tournament string           `json:"tournament"` // the slug returned with the attendees
	PlayerID   string           `json:"playerId"`
	Payment    payments.Payment `json:"payment"`
}

func setPayment(c *gin.Context) {
	var req paymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if err := payments.Set(req.Tournament, req.PlayerID, req.Payment); err != nil {
		serverError(c, "save payment", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Payment saved"})
}

type notesRequest struct {
	Tournament string `json:"tournament"`
	PlayerID   string `json:"playerId"`
	Notes      string `json:"notes"`
}

// setNotes is separate from setPayment so that a TO typing notes can't undo a
// check-in that another TO makes meanwhile.
func setNotes(c *gin.Context) {
	var req notesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if err := payments.SetNotes(req.Tournament, req.PlayerID, req.Notes); err != nil {
		serverError(c, "save notes", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Notes saved"})
}

func getCharacters(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=3600")
	c.JSON(http.StatusOK, gin.H{"characters": characters.Characters})
}
