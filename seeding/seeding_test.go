package seeding

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// setup isolates the config directory and cache, and caches a rating for player
// IDs 1, 2, 3... so that nothing reaches Firebase.
func setup(t *testing.T, ratings ...float64) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	db, err := cache.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for i, r := range ratings {
		value := binary.LittleEndian.AppendUint64(nil, math.Float64bits(r))
		value = binary.LittleEndian.AppendUint64(value, uint64(time.Now().Unix()))
		if err := cache.Set(fmt.Appendf(nil, "rating-%d", i+1), value); err != nil {
			t.Fatal(err)
		}
	}
}

func entrants(n int) string {
	var nodes []string
	for i := 1; i <= n; i++ {
		nodes = append(nodes, fmt.Sprintf(`{"id":%d,"participants":[{"gamerTag":"P%d","player":{"id":%d}}]}`, 100+i, i, i))
	}
	return fmt.Sprintf(`{"event":{"entrants":{"pageInfo":{"totalPages":1},"nodes":[%s]}}}`, strings.Join(nodes, ","))
}

func names(players []brackets.Player) string {
	var out []string
	for _, p := range players {
		out = append(out, p.Name)
	}
	return strings.Join(out, " ")
}

const noSets = `{"event":{"sets":{"nodes":[]}}}`

func TestPreviousEventSlug(t *testing.T) {
	const main, redemption = startgg.EventUltimateSingles, startgg.EventRedemptionBracket
	tests := []struct{ slug, event, want string }{
		{"tournament/octagon-136", main, "tournament/octagon-135/event/ultimate-singles"},
		{"tournament/octagon-136", "squad-strike", "tournament/octagon-135/event/ultimate-singles"},
		{"tournament/octagon-136", redemption, "tournament/octagon-136/event/ultimate-singles"},
		{"tournament/octagon-1", main, ""},
		{"tournament/one-off", main, ""},
		{"tournament/one-off", redemption, ""},
	}
	for _, tt := range tests {
		got, ok := previousEventSlug(tt.slug, tt.event)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("previousEventSlug(%q, %q) = %q, %v; want %q", tt.slug, tt.event, got, ok, tt.want)
		}
	}
}

func TestGenerateSeedingOrdersByRating(t *testing.T) {
	setup(t, 10, 40, 30, 20)
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournament":    startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-136"}}`),
		"GetSets":          startggtest.JSON(noSets),
		"GetUsersForEvent": startggtest.JSON(entrants(4)),
	})

	players, err := GenerateSeeding(context.Background(), "octagon", startgg.EventUltimateSingles, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(players); got != "P2 P3 P4 P1" {
		t.Errorf("seeding = %s, want P2 P3 P4 P1", got)
	}
	if got := fake.Calls("GetUsersForEvent")[0].Vars["slug"]; got != "tournament/octagon-136/event/ultimate-singles" {
		t.Errorf("seeded %v", got)
	}
	if got := fake.Calls("GetSets")[0].Vars["slug"]; got != "tournament/octagon-135/event/ultimate-singles" {
		t.Errorf("took recent matchups from %v", got)
	}
}

// With 8 players, seeds 4 and 5 meet in the first round, so players rated 4th
// and 5th who met last week must be moved apart.
func TestGenerateSeedingAvoidsLastWeeksMatchups(t *testing.T) {
	setup(t, 80, 70, 60, 50, 40, 30, 20, 10)
	slot := `{"entrant":{"participants":[{"player":{"id":%d,"gamerTag":"P"}}]}}`
	sets := fmt.Sprintf(`{"event":{"sets":{"nodes":[{"id":1,"round":1,"displayScore":"2-0","slots":[`+slot+`,`+slot+`]}]}}}`, 4, 5)
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournament":    startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-136"}}`),
		"GetSets":          startggtest.JSON(sets),
		"GetUsersForEvent": startggtest.JSON(entrants(8)),
	})

	players, err := GenerateSeeding(context.Background(), "octagon", startgg.EventUltimateSingles, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 8 || players[0].Name != "P1" || players[1].Name != "P2" {
		t.Fatalf("seeding = %s; the top two seeds must not move", names(players))
	}
	for _, set := range brackets.CreateBracket(8).WinnersRounds[0] {
		a, b := players[set.Player1-1].Name, players[set.Player2-1].Name
		if a == "P4" && b == "P5" || a == "P5" && b == "P4" {
			t.Errorf("P4 and P5 meet again in round 1: %s", names(players))
		}
	}
}

