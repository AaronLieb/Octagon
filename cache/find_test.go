package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func cachePlayers(t *testing.T, names ...string) {
	t.Helper()
	if err := Clear(); err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		data, _ := json.Marshal(startgg.CachedPlayer{Name: name, ID: i + 1})
		if err := Set(playerKey(name), data); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFindPlayer(t *testing.T) {
	// "aaron" sorts first and is within range of most searches below, so taking
	// the first match instead of the closest one fails. `octagon rating` did.
	cachePlayers(t, "aaron", "Baron", "Baronet", "Zed")

	tests := []struct{ search, want string }{
		{"Baron", "Baron"},
		{"BARON", "Baron"},
		{"Baronn", "Baron"},
		{"Baronett", "Baronet"},
		{"zedd", "Zed"},
	}
	for _, tt := range tests {
		got, err := FindPlayer(tt.search)
		if err != nil || got.Name != tt.want {
			t.Errorf("FindPlayer(%q) = %v, %v; want %s", tt.search, got, err, tt.want)
		}
	}

	if got, err := FindPlayer("completely different"); err == nil {
		t.Errorf("found %v, want an error", got)
	}
}

func TestFindPlayerEmptyCache(t *testing.T) {
	cachePlayers(t)
	if _, err := FindPlayer("anyone"); err == nil {
		t.Error("expected an error telling the TO to populate the cache")
	}
}

func TestPopulatePlayerCache(t *testing.T) {
	tests := []struct {
		tournament string
		history    int
		want       string
	}{
		{"octagon-136", 2, "[octagon-135 octagon-136]"},
		{"octagon-2", 5, "[octagon-1 octagon-2]"},
		{"my-weekly-3", 1, "[my-weekly-3]"},
		{"octagon", 1, "[octagon-140]"}, // regression: the default value was rejected
	}
	for _, tt := range tests {
		t.Run(tt.tournament, func(t *testing.T) {
			cachePlayers(t)
			fake := startggtest.Install(t, map[string]startggtest.Handler{
				"GetTournament":   startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-140"}}`),
				"GetParticipants": startggtest.JSON(`{"tournament":{"participants":{"pageInfo":{"totalPages":1},"nodes":[{"gamerTag":"Alice","player":{"id":1}}]}}}`),
			})
			if err := PopulatePlayerCache(context.Background(), tt.tournament, tt.history); err != nil {
				t.Fatal(err)
			}
			var slugs []any
			for _, c := range fake.Calls("GetParticipants") {
				slugs = append(slugs, c.Vars["slug"])
			}
			if got := fmt.Sprint(slugs); got != tt.want {
				t.Errorf("fetched %s, want %s", got, tt.want)
			}
			if p, err := FindPlayer("alice"); err != nil || startgg.ToString(p.ID) != "1" {
				t.Errorf("cached player = %v, %v", p, err)
			}
		})
	}
}

func TestPopulatePlayerCacheUnnumberedTournament(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournament": startggtest.JSON(`{"tournament":{"slug":"tournament/one-off"}}`),
	})
	if err := PopulatePlayerCache(context.Background(), "one-off", 1); err == nil {
		t.Error("expected an error")
	}
}

func TestPlayerCharacter(t *testing.T) {
	cachePlayers(t)
	if got, err := GetPlayerCharacter(1); err == nil {
		t.Errorf("got %q before anything was cached", got)
	}
	if err := SetPlayerCharacter(1, "Random"); err != nil {
		t.Fatal(err)
	}
	if got, err := GetPlayerCharacter(1); err != nil || got != "Random" {
		t.Errorf("got %q, %v", got, err)
	}
}
