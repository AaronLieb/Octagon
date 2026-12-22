package conflicts

import (
	"cmp"
	"slices"

	"github.com/AaronLieb/octagon/brackets"
)

// Unresolved is a conflict, or set request, that a seeding goes against.
type Unresolved struct {
	Conflict
	// Meets lists the rounds its players could meet in, earliest first. For a
	// request, these are where they meet instead of the round asked for.
	Meets []brackets.Round
}

// ListUnresolved returns the conflicts and set requests that a seeding goes
// against, with where their players would meet.
func ListUnresolved(bracket *brackets.Bracket, conflicts []Conflict, players []brackets.Player) []Unresolved {
	roundMap := buildRoundMap(bracket)
	var out []Unresolved
	for _, con := range listUnresolvedConflicts(bracket, ForPlayers(conflicts, players), players) {
		u := Unresolved{Conflict: con}
		for _, s := range bracket.Sets {
			if s == nil || !con.check(players[s.Player1-1].ID, players[s.Player2-1].ID) {
				continue
			}
			if r, ok := roundMap[s]; ok {
				u.Meets = append(u.Meets, r)
			}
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
