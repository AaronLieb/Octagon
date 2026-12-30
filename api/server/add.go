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

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/players"
	"github.com/AaronLieb/octagon/startgg"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

const (
	maxKnown = 10
	// searchSize is over maxFound because start.gg ranks by name alone: more finds nearby players to put first.
	searchSize = 100
	maxFound   = 25
	minSearch  = 1 // there is a player called 1
)

// searchRegion is where a found player is from, in the order a search shows them.
type searchRegion string

const (
	regionOctagon    searchRegion = "octagon"
	regionWashington searchRegion = "washington"
	regionOregon     searchRegion = "oregon"
	regionVancouver  searchRegion = "vancouver"
	regionOther      searchRegion = "other"
)

var regionOrder = []searchRegion{regionOctagon, regionWashington, regionOregon, regionVancouver, regionOther}

type searchResponse struct {
	Players []foundPlayer `json:"players"`
	// Error says why only some players are shown.
	Error string         `json:"error,omitempty"`
	Code  wire.ErrorCode `json:"code,omitempty"`
}

type addResponse struct {
	ParticipantID string `json:"participantId"`
	GamerTag      string `json:"gamerTag"`
	Event         string `json:"event"`
}

type foundPlayer struct {
	PlayerID   string       `json:"playerId"`
	Prefix     string       `json:"prefix,omitempty"`
	GamerTag   string       `json:"gamerTag"`
	Aliases    []string     `json:"aliases,omitempty"`
	Octagons   int          `json:"octagons"`
	Image      string       `json:"image,omitempty"`
	Location   string       `json:"location,omitempty"`
	Region     searchRegion `json:"region"`
	Registered bool         `json:"registered"`
}

func region(loc startggprod.FoundPlayerUserLocationAddress) searchRegion {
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

func (h *attendeesHandler) searchPlayers(c *gin.Context) {
	text := strings.TrimSpace(c.Query("q"))
	if len([]rune(text)) < minSearch {
		c.JSON(http.StatusOK, searchResponse{Players: []foundPlayer{}})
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

	// Without the login, past Octagon players still show; none can be added until it's fixed.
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

	resp := searchResponse{Players: results}
	if login {
		resp.Error, resp.Code = loginMessage, wire.CodeNotLoggedIn
	} else if findErr != nil {
		resp.Error = "start.gg's search failed, so only players who have been to an Octagon are shown"
	}
	c.JSON(http.StatusOK, resp)
}

// addRequest's omitempty fields may be left out.
type addRequest struct {
	Tournament string `json:"tournament,omitempty"`
	// PlayerID is empty for a player without a start.gg account.
	PlayerID string `json:"playerId,omitempty"`
	Prefix   string `json:"prefix,omitempty"`
	GamerTag string `json:"gamerTag"`
	Event    string `json:"event"`
}

func (h *attendeesHandler) add(c *gin.Context) {
	var req addRequest
	if !bindJSON(c, &req) {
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
		conflict(c, fmt.Sprintf("%s has already started, so no one can join it", event.Name))
		return
	}
	for _, p := range reg.participants {
		same := playerID != 0 && startgg.ToString(p.Player.Id) == req.PlayerID
		if playerID == 0 && strings.EqualFold(p.GamerTag, req.GamerTag) {
			conflict(c, fmt.Sprintf("someone named %s is already registered: if it's someone else, give them a different tag", p.GamerTag))
			return
		}
		if same {
			conflict(c, fmt.Sprintf("%s is already registered", p.GamerTag))
			return
		}
	}
	tournamentID, err1 := strconv.Atoi(reg.tournament.ID)
	eventID, err2 := strconv.Atoi(event.ID)
	if err := cmp.Or(err1, err2); err != nil {
		serverError(c, "read tournament", fmt.Errorf("start.gg gave an unexpected ID: %w", err))
		return
	}

	// Finish even if the TO closes the page.
	ctx := context.WithoutCancel(c.Request.Context())
	participantID, err := startggprod.Register(ctx, tournamentID, eventID, startggprod.NewPlayer{
		PlayerID: playerID, Prefix: req.Prefix, GamerTag: req.GamerTag,
	})
	// Even on an error, start.gg may have added them.
	h.registrations.clear()
	if err != nil {
		startggProdError(c, h.session, "add attendee", err)
		return
	}
	c.JSON(http.StatusOK, addResponse{ParticipantID: strconv.Itoa(participantID), GamerTag: req.GamerTag, Event: event.Name})
}
