package stream

import (
	"context"
	"testing"

	"github.com/AaronLieb/octagon/watcher"
)

func TestAPIBase(t *testing.T) {
	for _, tc := range []struct {
		name, api, port string
		local           bool
		want            string
	}{
		{"OCTAGON_API", "https://to:pw@octagon.beer", "", false, "https://to:pw@octagon.beer"},
		{"local over OCTAGON_API", "https://to:pw@octagon.beer", "", true, "http://localhost:8080"},
		{"local on PORT", "https://to:pw@octagon.beer", "9090", true, "http://localhost:9090"},
		{"no OCTAGON_API", "", "", false, "http://localhost:8080"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OCTAGON_API", tc.api)
			t.Setenv("PORT", tc.port)
			if got := apiBase(tc.local); got != tc.want {
				t.Errorf("apiBase(%v) = %q, want %q", tc.local, got, tc.want)
			}
		})
	}
}

// saved is an Octagon API with games saved on start.gg before the watcher.
type saved struct {
	watcher.Octagon
	games []watcher.Game
}

func (s saved) Progress(context.Context, watcher.Set) ([]watcher.Game, error) { return s.games, nil }

func TestDryRunAnswersWithWhatItWouldHaveSaved(t *testing.T) {
	ctx := context.Background()
	set := watcher.Set{ID: 1}
	d := newDryRun(saved{games: []watcher.Game{{Winner: 2}}})
	if games, _ := d.Progress(ctx, set); len(games) != 1 || games[0].Winner != 2 {
		t.Errorf("before saving: %+v, want start.gg's", games)
	}
	d.Save(ctx, set, []watcher.Game{{Winner: 2}, {Winner: 1}}, false)
	if games, _ := d.Progress(ctx, set); len(games) != 2 || games[1].Winner != 1 {
		t.Errorf("after saving: %+v, want what it would have saved", games)
	}
}
