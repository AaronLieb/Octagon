package tournament

import (
	"fmt"
	"slices"
	"testing"

	"github.com/AaronLieb/octagon/startgg"
)

func TestSortForCalling(t *testing.T) {
	set := func(name string, round int, redemption bool, waiting ...string) Set {
		return Set{Round: name, round: round, IsRedemption: redemption, Waiting: waiting}
	}
	tests := []struct {
		name string
		sets []Set
		want []string
	}{
		{"losers before winners",
			[]Set{set("WR1", 1, false), set("LR1", -1, false)},
			[]string{"LR1", "WR1"}},
		{"someone waiting comes first",
			[]Set{set("WR2", 2, false), set("WR1", 1, false, "Alice")},
			[]string{"WR1", "WR2"}},
		{"losers comes first among sets someone is waiting on",
			[]Set{set("WR1", 1, false, "Alice", "Bob"), set("LR1", -1, false, "Carol")},
			[]string{"LR1", "WR1"}},
		{"more players waiting comes first",
			[]Set{set("WR1a", 1, false, "Alice"), set("WR1b", 1, false, "Bob", "Carol")},
			[]string{"WR1b", "WR1a"}},
		{"earlier rounds come first",
			[]Set{set("LR3", -3, false), set("LR1", -1, false)},
			[]string{"LR1", "LR3"}},
		{"main bracket losers before any Redemption set",
			[]Set{set("R LR1", -1, true, "Alice"), set("R WR1", 1, true, "Bob", "Carol"), set("LR4", -4, false)},
			[]string{"LR4", "R LR1", "R WR1"}},
		{"Redemption is weighed like main bracket winners",
			[]Set{set("WR3", 3, false), set("R WR1", 1, true, "Alice")},
			[]string{"R WR1", "WR3"}},
		{"otherwise start.gg's call order",
			[]Set{set("WR1a", 1, false), set("WR1b", 1, false), set("WR1c", 1, false)},
			[]string{"WR1a", "WR1b", "WR1c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			SortForCalling(tt.sets)
			var got []string
			for _, s := range tt.sets {
				got = append(got, s.Round)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWaitingPlayers(t *testing.T) {
	slot := func(prereqType, prereqID, player string) startgg.ReportableSetSlotsSetSlot {
		s := startgg.ReportableSetSlotsSetSlot{PrereqType: prereqType, PrereqId: prereqID}
		if player != "" {
			s.Entrant.Participants = []startgg.ReportableSetSlotsSetSlotEntrantParticipantsParticipant{{}}
			s.Entrant.Participants[0].Player.GamerTag = player
		}
		return s
	}
	node := func(state int, a, b startgg.ReportableSetSlotsSetSlot) startgg.ReportableSet {
		return startgg.ReportableSet{State: state, Slots: []startgg.ReportableSetSlotsSetSlot{a, b}}
	}
	nodes := []startgg.ReportableSet{
		// Alice waits in winners for the winner of set 1, Bob in losers for its loser.
		node(StateNotStarted, slot("set", "1", ""), slot("set", "9", "Alice")),
		node(StateNotStarted, slot("set", "7", "Bob"), slot("set", "1", "")),
		// Nobody waits on set 2 yet: both players are still to come.
		node(StateNotStarted, slot("set", "2", ""), slot("set", "3", "")),
		// A finished set holds nobody up.
		node(StateCompleted, slot("set", "4", ""), slot("set", "5", "Carol")),
		// Grand final reset: both players come from the grand final.
		node(StateNotStarted, slot("set", "6", ""), slot("set", "6", "")),
		// Ready sets are full, so they wait on nobody.
		node(StateReady, slot("seed", "11", "Dan"), slot("seed", "12", "Eve")),
	}
	got := waitingPlayers(nodes)
	want := map[string][]string{"1": {"Alice", "Bob"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
