package results

import (
	"fmt"
	"testing"
)

// played is a set between two players, finished if winner is set. b may be nil,
// for a player not known yet.
func played(id string, phase, round int, a, b, winner *Entrant) Set {
	// Players come from seeds in the first round, and from sets after it.
	from := "set"
	if round == 1 {
		from = "seed"
	}
	s := Set{ID: id, Phase: phase, Round: round, RoundText: fmt.Sprintf("Round %d", round), State: 1,
		Slots: [2]Slot{{PrereqType: from, Entrant: a}, {PrereqType: from, Entrant: b}}}
	if winner != nil {
		loser := a
		if winner == a {
			loser = b
		}
		s.State, s.Winner, s.Score = stateCompleted, winner.ID, fmt.Sprintf("%s 2 - %s 0", winner.Name, loser.Name)
	}
	return s
}

func player(n int) *Entrant {
	id := fmt.Sprint(n)
	return &Entrant{ID: id, Name: "P" + id, PlayerID: id, Tag: "P" + id}
}

// pool is a 4-player double-elimination pool that sends two players on: the
// winners final's winner and the losers final's winner. a beats everyone and c
// comes back through losers, beating d and then b.
func pool(prefix string, a, b, c, d *Entrant) []Set {
	return []Set{
		played(prefix+"w1", 1, 1, a, d, a),
		played(prefix+"w2", 1, 1, b, c, b),
		played(prefix+"wf", 1, 2, a, b, a),
		played(prefix+"l1", 1, -1, d, c, c),
		played(prefix+"lf", 1, -2, b, c, c),
	}
}

// Regression: an Octagon with pools and a top bracket put everyone knocked out
// late in pools in 3rd, ahead of the top bracket's players.
func TestComputePhases(t *testing.T) {
	p := make([]*Entrant, 9)
	for i := 1; i <= 8; i++ {
		p[i] = player(i)
	}
	var seeds []Seed
	for i := 1; i <= 8; i++ {
		seeds = append(seeds, Seed{PlayerID: p[i].PlayerID, Tag: p[i].Tag, Seed: i})
	}
	pools := append(pool("a", p[1], p[4], p[5], p[8]), pool("b", p[2], p[3], p[6], p[7])...)
	// The top bracket: 1, 2, 5 and 6, from pools.
	top := []Set{
		played("w1", 2, 1, p[1], p[6], p[1]),
		played("w2", 2, 1, p[2], p[5], p[2]),
		played("wf", 2, 2, p[1], p[2], p[1]),
		played("l1", 2, -1, p[6], p[5], p[5]),
		played("lf", 2, -2, p[2], p[5], p[2]),
		played("gf", 2, 3, p[1], p[2], p[1]),
	}

	placements := func(sets []Set) string {
		var out string
		for _, s := range Compute(sets, seeds, true) {
			out += fmt.Sprintf("%s:%d:%s ", s.Tag, s.Placement, s.Status)
		}
		return out
	}

	// Finished: the top bracket's four ahead of pools' four, who tie by round.
	want := "P1:1:champion P2:2:out P5:3:out P6:4:out P3:5:out P4:5:out P7:7:out P8:7:out "
	if got := placements(append(pools, top...)); got != want {
		t.Errorf("finished:\n got %s\nwant %s", got, want)
	}

	// Part way through the top bracket, a loss in pools doesn't count: 6 lost
	// once in pools and once in the top bracket, and is still in.
	early := append(append([]Set{}, pools...), top[0], played("w2", 2, 1, p[2], p[5], nil), played("l1", 2, -1, p[6], nil, nil))
	for _, s := range Compute(early, seeds, true) {
		if s.Tag == "P6" && (s.Status != Losers || s.Placement != 3) {
			t.Errorf("P6 = %s, %d; want still in losers, at worst 3rd", s.Status, s.Placement)
		}
		if s.Tag == "P4" && s.Placement != 5 {
			t.Errorf("P4, out in pools, = %d; want 5th", s.Placement)
		}
	}
}

