package brackets

// PoolOf is which pool (from 0) a seed goes to when a phase has pools, and its
// seed in that pool. start.gg snakes seeds through the pools: with two, seeds 1,
// 4, 5 and 8 go to the first and 2, 3, 6 and 7 to the second.
func PoolOf(seed, pools int) (pool, poolSeed int) {
	row, pos := (seed-1)/pools, (seed-1)%pools
	if row%2 == 1 {
		pos = pools - 1 - pos
	}
	return pos, row + 1
}

// CreatePools is CreateBracket for a phase split into pools: a bracket for
// each pool, with players numbered by their seed in the whole phase. Players in
// different pools never meet. With one pool it is CreateBracket.
func CreatePools(numPlayers, pools int) *Bracket {
	if pools <= 1 {
		return CreateBracket(numPlayers)
	}
	seeds := make([][]int, pools) // each pool's players, by their seed in it
	for s := 1; s <= numPlayers; s++ {
		p, _ := PoolOf(s, pools)
		seeds[p] = append(seeds[p], s)
	}
	out := &Bracket{}
	for _, inPool := range seeds {
		if len(inPool) < 2 {
			continue
		}
		b := CreateBracket(len(inPool))
		// The rounds hold every set, byes included; Sets only the real ones.
		phase := func(poolSeed int) int {
			if poolSeed > len(inPool) {
				return numPlayers + 1 // a bye
			}
			return inPool[poolSeed-1]
		}
		for _, round := range append(b.WinnersRounds, b.LosersRounds...) {
			for _, s := range round {
				s.Player1, s.Player2 = phase(s.Player1), phase(s.Player2)
			}
		}
		out.Sets = append(out.Sets, b.Sets...)
		out.WinnersRounds = mergeRounds(out.WinnersRounds, b.WinnersRounds)
		out.LosersRounds = mergeRounds(out.LosersRounds, b.LosersRounds)
	}
	return out
}

// mergeRounds adds a pool's rounds to the same rounds of the others.
func mergeRounds(all, pool [][]*Set) [][]*Set {
	for i, round := range pool {
		if i == len(all) {
			all = append(all, nil)
		}
		all[i] = append(all[i], round...)
	}
	return all
}
