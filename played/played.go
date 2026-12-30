// Package played keeps which characters each player has played, weighted
// towards recent games, so the stream watcher can tell who is on which side.
// It is saved in played.json in the config directory.
package played

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/config"
)

const fileName = "played.json"

// halfLife is how long it takes a game to count half as much.
const halfLife = 180 * 24 * time.Hour

// epoch is when weights are measured from: a weight is stored as
// 2^(age since epoch / halfLife), so games add up in any order.
var epoch = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// History is what everyone has played.
type History struct {
	// Players maps a start.gg player ID to weights by start.gg character ID.
	Players map[int]map[int]float64 `json:"players"`
	// Sets are the start.gg IDs of the sets counted, so none counts twice.
	Sets map[int]bool `json:"sets"`
}

var (
	mu     sync.Mutex
	loaded *History
	from   string
	now    = time.Now
)

func weight(at time.Time) float64 {
	return math.Exp2(float64(at.Sub(epoch)) / float64(halfLife))
}

// load reads the history once, again if the config directory changes (tests).
func load() (*History, error) {
	if loaded != nil && from == config.GetConfigPath() {
		return loaded, nil
	}
	h := &History{}
	if err := config.ReadJSON(fileName, h); err != nil {
		return nil, err
	}
	if h.Players == nil {
		h.Players = map[int]map[int]float64{}
	}
	if h.Sets == nil {
		h.Sets = map[int]bool{}
	}
	loaded, from = h, config.GetConfigPath()
	return h, nil
}

type Game struct {
	// Characters are start.gg character IDs, 0 if unknown.
	Players    [2]int
	Characters [2]int
}

func (h *History) add(setID int, at time.Time, games []Game) bool {
	if setID == 0 || h.Sets[setID] || len(games) == 0 {
		return false
	}
	w := weight(at)
	counted := false
	for _, g := range games {
		for i, player := range g.Players {
			if player == 0 || g.Characters[i] == 0 {
				continue
			}
			if h.Players[player] == nil {
				h.Players[player] = map[int]float64{}
			}
			h.Players[player][g.Characters[i]] += w
			counted = true
		}
	}
	if counted {
		h.Sets[setID] = true
	}
	return counted
}

// Record counts a reported set's games and saves the history; a set counts once.
func Record(setID int, at time.Time, games []Game) error {
	mu.Lock()
	defer mu.Unlock()
	h, err := load()
	if err != nil {
		return err
	}
	if !h.add(setID, at, games) {
		return nil
	}
	if err := config.WriteJSON(fileName, h); err != nil {
		return fmt.Errorf("save the characters played: %w", err)
	}
	return nil
}

// Odds is a player's chance of playing each character. Characters they've never
// played share a little, so a surprise pick doesn't rule them out.
type Odds struct {
	weights map[int]float64
	total   float64
}

// unseen is the weight, in games played tonight, spread over the characters a
// player hasn't played.
const (
	unseen     = 0.5
	characters = 90
)

func Of(playerID int) (Odds, error) {
	mu.Lock()
	defer mu.Unlock()
	h, err := load()
	if err != nil {
		return Odds{}, err
	}
	decay := weight(now())
	o := Odds{weights: map[int]float64{}}
	for c, w := range h.Players[playerID] {
		o.weights[c] = w / decay
		o.total += w / decay
	}
	return o, nil
}

func (o Odds) Chance(character int) float64 {
	return (o.weights[character] + unseen/characters) / (o.total + unseen)
}

// Known reports whether the player has played anything at all.
func (o Odds) Known() bool { return o.total > 0 }