// Regression: a top bracket took players from the first phase's losers side
// straight into its own losers side, where one loss knocked them out, and they
// were shown as still in.
func TestComputeTopBracketFromLosers(t *testing.T) {
	a, b, c, d := player(1), player(2), player(3), player(4)
	seeds := []Seed{{"1", "P1", 1}, {"2", "P2", 2}, {"3", "P3", 3}, {"4", "P4", 4}}
	sets := []Set{
		// The first phase sends 1 and 2 on from winners, and 3 from losers.
		played("w1", 1, 1, a, c, a),
		played("w2", 1, 1, b, d, b),
		played("l1", 1, -1, c, d, c),
		// The top bracket: 3 starts in losers.
		played("tw", 2, 1, a, b, a),
		played("tl", 2, -1, b, c, c),
		played("gf", 2, 2, a, c, a),
	}
	sets[3].Slots[1].PrereqType = "seed" // 2 starts the top bracket in winners
	sets[4].Slots[1].PrereqType = "seed" // and 3 in losers
	sets[5].Slots[0].PrereqID = "tw"     // 1 reaches grand finals from winners
	sets[5].Slots[1].PrereqID = "tl"     // and 3 from losers
	var got string
	for _, s := range Compute(sets, seeds, true) {
		got += fmt.Sprintf("%s:%d:%s ", s.Tag, s.Placement, s.Status)
	}
	// 2 lost once in the top bracket, in losers; 3 lost once, in grand finals.
	want := "P1:1:champion P3:2:out P2:3:out P4:4:out "
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// While the pools are on, the top bracket is laid out with no one in it yet,
// and players knocked out of pools are still placed behind its places.
func TestComputePoolsGoing(t *testing.T) {
	p := make([]*Entrant, 9)
	var seeds []Seed
	for i := 1; i <= 8; i++ {
		p[i] = player(i)
		seeds = append(seeds, Seed{PlayerID: p[i].PlayerID, Tag: p[i].Tag, Seed: i})
	}
	// Pool A is done; pool B is still in its first round.
	sets := append(pool("a", p[1], p[4], p[5], p[8]),
		played("bw1", 1, 1, p[2], p[7], nil), played("bw2", 1, 1, p[3], p[6], nil),
		played("bwf", 1, 2, nil, nil, nil), played("bl1", 1, -1, nil, nil, nil), played("blf", 1, -2, nil, nil, nil))
	// Pool B's first-round losers go to its losers round.
	sets[len(sets)-2].Slots = [2]Slot{{PrereqType: "set", PrereqID: "bw1"}, {PrereqType: "set", PrereqID: "bw2"}}
	// The top bracket's first round, waiting for its four players.
	sets = append(sets, played("w1", 2, 1, nil, nil, nil), played("w2", 2, 1, nil, nil, nil))
	got := map[string]Standing{}
	for _, s := range Compute(sets, seeds, true) {
		got[s.Tag] = s
	}
	if s := got["P8"]; s.Status != Out || s.Placement != 7 {
		t.Errorf("P8, out of pool A first: %s %d, want out 7th", s.Status, s.Placement)
	}
	if s := got["P4"]; s.Status != Out || s.Placement != 5 {
		t.Errorf("P4: %s %d, want out 5th", s.Status, s.Placement)
	}
	for _, tag := range []string{"P2", "P3", "P6", "P7"} {
		if s := got[tag]; s.Status != Winners || s.Placement < 5 {
			t.Errorf("%s, in pool B's first round: %s %d, want still in, at worst 5th or below", tag, s.Status, s.Placement)
		}
	}
}

// Regression: on Octagon #200, start.gg's Top 16 takes half its players into
// its losers side through sets it doesn't list, so only the other half were
// counted: everyone in pools was 9th, not 17th. And a player sure to go on to
// the Top 16 can do no worse than its last place.
func TestComputePoolsIntoHiddenSets(t *testing.T) {
	p := make([]*Entrant, 6)
	var seeds []Seed
	for i := 1; i <= 5; i++ {
		p[i] = player(i)
		seeds = append(seeds, Seed{PlayerID: p[i].PlayerID, Tag: p[i].Tag, Seed: i})
	}
	link := func(s Set, from ...string) Set {
		for i, id := range from {
			s.Slots[i] = Slot{PrereqType: "set", PrereqID: id}
		}
		return s
	}
	sets := []Set{
		// Pools: aw's loser goes through a set with a bye, which start.gg
		// doesn't list, to al, where they can still be knocked out. aq's loser
		// goes on to the top bracket's losers side whatever happens.
		played("aw", 1, 1, p[1], p[2], nil),
		link(played("al", 1, -1, nil, nil, nil), "aw-bye", ""),
		played("aq", 1, 2, p[4], p[5], nil),
		// The top bracket: four places, two from seeds and two from sets
		// start.gg doesn't list.
		played("tw", 2, 1, nil, nil, nil),
		link(played("tl1", 2, -1, nil, nil, nil), "preview_1", "preview_2"),
		link(played("tl2", 2, -2, nil, nil, nil), "tw", "tl1"),
		link(played("gf", 2, 2, nil, nil, nil), "tw", "tl2"),
	}
	sets[1].Slots[1] = Slot{PrereqType: "seed", Entrant: p[3]}
	got := map[string]int{}
	for _, s := range Compute(sets, seeds, true) {
		got[s.Tag] = s.Placement
	}
	// Knocked out in pools: behind the top bracket's four. Sure to go on: at
	// worst out in the top bracket's first losers round, 4th.
	want := map[string]int{"P1": 5, "P2": 5, "P3": 5, "P4": 4, "P5": 4}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("placements %v, want %v", got, want)
	}
}
