package played

import (
	"testing"
	"time"

	"github.com/AaronLieb/octagon/config"
)

const (
	fox    = 1286
	marth  = 1304
	falco  = 1285
	pikmin = 1310
)

// isolate gives each test its own config directory and an empty history.
func isolate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	loaded = nil
	t.Cleanup(func() { loaded, now = nil, time.Now })
}

func at(days int) time.Time { return epoch.Add(time.Duration(days) * 24 * time.Hour) }

func TestRecordCountsASetOnceAndLasts(t *testing.T) {
	isolate(t)
	game := Game{Players: [2]int{1, 2}, Characters: [2]int{fox, marth}}
	if err := Record(10, at(0), []Game{game, game}); err != nil {
		t.Fatal(err)
	}
	// Reported again, as when a TO edits it: it doesn't count twice.
	if err := Record(10, at(0), []Game{game}); err != nil {
		t.Fatal(err)
	}
	loaded = nil // read back from played.json
	now = func() time.Time { return at(0) }
	o, err := Of(1)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Known() || o.weights[fox] != 2 || o.weights[marth] != 0 {
		t.Errorf("player 1's weights %v, want two games of Fox", o.weights)
	}
}

func TestRecentGamesCountMore(t *testing.T) {
	isolate(t)
	// Fox twice a year ago, then Falco once tonight: a year is two half-lives.
	if err := Record(1, at(0), []Game{{Players: [2]int{1, 2}, Characters: [2]int{fox, 0}}, {Players: [2]int{1, 2}, Characters: [2]int{fox, 0}}}); err != nil {
		t.Fatal(err)
	}
	if err := Record(2, at(360), []Game{{Players: [2]int{1, 2}, Characters: [2]int{falco, 0}}}); err != nil {
		t.Fatal(err)
	}
	now = func() time.Time { return at(360) }
	o, _ := Of(1)
	if got, want := o.weights[fox], 0.5; got < want-0.01 || got > want+0.01 {
		t.Errorf("Fox weighs %.2f, want %.2f", got, want)
	}
	if o.Chance(falco) <= o.Chance(fox) {
		t.Errorf("Falco (tonight) %.3f not likelier than Fox (a year ago) %.3f", o.Chance(falco), o.Chance(fox))
	}
	// A player not seen has no odds of their own.
	if stranger, _ := Of(99); stranger.Known() || stranger.Chance(fox) != stranger.Chance(marth) {
		t.Error("a player never seen has favourites")
	}
}

// A history that can't be read is an error, never treated as empty and saved over.
func TestBrokenHistoryIsNotSavedOver(t *testing.T) {
	isolate(t)
	if err := config.WriteJSON(fileName, "not a history"); err != nil {
		t.Fatal(err)
	}
	if err := Record(1, at(0), []Game{{Players: [2]int{1, 2}, Characters: [2]int{fox, marth}}}); err == nil {
		t.Error("recorded over a broken history")
	}
}

func TestSides(t *testing.T) {
	odds := func(weights map[int]float64) Odds {
		o := Odds{weights: weights}
		for _, w := range weights {
			o.total += w
		}
		return o
	}
	foxMain := odds(map[int]float64{fox: 20, falco: 2})
	marthMain := odds(map[int]float64{marth: 15})
	newcomer := odds(nil)
	tests := []struct {
		name          string
		first, second Odds
		left, right   int
		swapped, sure bool
	}{
		{"as listed", foxMain, marthMain, fox, marth, false, true},
		{"crossed", foxMain, marthMain, marth, fox, true, true},
		{"one character unknown", foxMain, marthMain, 0, fox, true, true},
		{"a secondary", foxMain, marthMain, marth, falco, true, true},
		{"one player new, the other on their main", newcomer, foxMain, pikmin, fox, false, true},
		{"ditto", foxMain, marthMain, fox, fox, false, false},
		{"nothing known", foxMain, marthMain, 0, 0, false, false},
		{"both new", newcomer, newcomer, fox, marth, false, false},
		{"characters neither plays", foxMain, marthMain, pikmin, pikmin + 1, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			swapped, sure := Sides(tt.first, tt.second, tt.left, tt.right)
			if swapped != tt.swapped || sure != tt.sure {
				t.Errorf("Sides = swapped %v, sure %v; want %v, %v", swapped, sure, tt.swapped, tt.sure)
			}
		})
	}
}
