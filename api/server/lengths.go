package server

import (
	"fmt"
	"maps"
	"strconv"
	"sync"

	"github.com/AaronLieb/octagon/config"
)

const (
	// defaultBestOf is how many games a set is the best of unless a TO says
	// otherwise: The Octagon plays best of 5 almost always. start.gg's own
	// bestOf isn't set by the TOs, so it isn't used.
	defaultBestOf = 5
	// lengthsFile keeps the sets TOs have made best of 3, in the config
	// directory. Set IDs are unique across tournaments.
	lengthsFile = "set-lengths.json"
)

// setLengths are how many games each set is the best of.
type setLengths struct {
	mu sync.Mutex
}

// all returns the sets that aren't best of defaultBestOf, by ID.
func (l *setLengths) all() (map[int]int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.read()
}

func (l *setLengths) read() (map[int]int, error) {
	stored := map[string]int{}
	if err := config.ReadJSON(lengthsFile, &stored); err != nil {
		return nil, fmt.Errorf("read the sets' lengths: %w", err)
	}
	out := make(map[int]int, len(stored))
	for k, v := range stored {
		if id, err := strconv.Atoi(k); err == nil {
			out[id] = v
		}
	}
	return out, nil
}

// get returns how many games a set is the best of.
func (l *setLengths) get(setID int) (int, error) {
	all, err := l.all()
	if err != nil {
		return 0, err
	}
	return lengthOf(all, setID), nil
}

// lengthOf is how many games a set is the best of, given all().
func lengthOf(all map[int]int, setID int) int {
	if n, ok := all[setID]; ok {
		return n
	}
	return defaultBestOf
}

// set says how many games a set is the best of: 3 or 5.
func (l *setLengths) set(setID, bestOf int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	all, err := l.read()
	if err != nil {
		return err
	}
	all = maps.Clone(all)
	if bestOf == defaultBestOf {
		delete(all, setID)
	} else {
		all[setID] = bestOf
	}
	stored := make(map[string]int, len(all))
	for id, n := range all {
		stored[strconv.Itoa(id)] = n
	}
	if err := config.WriteJSON(lengthsFile, stored); err != nil {
		return fmt.Errorf("save the set's length: %w", err)
	}
	return nil
}
