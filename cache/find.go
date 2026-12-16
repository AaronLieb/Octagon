package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/agnivade/levenshtein"
)

// FindPlayer looks up a cached player by name, ignoring case. If no name matches
// exactly, it returns the closest one within a reasonable edit distance.
func FindPlayer(name string) (*startgg.CachedPlayer, error) {
	if cached, err := Get(playerKey(name)); err == nil {
		var player startgg.CachedPlayer
		if err := json.Unmarshal(cached, &player); err == nil {
			return &player, nil
		}
	}

	players, err := GetAllCachedPlayers()
	if err != nil {
		return nil, fmt.Errorf("failed to get cached players: %w", err)
	}
	if len(players) == 0 {
		return nil, errors.New("no players in cache - run 'octagon cache populate' first")
	}

	search := strings.ToLower(name)
	bestDistance := max(utf8.RuneCountInString(name)/2, 2) + 1
	var best *startgg.CachedPlayer
	for i := range players {
		distance := levenshtein.ComputeDistance(search, strings.ToLower(players[i].Name))
		if distance < bestDistance {
			best, bestDistance = &players[i], distance
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no matches found for '%s'", name)
	}
	return best, nil
}
