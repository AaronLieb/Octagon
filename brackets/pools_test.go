package brackets

import (
	"fmt"
	"testing"
)

// How start.gg split Octagon #100's 74 players into two pools.
func TestPoolOf(t *testing.T) {
	for _, tt := range []struct{ seed, pool, poolSeed int }{
		{1, 0, 1}, {2, 1, 1}, {3, 1, 2}, {4, 0, 2}, {5, 0, 3}, {6, 1, 3}, {7, 1, 4}, {8, 0, 4}, {19, 1, 10}, {20, 0, 10},
	} {
		if p, s := PoolOf(tt.seed, 2); p != tt.pool || s != tt.poolSeed {
			t.Errorf("PoolOf(%d, 2) = %d, %d; want %d, %d", tt.seed, p, s, tt.pool, tt.poolSeed)
		}
	}
}

func TestCreatePools(t *testing.T) {
	sets := func(b *Bracket) map[string]bool {
		out := map[string]bool{}
		for _, s := range b.Sets {
			out[fmt.Sprintf("%d-%d", s.Player1, s.Player2)] = true
		}
		return out
	}
	pools := CreatePools(8, 2)
	// Pool 1 is 1, 4, 5, 8 and pool 2 is 2, 3, 6, 7: each a bracket of four.
	for _, want := range []string{"1-8", "4-5", "1-4", "2-7", "3-6", "2-3"} {
		if !sets(pools)[want] {
			t.Errorf("no set %s in %v", want, sets(pools))
		}
	}
	pool := map[int]int{}
	for s := 1; s <= 8; s++ {
		pool[s], _ = PoolOf(s, 2)
	}
	for _, s := range pools.Sets {
		if pool[s.Player1] != pool[s.Player2] {
			t.Errorf("%d and %d are in different pools, but meet", s.Player1, s.Player2)
		}
	}
	if got, want := len(pools.Sets), 2*len(CreateBracket(4).Sets); got != want {
		t.Errorf("%d sets, want %d", got, want)
	}
	if len(pools.WinnersRounds[0]) != 4 {
		t.Errorf("first winners round has %d sets, want both pools' 4", len(pools.WinnersRounds[0]))
	}

	// One pool is one bracket; an odd player out gets byes, never a set with a
	// player who isn't there.
	if fmt.Sprint(sets(CreatePools(8, 1))) != fmt.Sprint(sets(CreateBracket(8))) {
		t.Error("one pool isn't one bracket")
	}
	for _, s := range CreatePools(7, 2).Sets {
		if s.Player1 > 7 || s.Player2 > 7 {
			t.Errorf("set with a missing player: %d-%d", s.Player1, s.Player2)
		}
	}
}
