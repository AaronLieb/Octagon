package tournament

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestParseScores(t *testing.T) {
	for _, tt := range []struct {
		display string
		tags    [2]string
		want    [2]string
	}{
		{"TS | JDV 3 - Cid 0", [2]string{"JDV", "Cid"}, [2]string{"3", "0"}},
		// start.gg names the players in either order.
		{"Cid 2 - TS | JDV 1", [2]string{"JDV", "Cid"}, [2]string{"1", "2"}},
		{"EC | TRC | Shweepy 1 - Raiyihn 3", [2]string{"Raiyihn", "Shweepy"}, [2]string{"3", "1"}},
		// A tag that is a number.
		{"1 3 - 2 2", [2]string{"1", "2"}, [2]string{"3", "2"}},
		{"Alice DQ - Bob 0", [2]string{"Alice", "Bob"}, [2]string{"DQ", "0"}},
		// Reported with only a winner.
		{"", [2]string{"Alice", "Bob"}, [2]string{}},
	} {
		if got := parseScores(tt.display, tt.tags); got != tt.want {
			t.Errorf("parseScores(%q) = %q, want %q", tt.display, got, tt.want)
		}
	}
}

// The bracket has every set: done, ready, and laid out without players yet.
func TestFetchEventSetsBracket(t *testing.T) {
	done := `{"id":1,"round":1,"fullRoundText":"Winners Round 1","state":3,"winnerId":22,"displayScore":"Pre | Bob 2 - Alice 1",
		"phaseGroup":{"displayIdentifier":"1","phase":{"name":"Bracket"}},"slots":[
		{"prereqType":"seed","prereqId":"501","entrant":{"id":11,"participants":[{"player":{"id":1,"gamerTag":"Alice"}}]}},
		{"prereqType":"seed","prereqId":"502","entrant":{"id":22,"participants":[{"player":{"id":2,"gamerTag":"Bob"}}]}}]}`
	later := `{"id":"preview_9_1","round":2,"fullRoundText":"Winners Final","state":1,
		"phaseGroup":{"displayIdentifier":"1","phase":{"name":"Bracket"}},"slots":[
		{"prereqType":"set","prereqId":"1","entrant":{"id":22,"participants":[{"player":{"id":2,"gamerTag":"Bob"}}]}},
		{"prereqType":"set","prereqId":"preview_9_2","entrant":null}]}`
	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1, done, later))})
	got, err := FetchEventSets(context.Background(), "e", false)
	if err != nil {
		t.Fatal(err)
	}
	want := []BracketSet{
		{ID: "1", SetID: 1, Round: 1, RoundText: "WR1", Phase: "Bracket", State: 3, Winner: 2, Scores: [2]string{"1", "2"},
			Slots: [2]BracketSlot{
				{Player: Player{Name: "Alice", ID: 1}, Entrant: 11, SeedID: "501"},
				{Player: Player{Name: "Bob", ID: 2}, Entrant: 22, SeedID: "502"},
			}},
		{ID: "preview_9_1", Round: 2, RoundText: "WF", Phase: "Bracket", State: 1,
			Slots: [2]BracketSlot{
				{Player: Player{Name: "Bob", ID: 2}, Entrant: 22, From: "1"},
				{From: "preview_9_2"},
			}},
	}
	if !reflect.DeepEqual(got.Bracket, want) {
		t.Errorf("bracket:\n got %+v\nwant %+v", got.Bracket, want)
	}
}

func TestPoolsInBracket(t *testing.T) {
	set := func(id, phase, pool string) string {
		return `{"id":"` + id + `","round":1,"state":1,"phaseGroup":{"displayIdentifier":"` + pool + `","phase":{"name":"` + phase + `"}},"slots":[]}`
	}
	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1,
		set("a", "Pools", "1"), set("b", "Pools", "2"), set("c", "Top 16", "1")))})
	got, err := FetchEventSets(context.Background(), "e", false)
	if err != nil {
		t.Fatal(err)
	}
	var pools []string
	for _, s := range got.Bracket {
		pools = append(pools, s.Phase+"/"+s.Pool)
	}
	if want := []string{"Pools/Pool 1", "Pools/Pool 2", "Top 16/"}; !reflect.DeepEqual(pools, want) {
		t.Errorf("pools %q, want %q", pools, want)
	}
}

