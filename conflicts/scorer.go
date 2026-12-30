package conflicts

import (
	"math"

	"github.com/AaronLieb/octagon/brackets"
)

const (
	// pruningThreshold skips seedDiff for candidates already far worse than the best:
	// high enough that a few unfulfilled priority-3 requests don't trip it.
	pruningThreshold = 500.0
	pruningPenalty   = 10000.0

	// mcRequestWeight makes set requests outweigh seedDiff: a TO's "must play" is
	// worth moving seeds a lot, unlike "keep apart", which is "if possible".
	mcRequestWeight = 20.0
)

// calculateConflictScoreCached is the Monte Carlo objective, lower is better. It
// amplifies set requests, so report scores with checkConflict instead.
func calculateConflictScoreCached(cache *conflictCache, conflicts []Conflict, newPlayers []brackets.Player) float64 {
	cost := 0.0
	for i := range conflicts {
		con := &conflicts[i]
		penalty := float64(cache.violations(con, newPlayers)) * con.penalty()
		if con.isRequest() {
			penalty *= mcRequestWeight
		}
		cost += penalty
	}

	if cost > pruningThreshold {
		return cost + pruningPenalty
	}

	return cost + calculateSeedDiffScoreCached(cache, newPlayers)
}

// calculateSeedDiffScoreCached is the penalty for moving players from the seeds they had when the cache was built.
func calculateSeedDiffScoreCached(cache *conflictCache, newPlayers []brackets.Player) float64 {
	seedDiffScore := 0.0
	for i, p := range newPlayers {
		if originalIndex, exists := cache.playerIndexMap[p.ID]; exists {
			importance := calculateImportance(originalIndex)
			seedDiff := math.Abs(float64(i-originalIndex)) * importance
			seedDiffScore += math.Pow(seedDiff, 1.5)
		}
	}
	return seedDiffScore / 2
}

func calculateImportance(seedIndex int) float64 {
	importance := 32.0 / math.Pow(math.Log2(float64(seedIndex+1)), 3)
	return math.Min(1, math.Max(0.25, importance))
}
