// Package players remembers everyone who has entered an Octagon: their current
// tag, the tags they entered under before (aliases), and which Octagons they
// came to. It is saved in the config directory, so it lasts, unlike the cache.
package players

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/AaronLieb/octagon/config"
	"github.com/agnivade/levenshtein"
)

// File is where players are saved, in the config directory.
const File = "players.json"

// Player is someone who has entered an Octagon.
type Player struct {
	ID  string `json:"id"`  // start.gg player ID
	Tag string `json:"tag"` // the tag they last entered under
	// Aliases are the other tags they have entered under, oldest first.
	Aliases []string `json:"aliases,omitempty"`
	// Octagons are the numbers of the Octagons they entered, in order.
	Octagons []int `json:"octagons"`
}

// Names are their tag and aliases.
func (p Player) Names() []string {
	return append([]string{p.Tag}, p.Aliases...)
}

// Entry is a player seen entering an Octagon.
type Entry struct {
	ID string
	// Tag is the one they entered under, which start.gg keeps as it was.
	Tag string
	// Current is their tag on start.gg now, if known.
	Current string
}

var mu sync.Mutex

func read() (map[string]*Player, error) {
	players := map[string]*Player{}
	err := config.ReadJSON(File, &players)
	return players, err
}

// Record notes who entered Octagon number n. A player's tag becomes their
// current one, and every other tag they have had becomes an alias. It saves only
// if something changed.
func Record(n int, entries []Entry) error {
	mu.Lock()
	defer mu.Unlock()
	players, err := read()
	if err != nil {
		return err
	}
	changed := false
	for _, e := range entries {
		if e.ID == "" || e.Tag == "" {
			continue
		}
		before, err := json.Marshal(players[e.ID])
		if err != nil {
			return err
		}
		record(players, n, e)
		after, err := json.Marshal(players[e.ID])
		if err != nil {
			return err
		}
		changed = changed || !bytes.Equal(before, after)
	}
	if !changed {
		return nil
	}
	return config.WriteJSON(File, players)
}

func record(players map[string]*Player, n int, e Entry) {
	p, ok := players[e.ID]
	if !ok {
		p = &Player{ID: e.ID, Tag: cmp.Or(e.Current, e.Tag)}
		players[e.ID] = p
	}
	latest := len(p.Octagons) == 0 || n >= p.Octagons[len(p.Octagons)-1]
	if i, found := slices.BinarySearch(p.Octagons, n); !found {
		p.Octagons = slices.Insert(p.Octagons, i, n)
	}
	tag := e.Current
	if tag == "" && latest {
		tag = e.Tag
	}
	if tag != "" && tag != p.Tag {
		p.Aliases = addAlias(p.Aliases, p.Tag)
		p.Tag = tag
	}
	p.Aliases = addAlias(p.Aliases, e.Tag)
	p.Aliases = slices.DeleteFunc(p.Aliases, func(a string) bool { return a == p.Tag })
	if len(p.Aliases) == 0 {
		p.Aliases = nil
	}
}

func addAlias(aliases []string, tag string) []string {
	if slices.Contains(aliases, tag) {
		return aliases
	}
	return append(aliases, tag)
}

// All returns every player, the most Octagons first.
func All() ([]Player, error) {
	mu.Lock()
	players, err := read()
	mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := make([]Player, 0, len(players))
	for _, p := range players {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Player) int {
		return cmp.Or(cmp.Compare(len(b.Octagons), len(a.Octagons)), strings.Compare(strings.ToLower(a.Tag), strings.ToLower(b.Tag)))
	})
	return out, nil
}

// Search returns the players whose tag or an alias contains text, ignoring
// case: those whose tag starts with it first, then the most Octagons.
func Search(text string) ([]Player, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	all, err := All()
	if err != nil || text == "" {
		return nil, err
	}
	var out []Player
	for _, p := range all {
		if slices.ContainsFunc(p.Names(), func(n string) bool { return strings.Contains(strings.ToLower(n), text) }) {
			out = append(out, p)
		}
	}
	rank := func(p Player) int {
		switch {
		case slices.ContainsFunc(p.Names(), func(n string) bool { return strings.ToLower(n) == text }):
			return 0 // "1" finds the player called 1 first, out of everyone with a 1 in their tag
		case strings.HasPrefix(strings.ToLower(p.Tag), text):
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b Player) int { return cmp.Compare(rank(a), rank(b)) })
	return out, nil
}

// ErrEmpty means no players have been recorded yet.
var ErrEmpty = errors.New("no players saved yet: run 'octagon cache populate' first")

// Find returns the player with a tag or alias, ignoring case, or else the one
// closest to it within a reasonable number of typos.
func Find(name string) (Player, error) {
	all, err := All()
	if err != nil {
		return Player{}, err
	}
	if len(all) == 0 {
		return Player{}, ErrEmpty
	}
	search := strings.ToLower(name)
	bestDistance := max(utf8.RuneCountInString(name)/2, 2) + 1
	var best *Player
	for i, p := range all {
		for _, n := range p.Names() {
			d := levenshtein.ComputeDistance(search, strings.ToLower(n))
			if d == 0 {
				return p, nil
			}
			if d < bestDistance {
				best, bestDistance = &all[i], d
			}
		}
	}
	if best == nil {
		return Player{}, errors.New("no player found named '" + name + "'")
	}
	return *best, nil
}
