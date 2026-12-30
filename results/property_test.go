package results

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/AaronLieb/octagon/brackets"
)

// simSet is a set of a simulated double-elimination bracket.
type simSet struct {
	id     string
	round  int
	from   [2]simFrom // where each slot's player comes from
	winner int        // 0 until played, then the winning slot + 1
	gf     bool       // grand finals, whose reset is only played if its loser came from winners
	reset  bool
}

// simFrom is a seed, or a set's winner or loser.
type simFrom struct {
	seed  int
	set   *simSet
	loser bool
}

// simBracket is a full double-elimination bracket of n players (a power of
// two), laid out as start.gg does: winners rounds 1 to k, losers rounds -1 to
// -(2k-2), then grand finals and its reset.
type simBracket struct {
	n    int
	sets []*simSet // in an order they can be played in
}

func newSimBracket(n int) *simBracket {
	b := &simBracket{n: n}
	k := bits.Len(uint(n)) - 1
	add := func(id string, round int, a, c simFrom) *simSet {
		s := &simSet{id: id, round: round, from: [2]simFrom{a, c}}
		b.sets = append(b.sets, s)
		return s
	}
	order := brackets.CreateRound(n, 0)
	var winners [][]*simSet
	var round []*simSet
	for i := 0; i < n; i += 2 {
		round = append(round, add(fmt.Sprintf("w1-%d", i/2), 1, simFrom{seed: order[i]}, simFrom{seed: order[i+1]}))
	}
	winners = append(winners, round)
	for r := 2; r <= k; r++ {
		var next []*simSet
		last := winners[len(winners)-1]
		for i := 0; i < len(last); i += 2 {
			next = append(next, add(fmt.Sprintf("w%d-%d", r, i/2), r, simFrom{set: last[i]}, simFrom{set: last[i+1]}))
		}
		winners = append(winners, next)
	}
	// Losers round 1 takes the first round's losers in pairs.
	var losers []*simSet
	for i := 0; i < len(winners[0]); i += 2 {
		losers = append(losers, add(fmt.Sprintf("l1-%d", i/2), -1, simFrom{set: winners[0][i], loser: true}, simFrom{set: winners[0][i+1], loser: true}))
	}
	lr := 1
	for m := 1; m < k; m++ {
		// The next winners round's losers drop in, in reverse.
		drop := winners[m]
		var next []*simSet
		lr++
		for i, s := range losers {
			next = append(next, add(fmt.Sprintf("l%d-%d", lr, i), -lr, simFrom{set: s}, simFrom{set: drop[len(drop)-1-i], loser: true}))
		}
		losers = next
		if len(losers) > 1 {
			lr++
			next = nil
			for i := 0; i < len(losers); i += 2 {
				next = append(next, add(fmt.Sprintf("l%d-%d", lr, i/2), -lr, simFrom{set: losers[i]}, simFrom{set: losers[i+1]}))
			}
			losers = next
		}
	}
	gf := add("gf", k+1, simFrom{set: winners[k-1][0]}, simFrom{set: losers[0]})
	gf.gf = true
	add("gfr", k+1, simFrom{set: gf}, simFrom{set: gf, loser: true}).reset = true
	return b
}

// seedOf is the seed in a slot, or 0 if its player isn't known yet.
func (f simFrom) seedOf() int {
	if f.set == nil {
		return f.seed
	}
	s := f.set
	if s.winner == 0 {
		return 0
	}
	side := s.winner - 1
	if f.loser {
		side = 1 - side
	}
	return s.from[side].seedOf()
}

// playable is whether a set's players are known and it is unplayed. The
// reset is only played if grand finals' winner came from losers.
func (s *simSet) playable() bool {
	if s.winner != 0 || s.from[0].seedOf() == 0 || s.from[1].seedOf() == 0 {
		return false
	}
	return !s.reset || s.from[0].set.winner == 2
}

func simEntrant(seed int) *Entrant {
	return &Entrant{ID: fmt.Sprint("e", seed), Name: fmt.Sprint("T", seed), PlayerID: fmt.Sprint("p", seed), Tag: fmt.Sprint("T", seed)}
}

// listed is the bracket as start.gg lists it now.
func (b *simBracket) listed() []Set {
	var out []Set
	for _, s := range b.sets {
		set := Set{ID: s.id, Round: s.round, RoundText: s.id, State: 1}
		for i, f := range s.from {
			slot := Slot{PrereqType: "seed", PrereqID: fmt.Sprint("seed", f.seed)}
			if f.set != nil {
				slot = Slot{PrereqType: "set", PrereqID: f.set.id}
			}
			// A reset that isn't needed has no players.
			if seed := f.seedOf(); seed != 0 && (!s.reset || s.from[0].set.winner == 2) {
				slot.Entrant = simEntrant(seed)
			}
			set.Slots[i] = slot
		}
		if s.winner != 0 {
			// start.gg's score names the players in slot order.
			a, c := set.Slots[0].Entrant, set.Slots[1].Entrant
			set.State, set.Winner = stateCompleted, set.Slots[s.winner-1].Entrant.ID
			set.Score = fmt.Sprintf("%s %d - %s %d", a.Name, 3-s.winner, c.Name, s.winner)
		}
		out = append(out, set)
	}
	return out
}

func (b *simBracket) seeds() []Seed {
	var out []Seed
	for seed := 1; seed <= b.n; seed++ {
		out = append(out, Seed{PlayerID: fmt.Sprint("p", seed), Tag: fmt.Sprint("T", seed), Seed: seed})
	}
	return out
}

