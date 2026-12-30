package played

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/AaronLieb/octagon/awards"
	"github.com/AaronLieb/octagon/config"
)

var savedOctagon = regexp.MustCompile(`^octagon-(\d+)\.json$`)

// Import counts the games of every downloaded Octagon (octagon awards
// download) not counted yet, and saves the history if any were. It returns
// how many sets it counted.
func Import() (int, error) {
	entries, err := os.ReadDir(filepath.Join(config.GetConfigPath(), awards.Dir))
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	mu.Lock()
	defer mu.Unlock()
	h, err := load()
	if err != nil {
		return 0, err
	}
	counted := 0
	for _, e := range entries {
		m := savedOctagon.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		t, ok, err := awards.Load(n)
		if err != nil {
			return counted, fmt.Errorf("read Octagon #%d: %w", n, err)
		}
		if !ok {
			continue
		}
		for _, event := range t.Events {
			for _, set := range event.Sets {
				if h.add(atoi(set.ID), playedAt(t, set), gamesOf(set)) {
					counted++
				}
			}
		}
	}
	if counted == 0 {
		return 0, nil
	}
	if err := config.WriteJSON(fileName, h); err != nil {
		return 0, fmt.Errorf("save the characters played: %w", err)
	}
	return counted, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func playedAt(t awards.Tournament, set awards.Set) time.Time {
	switch {
	case !set.CompletedAt.IsZero():
		return set.CompletedAt
	case !set.StartedAt.IsZero():
		return set.StartedAt
	}
	return t.StartAt
}

func gamesOf(set awards.Set) []Game {
	if len(set.Entrants) != 2 {
		return nil
	}
	var games []Game
	for _, g := range set.Games {
		var game Game
		for i, e := range set.Entrants {
			game.Players[i] = atoi(e.PlayerID)
			game.Characters[i] = g.Characters[e.ID]
		}
		games = append(games, game)
	}
	return games
}
