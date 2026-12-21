package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/AaronLieb/octagon/players"
	"github.com/AaronLieb/octagon/startgg"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

const (
	// maxKnown is how many past Octagon players a search shows.
	maxKnown = 10
	// searchSize is how many players start.gg is asked for. It ranks by name
	// alone, so asking for more finds more nearby players to put first.
	searchSize = 100
	// maxFound is how many other start.gg players a search shows.
	maxFound = 25
	// minSearch is the shortest search sent to start.gg.
	minSearch = 1
)

// Regions, in the order a search shows them: players who have been to an
// Octagon first, then those who live nearest.
const (
	regionOctagon    = "octagon"
	regionWashington = "washington"
	regionOregon     = "oregon"
	regionVancouver  = "vancouver"
	regionOther      = "other"
)

var regionOrder = []string{regionOctagon, regionWashington, regionOregon, regionVancouver, regionOther}

// foundPlayer is a player a search found, to add to the tournament.
type foundPlayer struct {
	PlayerID string   `json:"playerId"`
	Prefix   string   `json:"prefix,omitempty"`
	GamerTag string   `json:"gamerTag"`
	Aliases  []string `json:"aliases,omitempty"` // other tags they entered an Octagon under
	Octagons int      `json:"octagons"`          // how many they have entered
	Image    string   `json:"image,omitempty"`   // profile picture
	Location string   `json:"location,omitempty"`
	Region   string   `json:"region"`
	// Registered says they are already in the tournament.
	Registered bool `json:"registered"`
}

// region places a start.gg location in one of the regions.
func region(loc startggprod.FoundPlayerUserLocationAddress) string {
	state := strings.ToLower(strings.TrimSpace(loc.State))
	country := strings.ToLower(strings.TrimSpace(loc.Country))
	us := country == "" || country == "united states" || country == "us" || country == "usa"
	switch {
	case us && (state == "wa" || state == "washington"):
		return regionWashington
	case us && (state == "or" || state == "oregon"):
		return regionOregon
	case country == "canada" && strings.Contains(strings.ToLower(loc.City), "vancouver"):
		return regionVancouver
	}
	return regionOther
}

