package seeding

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

// randomField is n players with distinct random ratings, strongest first.
func randomField(r *rand.Rand, n int) []brackets.Player {
	ratings := r.Perm(10 * n)[:n]
	slices.SortFunc(ratings, func(a, b int) int { return cmp.Compare(b, a) })
	players := make([]brackets.Player, n)
	for i, rating := range ratings {
		players[i] = brackets.Player{Name: fmt.Sprintf("P%d", i+1), ID: i + 1, Rating: float64(rating)}
	}
	return players
}

func tagsOf(players []brackets.Player) []string {
	out := make([]string, len(players))
	for i, p := range players {
		out[i] = p.Name
	}
	return out
}

// A bias moves one player, to the seed it aims at, up for a positive bias and
// down for a negative one, and leaves everyone else in their order.
func TestApplyBiasMovesOnePlayerToItsTarget(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 1))
	for range 500 {
		n := 2 + r.IntN(70)
		players := randomField(r, n)
		i := r.IntN(n)
		spr := float64(r.IntN(21)-10) / 2 // -5 to 5 in halves
		if r.IntN(4) == 0 {
			spr = r.Float64()*10 - 5
		}
		biased := players[i].ID
		got := applyBiases(players, func(id startgg.ID) (float64, bool) { return spr, id == biased })

		if !slices.Equal(slices.Sorted(slices.Values(tagsOf(got))), slices.Sorted(slices.Values(tagsOf(players)))) {
			t.Fatalf("seeded %v from %v: not the same players", tagsOf(got), tagsOf(players))
		}
		seed := slices.IndexFunc(got, func(p brackets.Player) bool { return p.ID == biased }) + 1
		if spr != 0 {
			if want := targetSeed(i+1, spr, n); seed != want {
				t.Errorf("seed %d of %d with a bias of %.2f: seeded %d, want %d", i+1, n, spr, seed, want)
			}
		}
		if spr > 0 && seed > i+1 || spr < 0 && seed < i+1 || spr == 0 && seed != i+1 {
			t.Errorf("seed %d of %d with a bias of %.2f moved to %d", i+1, n, spr, seed)
		}
		rest := func(ps []brackets.Player) []string {
			return tagsOf(slices.DeleteFunc(slices.Clone(ps), func(p brackets.Player) bool { return p.ID == biased }))
		}
		if !slices.Equal(rest(got), rest(players)) {
			t.Errorf("the others reordered: %v, from %v", rest(got), rest(players))
		}
	}
}

// Whoever has biases, seeding stays a seeding: everyone once, strongest
// first, and the players without a bias in their order.
func TestApplyBiasesKeepsTheUnbiasedInOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 2))
	for range 300 {
		n := 1 + r.IntN(40)
		players := randomField(r, n)
		bias := map[int]float64{}
		for range r.IntN(n + 1) {
			bias[1+r.IntN(n)] = float64(r.IntN(21)-10) / 2
		}
		got := applyBiases(players, func(id startgg.ID) (float64, bool) { s, ok := bias[id.(int)]; return s, ok })
		if !slices.Equal(slices.Sorted(slices.Values(tagsOf(got))), slices.Sorted(slices.Values(tagsOf(players)))) {
			t.Fatalf("seeded %v from %v: not the same players", tagsOf(got), tagsOf(players))
		}
		if !slices.IsSortedFunc(got, func(a, b brackets.Player) int { return cmp.Compare(b.Rating, a.Rating) }) {
			t.Errorf("not strongest first: %v", got)
		}
		unbiased := func(ps []brackets.Player) []string {
			return tagsOf(slices.DeleteFunc(slices.Clone(ps), func(p brackets.Player) bool { return bias[p.ID.(int)] != 0 }))
		}
		if !slices.Equal(unbiased(got), unbiased(players)) {
			t.Errorf("the unbiased reordered: %v, from %v", unbiased(got), unbiased(players))
		}
	}
}

// targetSeed always aims at a seed in the bracket, and further for a bigger
// bias.
func TestTargetSeedIsMonotonic(t *testing.T) {
	for n := 1; n <= 80; n++ {
		for seed := 1; seed <= n; seed++ {
			last := n + 1
			for spr := -5.0; spr <= 5; spr += 0.25 {
				got := targetSeed(seed, spr, n)
				if got < 1 || got > n {
					t.Fatalf("targetSeed(%d, %.2f, %d) = %d, outside the bracket", seed, spr, n, got)
				}
				if got > last {
					t.Fatalf("targetSeed(%d, %.2f, %d) = %d, worse than %d for a smaller bias", seed, spr, n, got, last)
				}
				last = got
			}
			if got := targetSeed(seed, 0, n); got != seed {
				t.Errorf("targetSeed(%d, 0, %d) = %d", seed, n, got)
			}
		}
	}
}