// Everyone gets their seed in the first phase, and a Top 16's slots say
// which pool their player comes from.
func TestSeeds(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"GetEventSeeds": startggtest.JSON(`{"event":{"phases":[
		{"name":"Top 16","phaseOrder":2,"seeds":{"nodes":[
			{"id":901,"seedNum":1,"entrant":{"id":22},"phaseGroup":{"id":30,"displayIdentifier":"1"},"progressionSource":{"originPhaseGroup":{"id":20}}},
			{"id":902,"seedNum":2,"entrant":null,"phaseGroup":{"id":30,"displayIdentifier":"1"},"progressionSource":{"originPhaseGroup":{"id":21}}}]}},
		{"name":"Pools","phaseOrder":1,"seeds":{"nodes":[
			{"id":501,"seedNum":1,"entrant":{"id":11},"phaseGroup":{"id":20,"displayIdentifier":"1"},"progressionSource":null},
			{"id":502,"seedNum":2,"entrant":{"id":22},"phaseGroup":{"id":21,"displayIdentifier":"2"},"progressionSource":null}]}}]}}`)})
	seeds, err := FetchSeeds(context.Background(), "e")
	if err != nil {
		t.Fatal(err)
	}
	got := seeds.Apply([]BracketSet{{Slots: [2]BracketSlot{{Entrant: 22, SeedID: "901"}, {SeedID: "902"}}}})
	want := [2]BracketSlot{{Entrant: 22, Seed: 2, SeedID: "901", FromPool: "Pool 1"}, {SeedID: "902", FromPool: "Pool 2"}}
	if got[0].Slots != want {
		t.Errorf("slots %+v, want %+v", got[0].Slots, want)
	}
}

// A Top 16's slots name the pool set their player comes from, as start.gg has
// it: through a seed, or a bye set it doesn't list. #200's, where half of the
// first losers sets' sources were guessed wrong without it.
func TestSeedsSayWhichPoolSetFeedsEachSlot(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetEventSeeds": startggtest.JSON(`{"event":{"phases":[{"name":"Pools","phaseOrder":1,"seeds":{"nodes":[]}},{"name":"Top 16","phaseOrder":2,"seeds":{"nodes":[]}}]}}`),
		"GetSetProgressions": startggtest.JSON(`{"event":{"sets":{"pageInfo":{"totalPages":1},"nodes":[
			{"id":111441786,"winnerProgressionSeed":{"id":43140009},"loserProgressionSeed":{"id":43140023}},
			{"id":111441817,"winnerProgressionSeed":{"id":43140017},"loserProgressionSeed":null},
			{"id":111441779,"winnerProgressionSeed":null,"loserProgressionSeed":null}]}}}`),
		"GetEventPhaseGroups": startggtest.JSON(`{"event":{"phases":[{"id":1,"name":"Pools","phaseGroups":{"nodes":[{"id":10},{"id":11}]}},{"id":2,"name":"Top 16","phaseGroups":{"nodes":[{"id":3571383}]}}]}}`),
		"GetByeSets": startggtest.JSON(`{"phaseGroup":{"sets":{"pageInfo":{"totalPages":1},"nodes":[
			{"id":"preview_3571383_-2_0","slots":[{"prereqType":"seed","prereqId":"43140017"},{"prereqType":"bye","prereqId":"preview_3571383_-1_0"}]},
			{"id":"preview_3571383_-2_5","slots":[{"prereqType":"seed","prereqId":"43140023"},{"prereqType":"bye","prereqId":"preview_3571383_-1_5"}]},
			{"id":"preview_3571383_2_0","slots":[{"prereqType":"seed","prereqId":"43140009"},{"prereqType":"seed","prereqId":"43140015"}]}]}}}`),
	})
	seeds, err := FetchSeeds(context.Background(), "e")
	if err != nil {
		t.Fatal(err)
	}
	got := seeds.Apply([]BracketSet{
		{Slots: [2]BracketSlot{{SeedID: "43140009"}, {SeedID: "43140099"}}},
		{Slots: [2]BracketSlot{{From: "preview_3571383_-2_0"}, {From: "preview_3571383_-2_5"}}},
		// Regression: a first winners set holds seeds too, but the set after it
		// takes its winner, not a pool set's.
		{Slots: [2]BracketSlot{{From: "preview_3571383_2_0"}, {}}},
	})
	want := [][2]BracketSlot{
		{{SeedID: "43140009", FromSet: "111441786"}, {SeedID: "43140099"}},
		{{From: "preview_3571383_-2_0", FromSet: "111441817"}, {From: "preview_3571383_-2_5", FromSet: "111441786", FromLoser: true}},
		{{From: "preview_3571383_2_0"}, {}},
	}
	for i := range want {
		if got[i].Slots != want[i] {
			t.Errorf("set %d: slots %+v, want %+v", i, got[i].Slots, want[i])
		}
	}
	// Only the later phase's byes are read.
	if calls := fake.Calls("GetByeSets"); len(calls) != 1 || calls[0].Vars["phaseGroupId"] != float64(3571383) {
		t.Errorf("bye requests: %+v", calls)
	}
}

