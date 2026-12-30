// Package played keeps which characters each player has played, weighted
// towards what they played recently, so that the stream watcher can tell who
// is playing which character. It lasts in played.json in the config
// directory, seeded from the downloaded Octagons (awards/) and added to by
// every set reported.
package played

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/config"
)

const fileName = "played.json"

// halfLife is how long it takes a game to count half as much: a player's main
// from a year ago counts a quarter of one played tonight.
const halfLife = 180 * 24 * time.Hour

// epoch is when weights are measured from. A game's weight is stored as
// 2^(age since epoch / halfLife), so adding games in any order gives the same
// weights, and decaying them all is one division.
var epoch = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// History is what everyone has played.
type History struct {
	// Players maps a start.gg player ID to the weights of the characters
	// they've played, by start.gg character ID.
	Players map[int]map[int]float64 `json:"players"`
	// Sets are the sets counted, by start.gg ID, so none counts twice.
	Sets map[int]bool `json:"sets"`
}

var (
	mu     sync.Mutex
	loaded *History
	from   string // the config directory loaded was read from
	now    = time.Now
)

func weight(at time.Time) float64 {
	return math.Exp2(float64(at.Sub(epoch)) / float64(halfLife))
}

// load reads the history once (again if the config directory changes, as in
// tests). A file that can't be read is an error, never treated as empty, so it
// isn't saved over.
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

// Game is one game of a set: who played which character.
type Game struct {
	// Players are the start.gg player IDs, and Characters the start.gg
	// character each played, 0 if unknown.
	Players    [2]int
	Characters [2]int
}

// add counts a set's games, unless the set was counted already.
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

// Record counts a reported set's games, played at at, and saves the history.
// A set counts once: reporting it again changes nothing.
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

// Odds is a player's chance of playing each character, from what they've
// played: those they've never played share a little, so a pick nobody saw
// coming doesn't rule them out.
type Odds struct {
	weights map[int]float64
	total   float64
}

// unseen is how much weight, in games played tonight, is spread over the
// characters a player hasn't played, and characters how many there are to
// spread it over.
const (
	unseen     = 0.5
	characters = 90
)

// Of returns a player's odds, as of now.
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

// Chance returns how likely the player is to play a character.
func (o Odds) Chance(character int) float64 {
	return (o.weights[character] + unseen/characters) / (o.total + unseen)
}

// Known reports whether the player has played anything at all.
func (o Odds) Known() bool { return o.total > 0 }
