package server

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/seeding"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

type seedRequest struct {
	Tournament string `json:"tournament"`
	Redemption bool   `json:"redemption"`
}

type publishRequest struct {
	Tournament string       `json:"tournament"`
	Redemption bool         `json:"redemption"`
	Players    []seedResult `json:"players"`
}

type seedResult struct {
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
	Seed   int     `json:"seed"`
	ID     string  `json:"id"`
	// RatingSeed is their seed by rating alone, before conflicts moved them.
	RatingSeed int       `json:"ratingSeed,omitempty"`
	Unrated    bool      `json:"unrated,omitempty"`
	Bias       *seedBias `json:"bias,omitempty"`
}

// seedBias is a TO's bias on a player's seed, in placement groups, already in Rating.
type seedBias struct {
	SPR        float64    `json:"spr"`
	Reason     string     `json:"reason"`
	Expiration *time.Time `json:"expiration,omitempty"`
}

// unresolvedConflict is a conflict, or set request, that the seeding goes against.
type unresolvedConflict struct {
	Players  []seedPlayer `json:"players"`
	Priority int          `json:"priority"`
	Reason   string       `json:"reason"`
	Request  bool         `json:"request"`
	Round    string       `json:"round,omitempty"` // the only round it applies to
	Meets    []string     `json:"meets"`           // the rounds the players meet in
}

type seedPlayer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func runSeeding(c *gin.Context) {
	var req seedRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	tournamentSlug, ok := resolveTournament(c, req.Tournament)
	if !ok {
		return
	}

	event := startgg.EventName(req.Redemption)
	result, err := seeding.Generate(c.Request.Context(), tournamentSlug, event, nil)
	if err != nil {
		serverError(c, "generate seeding", err)
		return
	}

	names := map[string]string{}
	seeds := make([]seedResult, len(result.Seeds))
	for i, s := range result.Seeds {
		id := startgg.ToString(s.ID)
		names[id] = s.Name
		seeds[i] = seedResult{Name: s.Name, Rating: s.Rating, Seed: i + 1, ID: id, RatingSeed: s.RatingSeed, Unrated: s.Unrated}
		if b, ok := config.ActiveBias(s.ID); ok {
			seeds[i].Bias = &seedBias{SPR: b.SPR, Reason: b.Reason, Expiration: b.Expiration}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"tournament": tournamentSlug,
		"event":      event,
		"seeds":      seeds,
		"unresolved": unresolvedResponse(result.Unresolved, names),
	})
}

// unresolvedResponse describes unresolved conflicts for the page. names gives
// player names by ID, for conflicts saved without them.
func unresolvedResponse(list []conflicts.Unresolved, names map[string]string) []unresolvedConflict {
	unresolved := make([]unresolvedConflict, 0, len(list))
	for _, u := range list {
		out := unresolvedConflict{Priority: u.Priority, Reason: u.Reason, Request: u.Priority < 0, Meets: []string{}}
		for _, p := range u.Players {
			id := startgg.ToString(p.ID)
			name := cmp.Or(p.Name, names[id], id)
			out.Players = append(out.Players, seedPlayer{ID: id, Name: name})
		}
		if u.Round != nil {
			out.Round = u.Round.String()
		}
		for _, r := range u.Meets {
			if round := r.String(); !slices.Contains(out.Meets, round) {
				out.Meets = append(out.Meets, round)
			}
		}
		unresolved = append(unresolved, out)
	}
	return unresolved
}

// checkRequest is a seeding, strongest first, to check for conflicts.
type checkRequest struct {
	Tournament string       `json:"tournament"`
	Redemption bool         `json:"redemption"`
	Players    []seedPlayer `json:"players"`
}

// matchupsTTL is how long the recent matchups are kept for checking a seeding
// by hand, which may be checked after every change.
const matchupsTTL = time.Minute

// checkHandler checks seedings changed by hand.
type checkHandler struct {
	matchups *memo[[]conflicts.Conflict]
	pools    *memo[int]
}

func newCheckHandler() *checkHandler {
	return &checkHandler{matchups: newMemo[[]conflicts.Conflict](matchupsTTL), pools: newMemo[int](matchupsTTL)}
}

// check returns the conflicts a seeding goes against. Saved conflicts are read
// each time; recent matchups come from start.gg, so they are kept a minute.
func (h *checkHandler) check(c *gin.Context) {
	var req checkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	tournamentSlug, ok := resolveTournament(c, req.Tournament)
	if !ok {
		return
	}
	event := startgg.EventName(req.Redemption)
	recent, err := h.matchups.get(c.Request.Context(), tournamentSlug+" "+event, func(ctx context.Context) ([]conflicts.Conflict, error) {
		return seeding.RecentMatchups(ctx, tournamentSlug, event), nil
	})
	if err != nil {
		serverError(c, "fetch recent matchups", err)
		return
	}

	names := map[string]string{}
	players := make([]brackets.Player, len(req.Players))
	for i, p := range req.Players {
		names[p.ID] = p.Name
		players[i] = brackets.Player{Name: p.Name, ID: startgg.ToID(p.ID)}
	}
	eventSlug := startgg.EventSlug(tournamentSlug, event)
	pools, _ := h.pools.get(c.Request.Context(), eventSlug, func(ctx context.Context) (int, error) {
		return seeding.Pools(ctx, eventSlug), nil
	})
	cons := append(slices.Clone(recent), conflicts.GetConflicts(nil)...)
	c.JSON(http.StatusOK, gin.H{"unresolved": unresolvedResponse(seeding.Check(players, cons, pools), names)})
}

func publishSeeding(c *gin.Context) {
	var req publishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	if len(req.Players) == 0 {
		badRequest(c, "No players to publish: generate the seeding first")
		return
	}

	tournamentSlug, ok := resolveTournament(c, req.Tournament)
	if !ok {
		return
	}

	players := make([]brackets.Player, len(req.Players))
	for i, p := range req.Players {
		players[i] = brackets.Player{Name: p.Name, ID: startgg.ToID(p.ID), Rating: p.Rating}
	}

	// Finish publishing even if the browser disconnects.
	ctx := context.WithoutCancel(c.Request.Context())
	if err := seeding.PublishSeeding(ctx, startgg.EventSlug(tournamentSlug, startgg.EventName(req.Redemption)), players); err != nil {
		serverError(c, "publish seeding", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Seeding published successfully"})
}
