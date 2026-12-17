package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/gin-gonic/gin"
)

// sessionStatus never includes the cookie, which gives full access to the account.
type sessionStatus struct {
	Connected bool      `json:"connected"`
	User      string    `json:"user,omitempty"`
	SavedAt   time.Time `json:"savedAt,omitzero"`
}

func getSession(c *gin.Context) {
	s, err := startggprod.LoadSession()
	if errors.Is(err, startggprod.ErrNotLoggedIn) {
		c.JSON(http.StatusOK, sessionStatus{})
		return
	}
	if err != nil {
		serverError(c, "read start.gg login", err)
		return
	}
	c.JSON(http.StatusOK, sessionStatus{Connected: true, User: s.User, SavedAt: s.SavedAt})
}

// putSession saves a login sent by 'octagon login --server'.
func putSession(c *gin.Context) {
	var req startggprod.Session
	if err := c.ShouldBindJSON(&req); err != nil || req.Cookie == "" {
		badRequest(c, "send the cookie of a start.gg login")
		return
	}
	s, err := startggprod.SaveSession(c.Request.Context(), startggprod.Session{Cookie: req.Cookie, UserAgent: req.UserAgent})
	if errors.Is(err, startggprod.ErrNotLoggedIn) {
		badRequest(c, "start.gg says that login doesn't work. Run 'octagon login' again")
		return
	}
	if err != nil {
		serverError(c, "save start.gg login", err)
		return
	}
	c.JSON(http.StatusOK, sessionStatus{Connected: true, User: s.User, SavedAt: s.SavedAt})
}

func deleteSession(c *gin.Context) {
	if err := startggprod.DeleteSession(); err != nil {
		serverError(c, "delete start.gg login", err)
		return
	}
	c.JSON(http.StatusOK, sessionStatus{})
}

type eventRequest struct {
	ParticipantID string `json:"participantId"`
	Event         string `json:"event"` // like "redemption-bracket"
	In            bool   `json:"in"`
}

// setEvent adds a player to an event, or removes them from it.
func (h *attendeesHandler) setEvent(c *gin.Context) {
	var req eventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	id, err := strconv.Atoi(req.ParticipantID)
	if err != nil || req.Event == "" {
		badRequest(c, "send a participant ID and an event")
		return
	}

	changed, err := startggprod.SetEvent(c.Request.Context(), id, req.Event, req.In)
	if changed {
		h.registrations.clear()
	}
	if errors.Is(err, startggprod.ErrNotLoggedIn) {
		c.JSON(http.StatusForbidden, gin.H{"error": "the website isn't logged in to start.gg. Run 'octagon login --server <this website>' on a Mac"})
		return
	}
	if err != nil {
		serverError(c, "change events", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"changed": changed})
}
