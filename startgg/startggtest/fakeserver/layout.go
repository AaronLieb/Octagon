package main

import (
	"fmt"
	"math/bits"

	"github.com/AaronLieb/octagon/brackets"
)

// ids hands out start.gg IDs, so that each kind looks like start.gg's and none collide.
type ids struct{ next map[string]int }

func newIDs() *ids {
	return &ids{next: map[string]int{
		"tournament": 800000, "event": 1300000, "phase": 1900000, "group": 3571000, "seed": 43140000,
		"set": 111441000, "participant": 20000000, "player": 5734000, "user": 6100000, "entrant": 25608000,
	}}
}

func (i *ids) new(kind string) int {
	i.next[kind]++
	return i.next[kind]
}

// lay lays out an event's bracket from its entrants in seed order, as start.gg does before it starts.
func (e *event) lay(id *ids) {
	if e.seedIDs == nil {
		e.seedIDs = map[*entrant]int{}
	}
	seedID := func(en *entrant) int {
		if e.seedIDs[en] == 0 {
			e.seedIDs[en] = id.new("seed")
		}
		return e.seedIDs[en]
	}
	first := &phase{id: id.new("phase"), name: "Bracket", order: 1}
	e.phases = []*phase{first}
	if e.layout == "pools" {
		first.name = "Pools"
	}
	if len(e.entrants) < 2 {
		first.groups = []*group{{id: id.new("group"), ident: "1", state: notStarted, phase: first}}
		for i, en := range e.entrants {
			first.seeds = append(first.seeds, &seed{id: seedID(en), num: i + 1, group: first.groups[0], entrant: en})
		}
		return
	}
	if e.layout != "pools" {
		g := &group{id: id.new("group"), ident: "1", state: notStarted, phase: first}
		first.groups = []*group{g}
		for i, en := range e.entrants {
			first.seeds = append(first.seeds, &seed{id: seedID(en), num: i + 1, group: g, entrant: en})
		}
		doubleElimination(g, first.seeds)
		return
	}

	pools := [2][]*seed{}
	for p := range pools {
		first.groups = append(first.groups, &group{id: id.new("group"), ident: fmt.Sprint(p + 1), state: notStarted, phase: first})
	}
	for i, en := range e.entrants {
		p, _ := brackets.PoolOf(i+1, 2)
		sd := &seed{id: seedID(en), num: i + 1, group: first.groups[p], entrant: en}
		first.seeds = append(first.seeds, sd)
		pools[p] = append(pools[p], sd)
	}
	top := &phase{id: id.new("phase"), name: "Top 16", order: 2}
	e.phases = append(e.phases, top)
	g := &group{id: id.new("group"), ident: "1", state: notStarted, phase: top}
	top.groups = []*group{g}
	for n := 1; n <= 16; n++ {
		if len(e.topSeedIDs) < n {
			e.topSeedIDs = append(e.topSeedIDs, id.new("seed"))
		}
		top.seeds = append(top.seeds, &seed{id: e.topSeedIDs[n-1], num: n, group: g})
	}
	var winners, losers [2][]*set
	for p := range pools {
		winners[p], losers[p] = pool(first.groups[p], pools[p])
	}
	feed := func(num int, s *set, loser bool) {
		top.seeds[num-1].from, top.seeds[num-1].loser = s, loser
	}
	// start.gg's seeds for #200: each pool's last winners sets, in bracket order, and its losers sets.
	for i, num := range [2][4]int{{1, 8, 4, 5}, {2, 7, 3, 6}} {
		for j := range num {
			feed(num[j], winners[i][j], false)
		}
	}
	for i, num := range [2][4]int{{13, 11, 16, 10}, {14, 12, 15, 9}} {
		for j := range num {
			feed(num[j], losers[i][j], false)
		}
	}
	topBracket(g, top.seeds)
}

func newSet(g *group, round, idRound, idx int, text string, a, b slot) *set {
	s := &set{key: fmt.Sprintf("preview_%d_%d_%d", g.id, idRound, idx), group: g, round: round, text: text, slots: [2]slot{a, b}, state: notStarted}
	g.sets = append(g.sets, s)
	return s
}

func seedSlot(seeds []*seed, n int) slot {
	if n > len(seeds) {
		return slot{kind: "bye"}
	}
	return slot{kind: "seed", seed: seeds[n-1]}
}

func from(s *set) slot    { return slot{kind: "set", set: s} }
func loserOf(s *set) slot { return slot{kind: "set", set: s, loser: true} }
func winnersText(r, k int) string {
	switch k - r {
	case 0:
		return "Winners Final"
	case 1:
		return "Winners Semi-Final"
	case 2:
		return "Winners Quarter-Final"
	}
	return fmt.Sprintf("Winners Round %d", r)
}

func losersText(r, last int) string {
	switch last - r {
	case 0:
		return "Losers Final"
	case 1:
		return "Losers Semi-Final"
	case 2:
		return "Losers Quarter-Final"
	}
	return fmt.Sprintf("Losers Round %d", r)
}

func firstRound(g *group, seeds []*seed, size, k int) []*set {
	order := brackets.CreateRound(size, 0)
	var round []*set
	for i := 0; i < size; i += 2 {
		round = append(round, newSet(g, 1, 1, i/2, winnersText(1, k), seedSlot(seeds, order[i]), seedSlot(seeds, order[i+1])))
	}
	return round
}