// Regression: seeds read before #200's Top 16 started named its bye sets by
// their preview IDs, so once started its first losers sets had no sources.
func TestSeedsStale(t *testing.T) {
	seeds := Seeds{feeds: map[string]feed{"preview_1_-2_0": {set: "p1"}}}
	pool := BracketSet{ID: "p1", Pool: "Pool 1", Slots: [2]BracketSlot{{From: "pool-bye"}, {}}}
	tests := []struct {
		name string
		top  BracketSlot
		want bool
	}{
		{"known bye", BracketSlot{From: "preview_1_-2_0"}, false},
		{"listed set", BracketSlot{From: "p1"}, false},
		{"seed", BracketSlot{SeedID: "9"}, false},
		{"bye with a new ID", BracketSlot{From: "111613006"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sets := []BracketSet{pool, {ID: "t", Slots: [2]BracketSlot{tt.top, {}}}}
			if got := seeds.Stale(sets); got != tt.want {
				t.Errorf("Stale = %v, want %v", got, tt.want)
			}
		})
	}
	// Without pools, nothing is known and nothing is stale.
	if (Seeds{}).Stale([]BracketSet{{ID: "t", Slots: [2]BracketSlot{{From: "bye"}, {}}}}) {
		t.Error("seeds of one phase stale")
	}
}

// A bracket of one phase has no pools to come from: nothing more is read.
func TestSeedsOfOnePhaseReadNoMore(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetEventSeeds": startggtest.JSON(`{"event":{"phases":[{"name":"Bracket","phaseOrder":1,"seeds":{"nodes":[]}}]}}`),
	})
	if _, err := FetchSeeds(context.Background(), "e"); err != nil {
		t.Fatal(err)
	}
	if n := len(fake.Calls("GetSetProgressions")) + len(fake.Calls("GetByeSets")); n != 0 {
		t.Errorf("%d more requests", n)
	}
}

