package conflicts

import (
	"slices"
	"testing"

	"github.com/AaronLieb/octagon/brackets"
)

func TestListUnresolved(t *testing.T) {
	players := make([]brackets.Player, 8)
	for i := range players {
		players[i] = brackets.Player{Name: string(rune('A' + i)), ID: i + 1}
	}
	bracket := brackets.CreateBracket(len(players))
	lr1 := brackets.Round{Losers: true, Number: 1}
	// Seeds 4 and 5 meet in WR1; 1 and 2 only in the final.
	cons := []Conflict{
		{Priority: 3, Reason: "crew", Players: []Player{{Name: "D", ID: 4}, {Name: "E", ID: 5}}},
		{Priority: 1, Reason: "far apart", Players: []Player{{Name: "A", ID: 1}, {Name: "H", ID: 8}}, Round: &lr1},
		{Priority: -2, Reason: "rivals", Players: []Player{{Name: "A", ID: 1}, {Name: "B", ID: 2}}, Round: &lr1},
		{Priority: -1, Reason: "met", Players: []Player{{Name: "A", ID: 1}, {Name: "H", ID: 8}}},
	}
	got := ListUnresolved(bracket, cons, players)
	if len(got) != 2 {
		t.Fatalf("got %d unresolved, want the crew conflict and the rivals request: %+v", len(got), got)
	}
	if got[0].Reason != "crew" || len(got[0].Meets) == 0 || got[0].Meets[0] != (brackets.Round{Number: 1}) {
		t.Errorf("crew = %+v, want them meeting in WR1", got[0])
	}
	for _, u := range got {
		if !slices.IsSortedFunc(u.Meets, earliest) {
			t.Errorf("%s meets in %v, not earliest first", u.Reason, u.Meets)
		}
	}
	if got[1].Reason != "rivals" {
		t.Errorf("second = %+v, want the rivals request", got[1])
	}
	for _, r := range got[1].Meets {
		if r == lr1 {
			t.Errorf("rivals meet in %v, the round they asked for, yet are unresolved", r)
		}
	}
}

func TestListUnresolvedNamesOnlyThePlayersWhoMeet(t *testing.T) {
	players := make([]brackets.Player, 8)
	for i := range players {
		players[i] = brackets.Player{Name: string(rune('A' + i)), ID: i + 1}
	}
	bracket := brackets.CreateBracket(len(players))
	// A crew of three: D and E meet in WR1, and Z isn't entered.
	cons := []Conflict{
		{Priority: 3, Reason: "crew", Players: []Player{{Name: "Z", ID: 99}, {Name: "D", ID: 4}, {Name: "E", ID: 5}}},
	}
	got := ListUnresolved(bracket, cons, players)
	if len(got) == 0 || got[0].Reason != "crew" {
		t.Fatalf("got %+v, want the crew conflict", got)
	}
	var names []string
	for _, p := range got[0].Players {
		names = append(names, p.Name)
	}
	if !slices.Equal(names, []string{"D", "E"}) {
		t.Errorf("crew names %v, want only D and E, who meet", names)
	}
	if len(cons[0].Players) != 3 {
		t.Errorf("the saved conflict was changed: %+v", cons[0])
	}
}