// locationText is a location as people write it, like "Seattle, WA".
func locationText(loc startggprod.FoundPlayerUserLocationAddress) string {
	var parts []string
	for _, p := range []string{loc.City, loc.State} {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if c := strings.TrimSpace(loc.Country); c != "" && c != "United States" {
		parts = append(parts, c)
	}
	return strings.Join(parts, ", ")
}

// fromStartgg fills in what start.gg says about a player.
func (f *foundPlayer) fromStartgg(p startggprod.FoundPlayer) {
	f.Prefix = p.Prefix
	if p.GamerTag != "" {
		f.GamerTag = p.GamerTag
	}
	f.Registered = f.Registered || p.IsInTournament
	for _, img := range p.User.Images {
		if img.Url != "" {
			f.Image = img.Url
			break
		}
	}
	f.Location = locationText(p.User.Location)
	if f.Region == "" {
		f.Region = region(p.User.Location)
	}
}

// searchPlayers finds players to add to a tournament: ones who have been to an
// Octagon, then everyone on start.gg, nearest first.
func (h *attendeesHandler) searchPlayers(c *gin.Context) {
	text := strings.TrimSpace(c.Query("q"))
	if len([]rune(text)) < minSearch {
		c.JSON(http.StatusOK, gin.H{"players": []foundPlayer{}})
		return
	}
	ctx := c.Request.Context()
	reg, err := h.fetch(ctx, tournamentParam(c))
	if err != nil {
		serverError(c, "fetch attendees", err)
		return
	}
	registered := map[string]bool{}
	for _, p := range reg.participants {
		registered[startgg.ToString(p.Player.Id)] = true
	}

	known, err := players.Search(text)
	if err != nil {
		serverError(c, "read saved players", err)
		return
	}
	known = known[:min(len(known), maxKnown)]
	results := make([]foundPlayer, len(known))
	var ids []int
	for i, p := range known {
		results[i] = foundPlayer{
			PlayerID: p.ID, GamerTag: p.Tag, Aliases: p.Aliases, Octagons: len(p.Octagons),
			Region: regionOctagon, Registered: registered[p.ID],
		}
		if id, err := strconv.Atoi(p.ID); err == nil {
			ids = append(ids, id)
		}
	}

	tournamentID, _ := strconv.Atoi(reg.tournament.ID)
	var (
		wg               sync.WaitGroup
		found, current   []startggprod.FoundPlayer
		findErr, readErr error
	)
	wg.Go(func() {
		var resp *startggprod.SearchPlayersResponse
		if resp, findErr = startggprod.SearchPlayers(ctx, text, tournamentID, searchSize); findErr == nil {
			for _, n := range resp.Players.Nodes {
				found = append(found, n.FoundPlayer)
			}
		}
	})
	if len(ids) > 0 {
		wg.Go(func() {
			var resp *startggprod.GetPlayersResponse
			if resp, readErr = startggprod.GetPlayers(ctx, ids, tournamentID); readErr == nil {
				for _, n := range resp.Players.Nodes {
					current = append(current, n.FoundPlayer)
				}
			}
		})
	}
	wg.Wait()

	// Without start.gg, show the players saved here, which can't be added until
	// the login is fixed anyway.
	login := errors.Is(findErr, startggprod.ErrNotLoggedIn) || errors.Is(readErr, startggprod.ErrNotLoggedIn)
	if err := cmp.Or(findErr, readErr); err != nil && !login {
		log.Error("start.gg player search failed", "search", text, "err", err)
	}

	index := map[string]int{}
	for i, r := range results {
		index[r.PlayerID] = i
	}
	for _, p := range current {
		if i, ok := index[strconv.Itoa(p.Id)]; ok {
			results[i].fromStartgg(p)
		}
	}
	var others []foundPlayer
	for _, p := range found {
		id := strconv.Itoa(p.Id)
		if i, ok := index[id]; ok {
			results[i].fromStartgg(p)
			continue
		}
		f := foundPlayer{PlayerID: id, Registered: registered[id]}
		f.fromStartgg(p)
		others = append(others, f)
	}
	// start.gg's order is by relevance, so keep it within each region.
	slices.SortStableFunc(others, func(a, b foundPlayer) int {
		return cmp.Compare(slices.Index(regionOrder, a.Region), slices.Index(regionOrder, b.Region))
	})
	results = append(results, others[:min(len(others), maxFound)]...)

	resp := gin.H{"players": results}
	if login {
		resp["login"] = true
		resp["error"] = loginMessage
	} else if findErr != nil {
		resp["error"] = "start.gg's search failed, so only players who have been to an Octagon are shown"
	}
	c.JSON(http.StatusOK, resp)
}

type addRequest struct {
	Tournament string `json:"tournament"` // short slug, like the other requests' parameter
	// PlayerID is a start.gg player's ID, or empty for a player without an account.
	PlayerID string `json:"playerId"`
	Prefix   string `json:"prefix"`
	GamerTag string `json:"gamerTag"`
	Event    string `json:"event"` // like "ultimate-singles"
}

// add registers a player for the tournament and one of its events on start.gg.
func (h *attendeesHandler) add(c *gin.Context) {
	var req addRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	req.GamerTag = strings.TrimSpace(req.GamerTag)
	playerID := 0
	if req.PlayerID != "" {
		id, err := strconv.Atoi(req.PlayerID)
		if err != nil {
			badRequest(c, "unknown player")
			return
		}
		playerID = id
	}
	if req.GamerTag == "" || req.Event == "" {
		badRequest(c, "send a tag and an event")
		return
	}

	// Check against the registrations as they are now, not as last shown.
	short := cmp.Or(req.Tournament, defaultTournament)
	h.registrations.clear()
	reg, err := h.fetch(c.Request.Context(), short)
	if err != nil {
		serverError(c, "fetch attendees", err)
		return
	}
	i := slices.IndexFunc(reg.tournament.Events, func(e startgg.EventInfo) bool { return e.Slug == req.Event })
	if i < 0 {
		badRequest(c, fmt.Sprintf("%s has no event %q", reg.tournament.Name, req.Event))
		return
	}
	event := reg.tournament.Events[i]
	if event.Started {
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("%s has already started, so no one can join it", event.Name)})
		return
	}
	for _, p := range reg.participants {
		same := playerID != 0 && startgg.ToString(p.Player.Id) == req.PlayerID
		if playerID == 0 && strings.EqualFold(p.GamerTag, req.GamerTag) {
			c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("someone named %s is already registered: if it's someone else, give them a different tag", p.GamerTag)})
			return
		}
		if same {
			c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("%s is already registered", p.GamerTag)})
			return
		}
	}
	tournamentID, err1 := strconv.Atoi(reg.tournament.ID)
	eventID, err2 := strconv.Atoi(event.ID)
	if err := cmp.Or(err1, err2); err != nil {
		serverError(c, "read tournament", fmt.Errorf("start.gg gave an unexpected ID: %w", err))
		return
	}

	// Finish even if the TO closes the page: a half-finished add would confuse.
	ctx := context.WithoutCancel(c.Request.Context())
	participantID, err := startggprod.Register(ctx, tournamentID, eventID, startggprod.NewPlayer{
		PlayerID: playerID, Prefix: req.Prefix, GamerTag: req.GamerTag,
	})
	// Even on an error, start.gg may have added them.
	h.registrations.clear()
	switch {
	case errors.Is(err, startggprod.ErrNotLoggedIn):
		h.session.expired()
		c.JSON(http.StatusForbidden, gin.H{"error": loginMessage, "login": true})
	case errors.Is(err, startggprod.ErrNotAdmin):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case err != nil:
		serverError(c, "add attendee", err)
	default:
		c.JSON(http.StatusOK, gin.H{"participantId": strconv.Itoa(participantID), "gamerTag": req.GamerTag, "event": event.Name})
	}
}