// Generate says where rating alone put each player, and which conflicts it
// couldn't avoid.
func TestGenerateReportsRatingSeedsAndUnresolved(t *testing.T) {
	// P1 played everyone last week, so some rematch in WR1 can't be avoided.
	setup(t, 50, 40, 30, 20)
	slot := `{"entrant":{"participants":[{"player":{"id":%d,"gamerTag":"P%d"}}]}}`
	set := `{"id":%d,"round":1,"displayScore":"2-0","slots":[` + slot + `,` + slot + `]}`
	sets := `{"event":{"sets":{"nodes":[` + fmt.Sprintf(set, 1, 1, 1, 2, 2) + `,` + fmt.Sprintf(set, 2, 1, 1, 3, 3) + `,` + fmt.Sprintf(set, 3, 1, 1, 4, 4) + `]}}}`
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournament":    startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-136"}}`),
		"GetSets":          startggtest.JSON(sets),
		"GetUsersForEvent": startggtest.JSON(entrants(4)),
	})
	result, err := Generate(context.Background(), "octagon", startgg.EventUltimateSingles, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Seeds) != 4 {
		t.Fatalf("seeding = %s", names(result.Players()))
	}
	for _, s := range result.Seeds {
		if want := fmt.Sprintf("P%d", s.RatingSeed); s.Name != want || s.Unrated {
			t.Errorf("%s: rating seed %d, unrated %v", s.Name, s.RatingSeed, s.Unrated)
		}
	}
	if len(result.Unresolved) == 0 {
		t.Fatal("no unresolved conflicts, but P1 must meet someone they played")
	}
	for _, u := range result.Unresolved {
		if len(u.Meets) == 0 {
			t.Errorf("%+v doesn't say where they meet", u)
		}
	}
}

func TestGenerateSeedingNoEntrants(t *testing.T) {
	setup(t)
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournament":    startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-136"}}`),
		"GetSets":          startggtest.JSON(noSets),
		"GetUsersForEvent": startggtest.JSON(`{"event":null}`),
	})
	if _, err := GenerateSeeding(context.Background(), "octagon", startgg.EventRedemptionBracket, nil); err == nil || !strings.Contains(err.Error(), "redemption-bracket") {
		t.Errorf("err = %v, want one naming the empty event", err)
	}
}

const threeSeeds = `{"event":{"phases":[{"id":7,"seeds":{"pageInfo":{"totalPages":1},"nodes":[
	{"id":501,"players":[{"id":1}]},{"id":502,"players":[{"id":2}]},{"id":503,"players":[{"id":3}]}]}}]}}`

func TestPublishSeeding(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetSeedsPaginated": startggtest.JSON(threeSeeds),
		"UpdateSeeding":     startggtest.JSON(`{}`),
	})
	// The CLI passes float64 IDs and the API passes ints.
	players := []brackets.Player{{Name: "C", ID: 3}, {Name: "A", ID: float64(1)}, {Name: "B", ID: 2}}
	if err := PublishSeeding(context.Background(), "e", players); err != nil {
		t.Fatal(err)
	}
	vars := fake.Calls("UpdateSeeding")[0].Vars
	var got []string
	for _, m := range vars["seedMapping"].([]any) {
		m := m.(map[string]any)
		got = append(got, fmt.Sprintf("%v=%v", m["seedNum"], m["seedId"]))
	}
	if s := strings.Join(got, " "); s != "1=503 2=501 3=502" || vars["phaseId"] != float64(7) {
		t.Errorf("published %s to phase %v", s, vars["phaseId"])
	}
}

// Regression: this used to panic.
func TestPublishSeedingPlayerDroppedOut(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"GetSeedsPaginated": startggtest.JSON(threeSeeds)})
	err := PublishSeeding(context.Background(), "e", []brackets.Player{{Name: "A", ID: 1}, {Name: "Dropout", ID: 99}})
	if err == nil || !strings.Contains(err.Error(), "Dropout") {
		t.Errorf("err = %v, want one naming the missing player", err)
	}
	if len(fake.Calls("UpdateSeeding")) != 0 {
		t.Error("published an incomplete seeding")
	}
}

func TestPublishSeedingNoPhases(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"GetSeedsPaginated": startggtest.JSON(`{"event":{"phases":[]}}`)})
	if err := PublishSeeding(context.Background(), "e", nil); err == nil {
		t.Error("expected an error")
	}
}
