package conflicts

import (
	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

// ForPlayers returns the conflicts with at least two players entered, and the set requests
// with all of them: unmeetable requests would count against every seeding the resolver tries.
func ForPlayers(conflicts []Conflict, players []brackets.Player) []Conflict {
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
