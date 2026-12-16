package conflicts

import (
	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

// conflictCache holds pre-computed data for faster conflict resolution
type conflictCache struct {
	playerIndexMap map[startgg.ID]int
	conflictSets   []*brackets.Set
	stringCache    map[startgg.ID]string
	setRoundMap    map[*brackets.Set]brackets.Round
}

func newConflictCache(players []brackets.Player, bracket *brackets.Bracket) *conflictCache {
	cache := &conflictCache{
		playerIndexMap: make(map[startgg.ID]int, len(players)),
		stringCache:    make(map[startgg.ID]string, len(players)),
		setRoundMap:    buildRoundMap(bracket),
	}

	// Pre-compute player index lookups
	for i, player := range players {
		cache.playerIndexMap[player.ID] = i
		cache.stringCache[player.ID] = startgg.ToString(player.ID)
	}

	// Pre-filter sets that could have conflicts
	for _, set := range bracket.Sets {
		if set != nil {
			cache.conflictSets = append(cache.conflictSets, set)
		}
	}

	return cache
}

// idString formats an ID, reusing the cached string if there is one.
func (c *conflictCache) idString(id any) string {
	if s, ok := c.stringCache[id]; ok {
		return s
	}
	return startgg.ToString(id)
}

// buildRoundMap creates a set-to-round mapping from a bracket.
// Round numbers are 1-indexed to match brackets.ParseRound, Round.String,
// and brackets.RoundFromStartGG — so the first winners round is WR1, not WR0.
func buildRoundMap(bracket *brackets.Bracket) map[*brackets.Set]brackets.Round {
	roundMap := make(map[*brackets.Set]brackets.Round)
	for i, sets := range bracket.WinnersRounds {
		for _, s := range sets {
			roundMap[s] = brackets.Round{Number: i + 1}
		}
	}
	for i, sets := range bracket.LosersRounds {
		for _, s := range sets {
			roundMap[s] = brackets.Round{Losers: true, Number: i + 1}
		}
	}
	return roundMap
}
