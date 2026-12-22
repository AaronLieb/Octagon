package conflicts

import (
	"testing"

	"github.com/AaronLieb/octagon/brackets"
)

func TestForPlayers(t *testing.T) {
	players := []brackets.Player{{Name: "A", ID: 1}, {Name: "B", ID: float64(2)}, {Name: "C", ID: "3"}}
	tests := []struct {
		name     string
		priority int
		ids      []any
		want     bool
	}{
		{"both entered", 2, []any{1, 2}, true},
		{"IDs of other types", 2, []any{"1", 3}, true},
		{"one entered", 3, []any{1, 9}, false},
		{"none entered", 1, []any{8, 9}, false},
		{"two of a group entered", 1, []any{1, 9, 3}, true},
		{"request, both entered", -2, []any{1, 2}, true},
		{"request, one missing", -3, []any{1, 9}, false},
		{"request in a group, one missing", -1, []any{1, 2, 9}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			con := Conflict{Priority: tt.priority}
			for _, id := range tt.ids {
				con.Players = append(con.Players, Player{ID: id})
			}
			if got := len(ForPlayers([]Conflict{con}, players)) == 1; got != tt.want {
				t.Errorf("kept = %v, want %v", got, tt.want)
			}
		})
	}
}

// Regression: a set request with a player who isn't entered was listed as
// unresolved, and counted against every seeding the resolver tried.
func TestRequestsForAbsentPlayersAreIgnored(t *testing.T) {
	players := make([]brackets.Player, 8)
	for i := range players {
		players[i] = brackets.Player{Name: string(rune('A' + i)), ID: i + 1, Rating: float64(100 - i)}
	}
	bracket := brackets.CreateBracket(len(players))
	var cons []Conflict
	for i := range 8 {
		cons = append(cons, Conflict{Priority: -3, Players: []Player{{ID: i + 1}, {ID: 100 + i}}})
	}
	if got := ListUnresolved(bracket, cons, players); len(got) != 0 {
		t.Errorf("unresolved = %+v, want none: nobody they ask for is entered", got)
	}
	result := ResolveConflicts(bracket, cons, players)
	for i, p := range result {
		if p.Name != players[i].Name {
			t.Fatalf("seeding moved players with nothing to resolve: %v", result)
		}
	}
}