// Regression: a Top 16's losers side starts with sets of a player and a bye,
// which start.gg doesn't list, and it named the round after them "Losers
// Round 1". A pool's first losers round, fed by a listed set, keeps its name.
func TestRoundsAfterMissingByes(t *testing.T) {
	set := func(id string, round int, text, phase string, from ...string) string {
		return inPool(id, round, text, phase, "1", from...)
	}
	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1,
		set("w", 1, "Winners Quarter-Final", "Top 16"),
		set("a", -3, "Losers Round 1", "Top 16", "bye1", "bye2"),
		set("b", -4, "Losers Round 2", "Top 16", "w", "a"),
		// A reset doesn't count as taking a winners set's loser.
		set("gf", 2, "Grand Final", "Top 16", "w", "b"),
		set("gfr", 2, "Grand Final Reset", "Top 16", "gf", "gf"),
		set("pw", 1, "Winners Round 1", "Pools"),
		set("pl", -4, "Losers Round 1", "Pools", "pw", "bye3"),
	))})
	got, err := FetchEventSets(context.Background(), "e", false)
	if err != nil {
		t.Fatal(err)
	}
	var rounds []string
	for _, s := range got.Bracket {
		rounds = append(rounds, s.ID+" "+s.RoundText)
	}
	if want := []string{"w WQF", "a LR2", "b LR3", "gf GF", "gfr GFR", "pw WR1", "pl LR1"}; !reflect.DeepEqual(rounds, want) {
		t.Errorf("rounds %q, want %q", rounds, want)
	}
}

// Regression: #191's redemption. Its first-round losers wait for their first
// losers set through byes start.gg doesn't list, so the first listed losers
// round was taken for the second, LR2.
func TestFirstLosersRoundAfterByes(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1,
		inPool("w1", 1, "Winners Round 1", "Bracket", "1"),
		inPool("w2", 1, "Winners Round 1", "Bracket", "1"),
		inPool("wf", 2, "Winners Final", "Bracket", "1", "w1", "w2"),
		inPool("l1", -3, "Losers Round 1", "Bracket", "1", "bye1", "bye2"),
		inPool("lf", -4, "Losers Final", "Bracket", "1", "wf", "l1"),
	))})
	got, err := FetchEventSets(context.Background(), "e", false)
	if err != nil {
		t.Fatal(err)
	}
	if s := got.Bracket[3]; s.ID != "l1" || s.RoundText != "LR1" {
		t.Errorf("%s is %s, want l1 LR1", s.ID, s.RoundText)
	}
}

// Regression: start.gg names a pool's last winners round "Winners
// Quarter-Final", like the Top 16's first, so the bracket showed WQF twice.
func TestPoolRoundsAreNumbered(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1,
		inPool("p1", 1, "Winners Round 1", "Pools", "1"),
		inPool("p2", 2, "Winners Quarter-Final", "Pools", "1"),
		inPool("p3", 2, "Winners Quarter-Final", "Pools", "2"),
		inPool("p4", -4, "Losers Round 1", "Pools", "1", "p1", "bye"),
		inPool("p5", -5, "Losers Quarter-Final", "Pools", "1", "p4", "p2"),
		inPool("t1", 1, "Winners Quarter-Final", "Top 16", "1"),
	))})
	got, err := FetchEventSets(context.Background(), "e", false)
	if err != nil {
		t.Fatal(err)
	}
	var rounds []string
	for _, s := range got.Bracket {
		rounds = append(rounds, s.ID+" "+s.RoundText)
	}
	if want := []string{"p1 WR1", "p2 WR2", "p3 WR2", "p4 LR1", "p5 LR2", "t1 WQF"}; !reflect.DeepEqual(rounds, want) {
		t.Errorf("rounds %q, want %q", rounds, want)
	}
}

// inPool is a set in a pool of a phase, with the sets its players come from.
func inPool(id string, round int, text, phase, pool string, from ...string) string {
	slots := make([]string, len(from))
	for i, f := range from {
		slots[i] = `{"prereqType":"set","prereqId":"` + f + `"}`
	}
	return `{"id":"` + id + `","round":` + strconv.Itoa(round) + `,"fullRoundText":"` + text + `","state":1,
		"phaseGroup":{"displayIdentifier":"` + pool + `","phase":{"name":"` + phase + `"}},"slots":[` + strings.Join(slots, ",") + `]}`
}