// play plays a random playable set, if there is one, and returns it.
func (b *simBracket) play(r *rand.Rand) *simSet {
	var ready []*simSet
	for _, s := range b.sets {
		if s.playable() {
			ready = append(ready, s)
		}
	}
	if len(ready) == 0 {
		return nil
	}
	s := ready[r.IntN(len(ready))]
	s.winner = 1 + r.IntN(2)
	return s
}

// Over random runs of whole brackets, standings stay consistent at every
// step: each player is placed once, the worst they can finish only gets
// better, a placement is final once out, players knocked out later place
// ahead, the set records add up, SPR is counted in placement groups, and
// start.gg's order of sets changes nothing. Once grand finals are done, the
// placements are a double-elimination bracket's: one 1st, one 2nd, and ties
// as wide as their groups.
func TestComputeIsConsistentOverRandomBrackets(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 16))
	for run := range 60 {
		n := []int{4, 8, 16, 32}[run%4]
		b := newSimBracket(n)
		t.Run(fmt.Sprintf("%d/%d players", run, n), func(t *testing.T) {
			for _, s := range Compute(b.listed(), b.seeds(), false) {
				if s.Status != Waiting || s.Placement != 0 {
					t.Fatalf("before it starts: %s", summary(s))
				}
			}
			last := map[string]Standing{}
			outIn := map[string]int{} // player → the losers round they went out in
			completed := 0
			for step := 0; ; step++ {
				sets := b.listed()
				got := Compute(sets, b.seeds(), true)
				shuffled := slices.Clone(sets)
				r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
				if again := Compute(shuffled, b.seeds(), true); !reflect.DeepEqual(again, got) {
					for i := range got {
						if !reflect.DeepEqual(again[i], got[i]) {
							t.Errorf("%s / %s", summary(got[i]), summary(again[i]))
						}
					}
					t.Fatalf("step %d: the order of sets changed the standings", step)
				}
				checkStandings(t, step, n, got, last, outIn, completed)
				for _, s := range got {
					last[s.PlayerID] = s
				}
				played := b.play(r)
				if played == nil {
					checkFinal(t, n, got)
					return
				}
				completed++
				if played.round < 0 {
					outIn[fmt.Sprint("p", played.from[2-played.winner].seedOf())] = -played.round
				}
			}
		})
	}
}

func checkStandings(t *testing.T, step, n int, got []Standing, last map[string]Standing, outIn map[string]int, completed int) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("step %d: %d standings for %d players", step, len(got), n)
	}
	seen := map[string]bool{}
	wins, losses := 0, 0
	for _, s := range got {
		if seen[s.PlayerID] {
			t.Fatalf("step %d: %s placed twice", step, s.Tag)
		}
		seen[s.PlayerID] = true
		wins, losses = wins+s.Wins, losses+s.Losses
		if s.Placement < 1 || s.Placement > n {
			t.Fatalf("step %d: %s", step, summary(s))
		}
		if start, _ := brackets.PlacementGroup(tier(s.Placement)); start != s.Placement {
			t.Errorf("step %d: %s is placed %d, inside a group of ties", step, s.Tag, s.Placement)
		}
		if s.SPR != tier(s.Seed)-tier(s.Placement) || s.SPRFinal != (s.Status == Out || s.Status == Champion) {
			t.Errorf("step %d: %s's SPR", step, summary(s))
		}
		if s.Losses > 2 || s.Status == Winners && s.Losses != 0 || s.Status == Losers && s.Losses != 1 {
			t.Errorf("step %d: %s", step, summary(s))
		}
		if before, ok := last[s.PlayerID]; ok {
			if s.Placement > before.Placement {
				t.Errorf("step %d: %s could finish %d, now %d: the worst they can do got worse", step, s.Tag, before.Placement, s.Placement)
			}
			if before.Status == Out && (s.Status != Out || s.Placement != before.Placement) {
				t.Errorf("step %d: %s was out at %d, now %s", step, s.Tag, before.Placement, summary(s))
			}
		}
		if _, out := outIn[s.PlayerID]; out && s.Status != Out {
			t.Errorf("step %d: %s lost in losers, but is %s", step, s.Tag, s.Status)
		}
	}
	if wins != completed || losses != completed {
		t.Errorf("step %d: %d wins and %d losses in %d sets", step, wins, losses, completed)
	}
	for _, a := range got {
		for _, c := range got {
			ra, aOut := outIn[a.PlayerID]
			rc, cOut := outIn[c.PlayerID]
			if aOut && cOut && ra > rc && a.Placement >= c.Placement {
				t.Errorf("step %d: %s, out in LR%d, placed %d; %s, out in LR%d, placed %d", step, a.Tag, ra, a.Placement, c.Tag, rc, c.Placement)
			}
			if aOut && cOut && ra == rc && a.Placement != c.Placement {
				t.Errorf("step %d: %s and %s went out in LR%d but don't tie", step, a.Tag, c.Tag, ra)
			}
		}
	}
}

func checkFinal(t *testing.T, n int, got []Standing) {
	t.Helper()
	count := map[int]int{}
	for _, s := range got {
		count[s.Placement]++
		if s.Status != Out && s.Status != Champion {
			t.Errorf("the bracket is over, but %s", summary(s))
		}
	}
	if got[0].Status != Champion || got[0].Placement != 1 {
		t.Errorf("no champion first: %s", summary(got[0]))
	}
	placed := 0
	for g := 0; placed < n; g++ {
		start, width := brackets.PlacementGroup(g)
		if count[start] != width {
			t.Errorf("%d placed %d, want %d", count[start], start, width)
		}
		placed += width
	}
}
