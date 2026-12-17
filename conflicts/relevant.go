package conflicts

import (
	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

// forPlayers returns the conflicts that matter to a seeding of players. A
// conflict matters if at least two of its players are entered, and a set
// request only if all of them are. The rest can't be broken or can't be met
// whatever the seeding: checking them would only slow the resolver down, and
// unmet requests would count against every seeding it tries.
func forPlayers(conflicts []Conflict, players []brackets.Player) []Conflict {
	entered := make(map[string]bool, len(players))
	for _, p := range players {
		entered[startgg.ToString(p.ID)] = true
	}
	var out []Conflict
	for _, con := range conflicts {
		in := 0
		for _, p := range con.Players {
			if entered[startgg.ToString(p.ID)] {
				in++
			}
		}
		if in >= 2 && (!con.isRequest() || in == len(con.Players)) {
			out = append(out, con)
		}
	}
	return out
}
