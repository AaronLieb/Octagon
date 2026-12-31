// Package alts remembers which costume (alt) each player uses for each character, so the
// top 8 graphic draws it every week.
package alts

import (
	"errors"
	"fmt"
	"sync"

	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/config"
)

const file = "alts.json"

// Default is the costume of a character nobody chose one for.
const Default = 1

var (
	// ErrUnknownCharacter is a character ID that isn't in characters.Characters.
	ErrUnknownCharacter = errors.New("unknown character")
	// ErrNoCostume is a costume the character doesn't have.
	ErrNoCostume = errors.New("no such costume")
)

// The Miis' costumes are made by each player, and Random is no one.
var oneCostume = map[int]bool{1311: true, 1414: true, 1415: true, 1746: true}

// Costumes is how many costumes a character has to choose from: 0 for an unknown character.
func Costumes(character int) int {
	if _, ok := characters.Name(character); !ok {
		return 0
	}
	if oneCostume[character] {
		return 1
	}
	return 8
}

// Alts are players' costumes, by start.gg player ID and then character ID.
type Alts map[string]map[int]int

// Of is a player's costume for a character, or Default.
func (a Alts) Of(playerID string, character int) int {
	if costume, ok := a[playerID][character]; ok {
		return costume
	}
	return Default
}

// mu keeps concurrent API requests from overwriting each other's choices.
var mu sync.Mutex

// All reads every saved costume.
func All() (Alts, error) {
	mu.Lock()
	defer mu.Unlock()
	return read()
}

func read() (Alts, error) {
	all := Alts{}
	if err := config.ReadJSON(file, &all); err != nil {
		return nil, fmt.Errorf("reading costumes: %w", err)
	}
	return all, nil
}

// Set saves a player's costume for a character.
func Set(playerID string, character, costume int) error {
	count := Costumes(character)
	if count == 0 {
		return fmt.Errorf("%w %d", ErrUnknownCharacter, character)
	}
	if costume < 1 || costume > count {
		return fmt.Errorf("%w: %d, of %d", ErrNoCostume, costume, count)
	}
	mu.Lock()
	defer mu.Unlock()
	all, err := read()
	if err != nil {
		return err
	}
	if costume == Default {
		delete(all[playerID], character)
		if len(all[playerID]) == 0 {
			delete(all, playerID)
		}
	} else {
		if all[playerID] == nil {
			all[playerID] = map[int]int{}
		}
		all[playerID][character] = costume
	}
	if err := config.WriteJSON(file, all); err != nil {
		return fmt.Errorf("saving costumes: %w", err)
	}
	return nil
}
