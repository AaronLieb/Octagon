package bracket

import (
	"context"
	"testing"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// --event must choose the entrants seeded, not only where seeding is published.
func TestSeedReadsEntrantsFromTheChosenEvent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	db, err := cache.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournament":    startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-136"}}`),
		"GetSets":          startggtest.JSON(`{"event":null}`),
		"GetUsersForEvent": startggtest.JSON(`{"event":null}`), // stops before any prompt
	})

	if err := seedCommand().Run(context.Background(), []string{"seed", "--event", "squad-strike"}); err == nil {
		t.Fatal("expected an error for an event with no entrants")
	}
	if got := fake.Calls("GetUsersForEvent")[0].Vars["slug"]; got != "tournament/octagon-136/event/squad-strike" {
		t.Errorf("read entrants from %v", got)
	}
}