// doubleElimination is a whole bracket: winners, losers, grand finals and its reset.
func doubleElimination(g *group, seeds []*seed) {
	k := max(1, bits.Len(uint(len(seeds)-1)))
	size := 1 << k
	winners := [][]*set{firstRound(g, seeds, size, k)}
	for r := 2; r <= k; r++ {
		last := winners[len(winners)-1]
		var next []*set
		for i := 0; i < len(last); i += 2 {
			next = append(next, newSet(g, r, r, i/2, winnersText(r, k), from(last[i]), from(last[i+1])))
		}
		winners = append(winners, next)
	}
	lastLosers := 2*k - 2
	var losers []*set
	if k > 1 {
		for i := 0; i < len(winners[0]); i += 2 {
			losers = append(losers, newSet(g, -1, -1, i/2, losersText(1, lastLosers), loserOf(winners[0][i]), loserOf(winners[0][i+1])))
		}
	}
	lr := 1
	for m := 1; m < k; m++ {
		drop := winners[m]
		lr++
		var next []*set
		for i, s := range losers {
			// The drops alternate: reversed, then in order.
			j := len(drop) - 1 - i
			if m%2 == 0 {
				j = i
			}
			next = append(next, newSet(g, -lr, -lr, i, losersText(lr, lastLosers), loserOf(drop[j]), from(s)))
		}
		losers = next
		if len(losers) > 1 {
			lr++
			next = nil
			for i := 0; i < len(losers); i += 2 {
				next = append(next, newSet(g, -lr, -lr, i/2, losersText(lr, lastLosers), from(losers[i]), from(losers[i+1])))
			}
			losers = next
		}
	}
	final := winners[k-1][0]
	if len(losers) == 0 {
		return
	}
	gf := newSet(g, k+1, k+1, 0, "Grand Final", from(final), from(losers[0]))
	newSet(g, k+1, k+1, 1, "Grand Final Reset", from(gf), loserOf(gf)).reset = true
}

// pool is one of #200's pools: a bracket of 16 played until four are left on each side.
// It returns the last winners sets, whose winners go on, and the last losers sets.
func pool(g *group, seeds []*seed) (winners, losers []*set) {
	const k = 4
	first := firstRound(g, seeds, 1<<k, k)
	for i := 0; i < len(first); i += 2 {
		winners = append(winners, newSet(g, 2, 2, i/2, winnersText(2, k), from(first[i]), from(first[i+1])))
	}
	var lr1 []*set
	for i := 0; i < len(first); i += 2 {
		lr1 = append(lr1, newSet(g, -3, -3, i/2, "Losers Round 0", loserOf(first[i]), loserOf(first[i+1])))
	}
	for i, s := range lr1 {
		losers = append(losers, newSet(g, -4, -4, i, "Losers Round 1", loserOf(winners[len(winners)-1-i]), from(s)))
	}
	return winners, losers
}

// topBracket is #200's Top 16: seeds 1 to 8 start in winners, 9 to 16 in losers, each in a set with a bye.
func topBracket(g *group, seeds []*seed) {
	const k = 3
	text := func(r int) string { return winnersText(r, k) }
	var wqf []*set
	order := brackets.CreateRound(8, 0)
	for i := 0; i < 8; i += 2 {
		wqf = append(wqf, newSet(g, 1, 2, i/2, text(1), seedSlot(seeds, order[i]), seedSlot(seeds, order[i+1])))
	}
	wsf := []*set{
		newSet(g, 2, 3, 0, text(2), from(wqf[0]), from(wqf[1])),
		newSet(g, 2, 3, 1, text(2), from(wqf[2]), from(wqf[3])),
	}
	wf := newSet(g, 3, 4, 0, text(3), from(wsf[0]), from(wsf[1]))
	var byes []*set
	for i, n := range []int{16, 9, 13, 12, 15, 10, 14, 11} {
		byes = append(byes, newSet(g, -2, -2, i, "Losers Round 0", seedSlot(seeds, n),
			slot{kind: "bye", key: fmt.Sprintf("preview_%d_-1_%d", g.id, i)}))
	}
	const last = 6
	var lr1, lr2, lr3, lqf []*set
	for i := 0; i < 8; i += 2 {
		lr1 = append(lr1, newSet(g, -3, -3, i/2, losersText(1, last), from(byes[i]), from(byes[i+1])))
	}
	for i, s := range lr1 {
		lr2 = append(lr2, newSet(g, -4, -4, i, losersText(2, last), loserOf(wqf[3-i]), from(s)))
	}
	for i := 0; i < 4; i += 2 {
		lr3 = append(lr3, newSet(g, -5, -5, i/2, losersText(3, last), from(lr2[i]), from(lr2[i+1])))
	}
	for i, s := range lr3 {
		lqf = append(lqf, newSet(g, -6, -6, i, losersText(4, last), loserOf(wsf[i]), from(s)))
	}
	lsf := newSet(g, -7, -7, 0, losersText(5, last), from(lqf[0]), from(lqf[1]))
	lf := newSet(g, -8, -8, 0, losersText(6, last), loserOf(wf), from(lsf))
	gf := newSet(g, 4, 5, 0, "Grand Final", from(wf), from(lf))
	newSet(g, 4, 5, 1, "Grand Final Reset", from(gf), loserOf(gf)).reset = true
}
