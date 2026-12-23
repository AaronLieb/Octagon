package conflicts

import (
	"cmp"
	"slices"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

// Unresolved is a conflict, or set request, that a seeding goes against.
type Unresolved struct {
	Conflict
	// Meets lists the rounds its players could meet in, earliest first. For a
	// request, these are where they meet instead of the round asked for.
	Meets []brackets.Round
}

// ListUnresolved returns the conflicts and set requests that a seeding goes
// against, with where their players would meet. A conflict of more than two
// names only the players who meet, not everyone in it, who may not even be
// entered.
func ListUnresolved(bracket *brackets.Bracket, conflicts []Conflict, players []brackets.Player) []Unresolved {
	roundMap := buildRoundMap(bracket)
	var out []Unresolved
	for _, con := range listUnresolvedConflicts(bracket, ForPlayers(conflicts, players), players) {
		u := Unresolved{Conflict: con}
		meet := map[string]bool{}
		for _, s := range bracket.Sets {
			if s == nil {
				continue
			}
			p1, p2 := players[s.Player1-1].ID, players[s.Player2-1].ID
			if !con.check(p1, p2) {
				continue
			}
			r, ok := roundMap[s]
			if ok {
				u.Meets = append(u.Meets, r)
			}
			if con.Round == nil || (ok && r == *con.Round) {
				meet[startgg.ToString(p1)], meet[startgg.ToString(p2)] = true, true
			}
		}
		if !con.isRequest() {
			u.Players = slices.DeleteFunc(slices.Clone(con.Players), func(p Player) bool { return !meet[startgg.ToString(p.ID)] })
		}
		slices.SortFunc(u.Meets, earliest)
		u.Meets = slices.Compact(u.Meets)
		out = append(out, u)
	}
	return out
}

// earliest orders rounds as a double-elimination bracket plays them: WR1, LR1, WR2, LR2...
func earliest(a, b brackets.Round) int {
	if c := cmp.Compare(a.Number, b.Number); c != 0 {
		return c
	}
	return cmp.Compare(boolRank(a.Losers), boolRank(b.Losers))
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}
