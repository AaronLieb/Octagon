package brackets

import (
	"reflect"
	"testing"
)

// roundSets is every set in a bracket's rounds, byes included.
func roundSets(b *Bracket) []*Set {
	var out []*Set
	for _, round := range append(append([][]*Set{}, b.WinnersRounds...), b.LosersRounds...) {
		out = append(out, round...)
	}
	return out
}

// A bracket's Sets are exactly its rounds' sets without a bye, and every
// player is in its first round. (Two players have no rounds: grand finals
// aren't laid out, and seeding two players changes nothing.)
func TestCreateBracketSetsAreTheRoundsWithoutByes(t *testing.T) {
	if b := CreateBracket(2); len(b.Sets) != 0 || len(b.WinnersRounds) != 0 {
		t.Errorf("2 players: %d sets", len(b.Sets))
	}
	for n := 3; n <= 70; n++ {
		b := CreateBracket(n)
		want := map[*Set]bool{}
		for _, s := range roundSets(b) {
			if s.Player1 <= n && s.Player2 <= n {
				want[s] = true
			}
		}
		got := map[*Set]bool{}
		for _, s := range b.Sets {
			got[s] = true
		}
		if len(got) != len(b.Sets) || !reflect.DeepEqual(got, want) {
			t.Errorf("%d players: %d sets, want the rounds' %d without byes", n, len(b.Sets), len(want))
		}
		in := map[int]bool{}
		for _, s := range b.WinnersRounds[0] {
			in[s.Player1], in[s.Player2] = true, true
		}
		for p := 1; p <= n; p++ {
			if !in[p] {
				t.Errorf("%d players: %d isn't in the first round", n, p)
			}
		}
	}
}

// PoolOf deals seeds out to the pools in a snake, so each pool gets every
// pools-th seed, in order, and the pools' sizes differ by at most one.
func TestPoolOfSnakesSeedsThroughEveryPoolCount(t *testing.T) {
	for pools := 1; pools <= 5; pools++ {
		next := make([]int, pools) // the next seed each pool expects
		for p := range next {
			next[p] = 1
		}
		for seed := 1; seed <= 80; seed++ {
			pool, poolSeed := PoolOf(seed, pools)
			if pool < 0 || pool >= pools {
				t.Fatalf("PoolOf(%d, %d) = pool %d", seed, pools, pool)
			}
			if poolSeed != next[pool] {
				t.Fatalf("PoolOf(%d, %d) = seed %d of pool %d, want %d", seed, pools, poolSeed, pool, next[pool])
			}
			next[pool]++
			// After each row of pools, every pool has as many.
			row := (seed-1)/pools + 1
			if seed%pools == 0 {
				for p := range next {
					if next[p] != row+1 {
						t.Fatalf("%d pools, after seed %d: pool %d has %d", pools, seed, p, next[p]-1)
					}
				}
			}
			// Snaking: the first and last pools take two seeds in a row at each turn.
			if seed%pools == 1 && seed > 1 && pools > 1 {
				prev, _ := PoolOf(seed-1, pools)
				if prev != pool {
					t.Fatalf("PoolOf(%d, %d) = %d, PoolOf(%d) = %d: not a snake", seed, pools, pool, seed-1, prev)
				}
			}
		}
	}
}

// Each pool is a bracket of its own, of its players by their seed in the
// whole phase: a set's players are both in one pool, a bye is a number past
// every player, and with one pool it is CreateBracket.
func TestCreatePoolsIsABracketPerPool(t *testing.T) {
	for n := 2; n <= 40; n++ {
		if !reflect.DeepEqual(CreatePools(n, 1), CreateBracket(n)) {
			t.Errorf("%d players in one pool isn't CreateBracket", n)
		}
		for pools := 2; pools <= 4; pools++ {
			b := CreatePools(n, pools)
			sizes := make([]int, pools)
			for s := 1; s <= n; s++ {
				p, _ := PoolOf(s, pools)
				sizes[p]++
			}
			want := 0
			for _, size := range sizes {
				if size >= 2 {
					want += len(CreateBracket(size).Sets)
				}
			}
			if len(b.Sets) != want {
				t.Errorf("%d players in %d pools: %d sets, want %d", n, pools, len(b.Sets), want)
			}
			for _, s := range roundSets(b) {
				for _, p := range []int{s.Player1, s.Player2} {
					if p > n && p != n+1 {
						t.Errorf("%d players in %d pools: a bye numbered %d", n, pools, p)
					}
				}
				if s.Player1 <= n && s.Player2 <= n {
					p1, _ := PoolOf(s.Player1, pools)
					p2, _ := PoolOf(s.Player2, pools)
					if p1 != p2 {
						t.Errorf("%d players in %d pools: %d and %d meet from different pools", n, pools, s.Player1, s.Player2)
					}
				}
			}
		}
	}
}
