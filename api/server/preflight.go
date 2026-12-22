package server

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/payments"
	"github.com/AaronLieb/octagon/ratings"
	"github.com/AaronLieb/octagon/seeding"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

// preflight is what a TO checks before seeding an event: who is entered and
// checked in, who has no rating, and the saved conflicts and biases that apply.
type preflight struct {
	Entered   int `json:"entered"`
	CheckedIn int `json:"checkedIn"`
	Pools     int `json:"pools"`
	// Unrated players are seeded as if rated 0.
	Unrated []seedPlayer `json:"unrated"`
	// Absent players are entered but not checked in. Seeding still counts them.
	Absent    []seedPlayer        `json:"absent"`
	Conflicts []preflightConflict `json:"conflicts"`
	Biases    []preflightBias     `json:"biases"`
	// Skipped counts saved conflicts that don't apply tonight.
	Skipped int `json:"skipped"`
}

// preflightConflict is a saved conflict, or set request, with its players entered tonight.
type preflightConflict struct {
	ID       string       `json:"id"`
	Players  []seedPlayer `json:"players"`
	Priority int          `json:"priority"`
	Reason   string       `json:"reason"`
	Request  bool         `json:"request"`
	Round    string       `json:"round,omitempty"`
}

type preflightBias struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	SPR    float64 `json:"spr"`
	Reason string  `json:"reason"`
}

// rating looks up a player's rating, as seeding does. Tests replace it, so
// that nothing reaches Firebase.
var rating = ratings.Get

// getPreflight answers GET /api/seed/preflight?tournament=&redemption=true.
// Only manual conflicts are listed: recent matchups come from start.gg's sets,
// which would cost a request for every past bracket.
func getPreflight(c *gin.Context) {
	ctx := c.Request.Context()
	tournamentSlug, ok := resolveTournament(c, c.Query("tournament"))
	if !ok {
		return
	}
	eventSlug := startgg.EventSlug(tournamentSlug, startgg.EventName(c.Query("redemption") == "true"))
	entrants, err := startgg.AllEntrants(ctx, eventSlug)
	if err != nil {
		serverError(c, "fetch entrants", err)
		return
	}
	records, err := payments.ForTournament(tournamentSlug)
	if err != nil {
		serverError(c, "read check-ins", err)
		return
	}

	out := preflight{Pools: 1, Unrated: []seedPlayer{}, Absent: []seedPlayer{}, Conflicts: []preflightConflict{}, Biases: []preflightBias{}}
	var players []brackets.Player
	for _, entrant := range entrants {
		if len(entrant.Participants) == 0 {
			continue
		}
		p := entrant.Participants[0]
		player := seedPlayer{ID: startgg.ToString(p.Player.Id), Name: p.GamerTag}
		players = append(players, brackets.Player{Name: p.GamerTag, ID: p.Player.Id})
		out.Entered++
		if records[player.ID].Payment != payments.None {
			out.CheckedIn++
		} else {
			out.Absent = append(out.Absent, player)
		}
		// From the cache when fresh, as seeding reads them: this warms it.
		if _, err := rating(ctx, p.Player.Id); err != nil {
			out.Unrated = append(out.Unrated, player)
		}
		if b, ok := config.ActiveBias(p.Player.Id); ok {
			out.Biases = append(out.Biases, preflightBias{ID: player.ID, Name: p.GamerTag, SPR: b.SPR, Reason: b.Reason})
		}
	}
	if out.Entered > 0 {
		out.Pools = seeding.Pools(ctx, eventSlug)
	}

	names := map[string]string{}
	for _, p := range players {
		names[startgg.ToString(p.ID)] = p.Name
	}
	saved := conflicts.GetConflicts(nil)
	tonight := conflicts.ForPlayers(saved, players)
	out.Skipped = len(saved) - len(tonight)
	for _, con := range tonight {
		pc := preflightConflict{ID: con.Key(), Priority: con.Priority, Reason: con.Reason, Request: con.Priority < 0}
		for _, p := range con.Players {
			id := startgg.ToString(p.ID)
			if name, ok := names[id]; ok { // only those entered tonight, by tonight's tag
				pc.Players = append(pc.Players, seedPlayer{ID: id, Name: name})
			}
		}
		if con.Round != nil {
			pc.Round = con.Round.String()
		}
		out.Conflicts = append(out.Conflicts, pc)
	}
	byName := func(a, b seedPlayer) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }
	slices.SortFunc(out.Unrated, byName)
	slices.SortFunc(out.Absent, byName)
	slices.SortFunc(out.Biases, func(a, b preflightBias) int { return cmp.Compare(b.SPR, a.SPR) })

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}
