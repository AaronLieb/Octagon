package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// sessionTTL keeps open attendee pages from asking start.gg about the login on every poll.
const sessionTTL = time.Minute

const loginMessage = "the website's start.gg login has expired or was never set up. On a Mac, run 'octagon login --server' with this website's address"

// sessionStatus must never include the cookie, which gives full access to the account.
type sessionStatus struct {
	Connected bool      `json:"connected"`
	Expired   bool      `json:"expired,omitempty"`
	User      string    `json:"user,omitempty"`
	SavedAt   time.Time `json:"savedAt,omitzero"`
}

type sessionHandler struct {
	status *memo[sessionStatus]
}

func newSessionHandler() *sessionHandler {
	return &sessionHandler{status: newMemo[sessionStatus](sessionTTL)}
}

func (h *sessionHandler) check(ctx context.Context) (sessionStatus, error) {
	return h.status.get(ctx, "", func(ctx context.Context) (sessionStatus, error) {
		s, err := startggprod.LoadSession()
		if errors.Is(err, startggprod.ErrNotLoggedIn) {
			return sessionStatus{}, nil
		}
		if err != nil {
			return sessionStatus{}, err
		}
		status := sessionStatus{Connected: true, User: s.User, SavedAt: s.SavedAt}
		switch _, err := startggprod.Verify(ctx, s); {
		case errors.Is(err, startggprod.ErrNotLoggedIn):
			log.Warn("start.gg no longer accepts the saved login: run 'octagon login --server'", "user", s.User, "savedAt", s.SavedAt)
			status.Connected, status.Expired = false, true
		case err != nil:
			// Probably start.gg being unreachable: assume the login still works.
			log.Warn("couldn't check the start.gg login", "err", err)
		}
		return status, nil
	})
}

func (h *sessionHandler) expired() {
	log.Warn("start.gg refused the saved login: run 'octagon login --server'")
	h.status.clear()
}

func (h *sessionHandler) get(c *gin.Context) {
	status, err := h.check(c.Request.Context())
	if err != nil {
		serverError(c, "read start.gg login", err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, status)
}

func (h *sessionHandler) put(c *gin.Context) {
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
	h.status.clear()
	log.Info("saved a start.gg login", "user", s.User)
	c.JSON(http.StatusOK, sessionStatus{Connected: true, User: s.User, SavedAt: s.SavedAt})
}

func (h *sessionHandler) delete(c *gin.Context) {
	if err := startggprod.DeleteSession(); err != nil {
		serverError(c, "delete start.gg login", err)
		return
	}
	h.status.clear()
	c.JSON(http.StatusOK, sessionStatus{})
}

type eventRequest struct {
	ParticipantID string `json:"participantId"`
	Event         string `json:"event"`
	In            bool   `json:"in"`
}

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
	switch {
	case errors.Is(err, startggprod.ErrNotLoggedIn):
		h.session.expired()
		c.JSON(http.StatusForbidden, gin.H{"error": loginMessage, "login": true})
	case errors.Is(err, startggprod.ErrNotAdmin):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case err != nil:
		serverError(c, "change events", err)
	default:
		c.JSON(http.StatusOK, gin.H{"changed": changed})
	}
}

func (h *attendeesHandler) remove(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("participantId"))
	if err != nil {
		badRequest(c, "unknown participant")
		return
	}
	removed, err := startggprod.RemoveParticipant(context.WithoutCancel(c.Request.Context()), id)
	if removed {
		h.registrations.clear()
	}
	switch {
	case errors.Is(err, startggprod.ErrNotLoggedIn):
		h.session.expired()
		c.JSON(http.StatusForbidden, gin.H{"error": loginMessage, "login": true})
	case errors.Is(err, startggprod.ErrNotAdmin):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case err != nil:
		serverError(c, "remove participant", err)
	default:
		c.JSON(http.StatusOK, gin.H{"removed": removed})
	}
}
