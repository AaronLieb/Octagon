package seeding

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/conflicts"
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
	sets := fmt.Sprintf(`{"event":{"sets":{"nodes":[{"id":1,"round":1,"state":3,"displayScore":"2-0","slots":[`+slot+`,`+slot+`]}]}}}`, 4, 5)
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
	set := `{"id":%d,"round":1,"state":3,"displayScore":"2-0","slots":[` + slot + `,` + slot + `]}`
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

func TestRecentMatchups(t *testing.T) {
	setup(t)
	played := func(a, b int) string {
		slot := `{"entrant":{"participants":[{"player":{"id":%d,"gamerTag":"P%d"}}]}}`
		return fmt.Sprintf(`{"id":1,"round":1,"state":3,"displayScore":"2-0","slots":[`+slot+`,`+slot+`]}`, a, a, b, b)
	}
	// Each event's sets, by slug; any other has none.
	events := map[string]string{
		"tournament/octagon-191/event/ultimate-singles":   played(1, 2),
		"tournament/octagon-190-1/event/ultimate-singles": played(3, 4), // recreated
		"tournament/octagon-190-2/event/ultimate-singles": played(5, 6), // another Octagon's, also recreated
		"tournament/octagon-189/event/ultimate-singles":   played(7, 8),
		"tournament/octagon-188/event/ultimate-singles":   played(9, 10), // too long ago
		"tournament/octagon-192/event/ultimate-singles":   played(11, 12),
		"tournament/octagon-190/event/redemption-bracket": played(13, 14), // none at #191
		"tournament/octagon-189/event/redemption-bracket": played(15, 16), // not the last one
	}
	names := map[string]string{"octagon-190-1": "Octagon #190", "octagon-190-2": "Octagon #19 rematch"}
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetSets": func(vars map[string]any) (string, error) {
			return `{"event":{"sets":{"pageInfo":{"totalPages":1},"nodes":[` + events[vars["slug"].(string)] + `]}}}`, nil
		},
		"GetTournament": func(vars map[string]any) (string, error) {
			return fmt.Sprintf(`{"tournament":{"name":%q}}`, names[vars["slug"].(string)]), nil
		},
	})
	matchups := func(event string) string {
		var out []string
		for _, c := range RecentMatchups(context.Background(), "tournament/octagon-192", event) {
			out = append(out, fmt.Sprintf("%s-%s %s", c.Players[0].Name, c.Players[1].Name, c.Reason))
		}
		return strings.Join(out, ", ")
	}

	if got, want := matchups(startgg.EventUltimateSingles), "P1-P2 recently played in Octagon #191 singles, P3-P4 recently played in Octagon #190 singles, P7-P8 recently played in Octagon #189 singles"; got != want {
		t.Errorf("singles:\n got %s\nwant %s", got, want)
	}
	for _, call := range fake.Calls("GetSets") {
		if slug := call.Vars["slug"].(string); strings.Contains(slug, "octagon-188") {
			t.Errorf("read %s: only the last 3 Octagons count", slug)
		}
	}
	if got, want := matchups(startgg.EventRedemptionBracket), "P11-P12 recently played in Octagon #192 singles, P13-P14 recently played in Octagon #190 redemption"; got != want {
		t.Errorf("redemption:\n got %s\nwant %s", got, want)
	}
	if got := RecentMatchups(context.Background(), "tournament/one-off", startgg.EventUltimateSingles); got != nil {
		t.Errorf("a tournament without a number: %v", got)
	}
}

// With the bracket in two pools, only players in the same pool can meet: seeds
// 1, 4, 5 and 8 in one, 2, 3, 6 and 7 in the other.
func TestCheckPools(t *testing.T) {
	players := make([]brackets.Player, 8)
	for i := range players {
		players[i] = brackets.Player{Name: fmt.Sprintf("P%d", i+1), ID: fmt.Sprint(i + 1)}
	}
	conflict := func(a, b int) []conflicts.Conflict {
		return []conflicts.Conflict{{Priority: 3, Players: []conflicts.Player{{ID: fmt.Sprint(a)}, {ID: fmt.Sprint(b)}}}}
	}
	for _, tt := range []struct {
		a, b, pools int
		meet        bool
	}{
		{1, 2, 1, true},  // the final
		{1, 2, 2, false}, // the top seed of each pool
		{2, 7, 2, true},  // the first round of the second pool
		{2, 7, 1, true},
		{1, 3, 2, false},
	} {
		if got := len(Check(players, conflict(tt.a, tt.b), tt.pools)) > 0; got != tt.meet {
			t.Errorf("P%d and P%d in %d pools: meet = %v, want %v", tt.a, tt.b, tt.pools, got, tt.meet)
		}
	}
}

func TestPools(t *testing.T) {
	groups := func(n int) string {
		nodes := strings.TrimSuffix(strings.Repeat(`{"id":1,"state":1},`, n), ",")
		return `{"event":{"state":"CREATED","phases":[{"id":1,"phaseGroups":{"nodes":[` + nodes + `]}},{"id":2,"phaseGroups":{"nodes":[{"id":3}]}}]}}`
	}
	for _, tt := range []struct {
		answer startggtest.Handler
		want   int
	}{
		{startggtest.JSON(groups(2)), 2},
		{startggtest.JSON(groups(1)), 1},
		{startggtest.JSON(`{"event":{"phases":[]}}`), 1},
		{startggtest.Error(errors.New("down")), 1}, // seeds as one bracket
	} {
		startggtest.Install(t, map[string]startggtest.Handler{"GetEventPhaseGroups": tt.answer})
		if got := Pools(context.Background(), "tournament/octagon-200/event/ultimate-singles"); got != tt.want {
			t.Errorf("Pools = %d, want %d", got, tt.want)
		}
	}
}
