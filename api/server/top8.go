package server

import (
	"context"
	"net/http"
	"time"

	"github.com/AaronLieb/octagon/alts"
	"github.com/AaronLieb/octagon/results"
	"github.com/gin-gonic/gin"
)

const (
	top8Places       = 8
	redemptionPlaces = 3
	// top8Characters is a player's main and two more.
	top8Characters = 3
)

type top8Response struct {
	Name    string     `json:"name"`
	Slug    string     `json:"slug"` // without "tournament/"
	StartAt *time.Time `json:"startAt,omitempty"`
	// Entrants is how many players singles had.
	Entrants int `json:"entrants"`
	// Finished is whether singles is over, with its top 8 placed: there is no graphic to draw before.
	Finished bool         `json:"finished"`
	Top8     []top8Player `json:"top8"`
	// Redemption is redemption's top 3: empty if it didn't run, or isn't over.
	Redemption []top8Player `json:"redemption"`
	// RedemptionUnfinished is whether redemption has started and isn't over.
	RedemptionUnfinished bool `json:"redemptionUnfinished,omitempty"`
}

type top8Player struct {
	ID        string `json:"id"`
	Placement int    `json:"placement"`
	Tag       string `json:"tag"`
	Sponsor   string `json:"sponsor,omitempty"`
	// Characters are the ones they played in the event, most games first: empty if none were reported.
	Characters []top8Character `json:"characters"`
}

type top8Character struct {
	ID    int `json:"id"`
	Games int `json:"games"`
	// Costume is the one the TO chose for this player and character, 1 to 8: 1 if none was chosen.
	Costume int `json:"costume"`
}

type top8Handler struct {
	results    *resultsHandler
	tournament *tournamentHandler
	characters *memo[map[string][]results.Played]
}

func newTop8Handler(r *resultsHandler, t *tournamentHandler) *top8Handler {
	return &top8Handler{results: r, tournament: t, characters: newMemo[map[string][]results.Played](setsTTL)}
}

// placed is whether every one of an event's best players has their final placement.
func placed(event results.Event, places int) bool {
	if !event.Finished || len(event.Standings) == 0 {
		return false
	}
	for _, s := range event.Standings {
		if s.Placement <= places && s.Status != results.Out && s.Status != results.Champion {
			return false
		}
	}
	return true
}

// players are an event's best players with the characters they played in it.
func (h *top8Handler) players(ctx context.Context, short string, redemption bool, event results.Event, places int, costumes alts.Alts) ([]top8Player, error) {
	slug, err := h.results.eventSlug(ctx, short, redemption)
	if err != nil {
		return nil, err
	}
	played, err := h.characters.get(ctx, slug, func(ctx context.Context) (map[string][]results.Played, error) {
		return results.FetchCharacters(ctx, slug)
	})
	if err != nil {
		return nil, err
	}
	out := []top8Player{}
	for _, s := range event.Standings {
		if s.Placement == 0 || s.Placement > places || len(out) == places {
			continue
		}
		p := top8Player{ID: s.PlayerID, Placement: s.Placement, Tag: s.Tag, Sponsor: results.Sponsor(s.Name, s.Tag), Characters: []top8Character{}}
		for i, c := range played[s.PlayerID] {
			if i == top8Characters {
				break
			}
			p.Characters = append(p.Characters, top8Character{ID: c.Character, Games: c.Games, Costume: costumes.Of(s.PlayerID, c.Character)})
		}
		out = append(out, p)
	}
	return out, nil
}

// get answers what the top 8 graphic shows.
func (h *top8Handler) get(c *gin.Context) {
	ctx, short := c.Request.Context(), tournamentParam(c)
	info, err := h.tournament.fetch(ctx, short)
	if err != nil {
		serverError(c, "get tournament", err)
		return
	}
	if info == nil {
		notFound(c, "start.gg has no tournament called "+short+": check the slug in its address")
		return
	}
	singles, err := h.results.event(ctx, short, false)
	if err != nil {
		serverError(c, "fetch results", err)
		return
	}
	out := top8Response{
		Name: info.Name, Slug: info.Slug, StartAt: info.StartAt, Entrants: len(singles.Standings),
		Finished: placed(singles, top8Places), Top8: []top8Player{}, Redemption: []top8Player{},
	}
	if !out.Finished {
		c.JSON(http.StatusOK, out)
		return
	}
	costumes, err := alts.All()
	if err != nil {
		serverError(c, "read the saved costumes", err)
		return
	}
	if out.Top8, err = h.players(ctx, short, false, singles, top8Places, costumes); err != nil {
		serverError(c, "fetch the top 8's characters", err)
		return
	}
	redemption, err := h.results.event(ctx, short, true)
	if err != nil {
		serverError(c, "fetch redemption's results", err)
		return
	}
	switch {
	case placed(redemption, redemptionPlaces):
		if out.Redemption, err = h.players(ctx, short, true, redemption, redemptionPlaces, costumes); err != nil {
			serverError(c, "fetch redemption's characters", err)
			return
		}
	case redemption.Started:
		out.RedemptionUnfinished = true
	}
	c.JSON(http.StatusOK, out)
}
