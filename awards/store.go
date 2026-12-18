// Package awards downloads Octagon brackets from start.gg and works out the
// statistics for an awards ceremony from them.
package awards

import (
	"fmt"
	"time"

	"github.com/AaronLieb/octagon/config"
)

// Dir is the folder, in the config directory, that downloaded Octagons are saved in.
const Dir = "awards"

// version is the format of the saved files. Octagons saved in an older one are
// downloaded again. 2 added set times.
const version = 2

// Tournament is one Octagon's singles and redemption brackets.
type Tournament struct {
	Version      int       `json:"version"`
	Number       int       `json:"number"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	StartAt      time.Time `json:"startAt"`
	DownloadedAt time.Time `json:"downloadedAt"`
	Events       []Event   `json:"events"`
}

// Event is a bracket of a tournament.
type Event struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	Sets []Set  `json:"sets"`
}

// Kind is what an event is to the awards.
type Kind string

const (
	Singles    Kind = "singles"
	Redemption Kind = "redemption"
)

// Set is a set as start.gg reported it.
type Set struct {
	ID        string `json:"id"`
	Round     int    `json:"round"`
	RoundText string `json:"roundText"`
	State     int    `json:"state"`
	Winner    string `json:"winner"` // the winning entrant's ID
	Score     string `json:"score"`  // like "Alice 3 - Bob 2", or "DQ"
	BestOf    int    `json:"bestOf"` // start.gg's totalGames, which is 5 for every set
	// StartedAt and CompletedAt are when the set was started and reported, if known.
	StartedAt   time.Time `json:"startedAt,omitzero"`
	CompletedAt time.Time `json:"completedAt,omitzero"`
	Entrants    []Entrant `json:"entrants"`
	Games       []Game    `json:"games"`
}

// Entrant is a player in a set.
type Entrant struct {
	ID       string `json:"id"`
	PlayerID string `json:"playerId"`
	Tag      string `json:"tag"`
}

// Game is a game of a set.
type Game struct {
	Order  int    `json:"order"`
	Winner string `json:"winner"` // the winning entrant's ID
	// Characters maps entrant IDs to the character they played.
	Characters map[string]int `json:"characters"`
}

func fileName(number int) string {
	return fmt.Sprintf("%s/octagon-%d.json", Dir, number)
}

// Load reads a downloaded Octagon. It reports false if it hasn't been
// downloaded, or was saved without brackets or in an older format, so that it
// is downloaded again.
func Load(number int) (Tournament, bool, error) {
	var t Tournament
	if err := config.ReadJSON(fileName(number), &t); err != nil {
		return t, false, err
	}
	return t, t.Number != 0 && len(t.Events) > 0 && t.Version >= version, nil
}

// LoadRange reads the downloaded Octagons from first to last, skipping missing ones.
func LoadRange(first, last int) ([]Tournament, error) {
	var out []Tournament
	for n := first; n <= last; n++ {
		t, ok, err := Load(n)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func save(t Tournament) error {
	return config.WriteJSON(fileName(t.Number), t)
}
