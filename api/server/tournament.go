package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

const tournamentTTL = 10 * time.Minute

type tournamentInfo struct {
	Name     string     `json:"name"`
	Slug     string     `json:"slug"` // without "tournament/"
	StartAt  *time.Time `json:"startAt,omitempty"`
	Timezone string     `json:"timezone,omitempty"` // like America/Los_Angeles
}

type tournamentHandler struct {
	info *memo[*tournamentInfo] // nil for a tournament start.gg doesn't have
}

func newTournamentHandler() *tournamentHandler {
	return &tournamentHandler{info: newMemo[*tournamentInfo](tournamentTTL)}
}

func (h *tournamentHandler) get(c *gin.Context) {
	short := tournamentParam(c)
	info, err := h.fetch(c.Request.Context(), short)
	if err != nil {
		serverError(c, "get tournament", err)
		return
	}
	if info == nil {
		notFound(c, "start.gg has no tournament called "+short+": check the slug in its address")
		return
	}
	c.JSON(http.StatusOK, info)
}

func (h *tournamentHandler) fetch(ctx context.Context, short string) (*tournamentInfo, error) {
	return h.info.get(ctx, short, func(ctx context.Context) (*tournamentInfo, error) {
		return fetchTournamentInfo(ctx, short)
	})
}

func fetchTournamentInfo(ctx context.Context, short string) (*tournamentInfo, error) {
	resp, err := startgg.GetTournament(ctx, short)
	if err != nil {
		return nil, err
	}
	t := resp.Tournament
	// start.gg answers an unknown slug with a null tournament, not an error.
	if t.Slug == "" {
		return nil, nil
	}
	info := &tournamentInfo{Name: t.Name, Slug: strings.TrimPrefix(t.Slug, "tournament/"), Timezone: t.Timezone}
	if seconds, ok := t.StartAt.(float64); ok && seconds > 0 {
		start := time.Unix(int64(seconds), 0)
		if loc, err := time.LoadLocation(t.Timezone); err == nil {
			start = start.In(loc)
		} else if t.Timezone != "" {
			log.Debug("unknown time zone", "timezone", t.Timezone, "err", err)
		}
		info.StartAt = &start
	}
	return info, nil
}
