package tournament

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

const readySet = `{"id":100,"round":-2,"state":1,"slots":[
	{"entrant":{"id":11,"participants":[{"player":{"id":1,"gamerTag":"Alice"}}]}},
	{"entrant":{"id":22,"participants":[{"player":{"id":2,"gamerTag":"Bob"}}]}}]}`

func setsPage(totalPages int, nodes ...string) string {
	return fmt.Sprintf(`{"event":{"sets":{"pageInfo":{"totalPages":%d},"nodes":[%s]}}}`, totalPages, strings.Join(nodes, ","))
}

func results(winners ...int) []GameResult {
	games := make([]GameResult, len(winners))
	for i, w := range winners {
		games[i].Winner = w
	}
	return games
}

func TestFetchReportableSets(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1, readySet))})

	sets, err := FetchReportableSets(context.Background(), "tournament/octagon-1/event/redemption-bracket", false)
	if err != nil {
		t.Fatal(err)
	}
	want := Set{
		ID: 100, Player1: Player{"Alice", 1}, Player2: Player{"Bob", 2}, Round: "LR2",
		Entrant1: 11, Entrant2: 22, State: StateNotStarted, IsRedemption: true, Event: "redemption-bracket", round: -2,
	}
	if len(sets) != 1 || !reflect.DeepEqual(sets[0], want) {
		t.Errorf("got %+v, want %+v", sets, want)
	}
}

func TestFetchReportableSetsReadsEveryPage(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetReportableSets": startggtest.Pages(setsPage(2, readySet), setsPage(2, readySet)),
	})
	sets, err := FetchReportableSets(context.Background(), "e", false)
	if err != nil || len(sets) != 2 {
		t.Errorf("got %d sets, err %v; want 2", len(sets), err)
	}
}

func TestFetchReportableSetsStates(t *testing.T) {
	var nodes []string
	for state := 1; state <= 7; state++ {
		nodes = append(nodes, strings.Replace(strings.Replace(readySet, `"id":100`, fmt.Sprintf(`"id":%d`, state), 1), `"state":1`, fmt.Sprintf(`"state":%d`, state), 1))
	}
	for includeCompleted, want := range map[bool]string{false: "[1 2 4 6 7]", true: "[1 2 3 4 6 7]"} {
		fake := startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1, nodes...))})
		sets, err := FetchReportableSets(context.Background(), "e", includeCompleted)
		if err != nil {
			t.Fatal(err)
		}
		var states []int
		for _, s := range sets {
			states = append(states, s.State)
		}
		if got := fmt.Sprint(states); got != want {
			t.Errorf("includeCompleted=%v: states %s, want %s", includeCompleted, got, want)
		}
		// Regression: start.gg answers filtered queries from stale data.
		if vars := fake.Calls("GetReportableSets")[0].Vars; len(vars) != 2 {
			t.Errorf("sent %v, want only the slug and page", vars)
		}
	}
}

func TestFetchEventSetsBuilding(t *testing.T) {
	tests := []struct {
		name, page string
		want       bool
	}{
		{"just started", `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":0},"nodes":[]}}}`, true},
		{"running", `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[` + readySet + `]}}}`, false},
		// Every set is finished, but the event isn't marked complete yet.
		{"all done", `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[` + strings.Replace(readySet, `"state":1`, `"state":3`, 1) + `]}}}`, false},
		{"not started", `{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":0},"nodes":[]}}}`, false},
	}
	for _, tt := range tests {
		startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(tt.page)})
		got, err := FetchEventSets(context.Background(), "e", false)
		if err != nil || got.Building != tt.want {
			t.Errorf("%s: building = %v, %v; want %v", tt.name, got.Building, err, tt.want)
		}
	}
}

func TestFetchEventSetsStartable(t *testing.T) {
	preview := strings.Replace(readySet, `"id":100`, `"id":"preview_1_2"`, 1)
	noPlayers := `{"id":"preview_1_1","round":1,"state":1,"slots":[{"entrant":null},{"entrant":null}]}`
	onePlayer := `{"id":"preview_1_3","round":1,"state":1,"slots":[{"entrant":{"id":7,"participants":[{"player":{"id":1,"gamerTag":"Alice"}}]}},{"entrant":null}]}`
	tests := []struct {
		name, page string
		want       bool
	}{
		{"laid out", `{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[` + preview + `]}}}`, true},
		// Redemption, before anyone is in it.
		{"empty", `{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":0},"nodes":[]}}}`, false},
		// Regression: start.gg lays out some brackets before anyone is in them.
		{"laid out, nobody in it", `{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[` + noPlayers + `]}}}`, false},
		{"laid out, one player", `{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[` + onePlayer + `]}}}`, false},
		{"started", `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[` + readySet + `]}}}`, false},
		// After pools, the Top 16 has its players but no sets until started.
		{"pools over", `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[` + inPhase(preview, "Top 16", "1") + `]}}}`, true},
		{"pools going", `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[` + readySet + `,` + inPhase(noPlayers, "Top 16", "1") + `]}}}`, false},
	}
	for _, tt := range tests {
		startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(tt.page)})
		got, err := FetchEventSets(context.Background(), "e", false)
		if err != nil || got.Startable != tt.want {
			t.Errorf("%s: startable = %v, %v; want %v", tt.name, got.Startable, err, tt.want)
		}
		// Only a phase after the first is named.
		if want := map[bool]string{true: "Top 16"}[tt.name == "pools over"]; got.StartablePhase != want {
			t.Errorf("%s: phase %q, want %q", tt.name, got.StartablePhase, want)
		}
	}
}

// inPhase puts a set in a pool of a phase.
func inPhase(set, phase, pool string) string {
	return strings.Replace(set, `"slots"`, fmt.Sprintf(`"phaseGroup":{"displayIdentifier":%q,"phase":{"name":%q}},"slots"`, pool, phase), 1)
}

// When the bracket has pools, each set says which one it's in, as rounds have
// the same names in each. One bracket says nothing.
func TestFetchEventSetsPools(t *testing.T) {
	set := func(id int, phase, pool string) string {
		return inPhase(strings.Replace(readySet, `"id":100`, fmt.Sprintf(`"id":%d`, id), 1), phase, pool)
	}
	for _, tt := range []struct {
		name  string
		nodes []string
		want  string
	}{
		{"one bracket", []string{set(1, "Bracket", "1"), set(2, "Bracket", "1")}, ", "},
		{"pools", []string{set(1, "Bracket", "1"), set(2, "Bracket", "2"), set(3, "Top 16", "1")}, "Pool 1, Pool 2, Top 16"},
		{"no pool", []string{readySet}, ""},
	} {
		startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1, tt.nodes...))})
		got, err := FetchEventSets(context.Background(), "e", false)
		if err != nil {
			t.Fatal(err)
		}
		var pools []string
		for _, s := range got.Sets {
			pools = append(pools, s.Pool)
		}
		slices.Sort(pools)
		if strings.Join(pools, ", ") != tt.want {
			t.Errorf("%s: pools %q, want %q", tt.name, strings.Join(pools, ", "), tt.want)
		}
	}
}

// A redemption bracket is only offered to be started with at least 4 players;
// singles always is.
func TestFetchEventSetsStartableRedemption(t *testing.T) {
	preview := strings.Replace(readySet, `"id":100`, `"id":"preview_1_2"`, 1)
	for _, tt := range []struct {
		event    string
		entrants int
		want     bool
	}{
		{startgg.EventRedemptionBracket, 3, false},
		{startgg.EventRedemptionBracket, 4, true},
		{startgg.EventUltimateSingles, 3, true},
	} {
		page := fmt.Sprintf(`{"event":{"state":"CREATED","numEntrants":%d,"sets":{"pageInfo":{"totalPages":1},"nodes":[%s]}}}`, tt.entrants, preview)
		startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(page)})
		got, err := FetchEventSets(context.Background(), startgg.EventSlug("tournament/octagon-7", tt.event), false)
		if err != nil || got.Startable != tt.want {
			t.Errorf("%s with %d: startable = %v, %v; want %v", tt.event, tt.entrants, got.Startable, err, tt.want)
		}
	}
}

// fakeStartGGSite logs in as a TO and records the pools start.gg is asked to start.
func fakeStartGGSite(t *testing.T) *[]string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	if err := config.WriteJSONPrivate("startgg-session.json", startggprod.Session{Cookie: "gg_session=abc"}); err != nil {
		t.Fatal(err)
	}
	var started []string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started = append(started, r.URL.Path)
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(site.Close)
	prev := startggprod.RESTURL
	startggprod.RESTURL = site.URL + "/"
	t.Cleanup(func() { startggprod.RESTURL = prev })
	startggtest.InstallProd(t, map[string]startggtest.Handler{"GetCurrentUser": startggtest.JSON(`{"currentUser":{"id":5}}`)})
	return &started
}

func TestStartBracket(t *testing.T) {
	pools := `"phases":[{"id":1,"name":"Bracket","phaseGroups":{"nodes":[{"id":3568147,"state":1},{"id":3568148,"state":2}]}},{"id":2,"name":"Top 16","phaseGroups":{"nodes":[{"id":9,"state":1}]}}]`
	poolsOver := strings.Replace(pools, `{"id":3568147,"state":1}`, `{"id":3568147,"state":3}`, 1)
	topStarted := strings.Replace(poolsOver, `{"id":9,"state":1}`, `{"id":9,"state":2}`, 1)
	tests := []struct {
		name, event, phase string
		want               []string
		wantErr            error
	}{
		// Only the first phase's pools that haven't started.
		{"not started", `{"event":{"state":"CREATED",` + pools + `}}`, "", []string{"/phase_group/3568147/start"}, nil},
		// Regression: with two TOs, one may click "Start bracket" just after the
		// other has. That mustn't start the Top 16.
		{"already started", `{"event":{"state":"ACTIVE",` + pools + `}}`, "", nil, ErrAlreadyStarted},
		{"already started, pools over", `{"event":{"state":"ACTIVE",` + poolsOver + `}}`, "", nil, ErrAlreadyStarted},
		{"top 16", `{"event":{"state":"ACTIVE",` + poolsOver + `}}`, "Top 16", []string{"/phase_group/9/start"}, nil},
		{"top 16 started", `{"event":{"state":"ACTIVE",` + topStarted + `}}`, "Top 16", nil, ErrAlreadyStarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			started := fakeStartGGSite(t)
			startggtest.Install(t, map[string]startggtest.Handler{"GetEventPhaseGroups": startggtest.JSON(tt.event)})
			err := StartBracket(context.Background(), "tournament/octagon-193/event/redemption-bracket", tt.phase)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if fmt.Sprint(*started) != fmt.Sprint(tt.want) {
				t.Errorf("started %v, want %v", *started, tt.want)
			}
		})
	}

	started := fakeStartGGSite(t)
	startggtest.Install(t, map[string]startggtest.Handler{"GetEventPhaseGroups": startggtest.JSON(`{"event":{"state":"CREATED","phases":[]}}`)})
	if err := StartBracket(context.Background(), "e", ""); err == nil || len(*started) != 0 {
		t.Errorf("no bracket: err = %v, started %v", err, *started)
	}
	// The Top 16 can't start before the pools, nor a phase that isn't there.
	for _, phase := range []string{"Top 16", "Top 8"} {
		startggtest.Install(t, map[string]startggtest.Handler{"GetEventPhaseGroups": startggtest.JSON(`{"event":{"state":"CREATED",` + pools + `}}`)})
		if err := StartBracket(context.Background(), "e", phase); err == nil || len(*started) != 0 {
			t.Errorf("%s before pools: err = %v, started %v", phase, err, *started)
		}
	}
}

func TestFetchReportableSetsSkipsUnusable(t *testing.T) {
	tests := map[string]string{
		"preview ID":      strings.Replace(readySet, `"id":100`, `"id":"preview_1_2"`, 1),
		"no slots":        `{"id":1,"slots":[]}`,
		"missing entrant": `{"id":1,"slots":[{"entrant":null},{"entrant":null}]}`,
		"null player ID":  strings.Replace(readySet, `"id":2,`, `"id":null,`, 1),
	}
	for name, node := range tests {
		t.Run(name, func(t *testing.T) {
			startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1, node, readySet))})
			sets, err := FetchReportableSets(context.Background(), "e", false)
			if err != nil || len(sets) != 1 || sets[0].ID != 100 {
				t.Errorf("got %+v, err %v; want only set 100", sets, err)
			}
		})
	}
}

func TestFetchSet(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSet": startggtest.JSON(`{"set":` + readySet + `}`)})
	set, err := FetchSet(context.Background(), 100)
	if err != nil || set.ID != 100 || set.Entrant1 != 11 || set.Player2.Name != "Bob" {
		t.Errorf("got %+v, %v", set, err)
	}
	if got := fmt.Sprint(fake.Calls("GetReportableSet")[0].Vars["setId"]); got != "100" {
		t.Errorf("asked for set %s", got)
	}

	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSet": startggtest.JSON(`{"set":null}`)})
	if _, err := FetchSet(context.Background(), 100); !errors.Is(err, ErrSetNotFound) {
		t.Errorf("unknown set: err = %v", err)
	}
}

func TestValidateSetScore(t *testing.T) {
	// Every score reachable in five games; only these are finished sets.
	valid := map[[2]int]bool{
		{2, 0}: true, {2, 1}: true, {0, 2}: true, {1, 2}: true,
		{3, 0}: true, {3, 1}: true, {3, 2}: true, {0, 3}: true, {1, 3}: true, {2, 3}: true,
	}
	for p1 := range 6 {
		for p2 := range 6 {
			// The set's winner wins the last game.
			var games []GameResult
			first, second := GameResult{Winner: 1}, GameResult{Winner: 2}
			if p1 > p2 {
				p1, p2, first, second = p2, p1, second, first
			}
			for range p1 {
				games = append(games, first)
			}
			for range p2 {
				games = append(games, second)
			}
			if first.Winner == 2 {
				p1, p2 = p2, p1
			}
			games = append(games, GameResult{}) // unplayed games are ignored
			if err := ValidateSetScore(games); (err == nil) != valid[[2]int{p1, p2}] {
				t.Errorf("%d-%d: err = %v", p1, p2, err)
			}
		}
	}
}

// Once a player has won, the set is over: their win must be the last game.
func TestValidateSetScoreOrder(t *testing.T) {
	for _, tt := range []struct {
		winners []int
		valid   bool
	}{
		{[]int{1, 2, 1}, true},
		{[]int{2, 1, 1}, true},
		{[]int{1, 1, 2}, false},       // WWL: over after two games
		{[]int{1, 1, 1, 2, 2}, false}, // WWWLL: over after three
		{[]int{2, 2, 1, 1, 1}, true},  // a reverse sweep
		{[]int{1, 1, 2, 1, 2}, false}, // 3-2, but over after four
		{[]int{2, 1, 1, 0, 0}, true},  // unplayed games don't count
		{[]int{1, 1, 2, 0, 0}, false},
	} {
		var games []GameResult
		for _, w := range tt.winners {
			games = append(games, GameResult{Winner: w})
		}
		if err := ValidateSetScore(games); (err == nil) != tt.valid {
			t.Errorf("%v: err = %v, want valid %v", tt.winners, err, tt.valid)
		}
	}
}

func TestReportSet(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"ReportSet": startggtest.JSON(`{}`)})
	set := Set{ID: 100, Entrant1: 11, Entrant2: 22, State: StateInProgress}
	games := results(1, 2, 2, 0, 0)
	games[0].P1CharID = 1302
	games[2].P2CharID = 1746

	if err := ReportSet(context.Background(), set, games); err != nil {
		t.Fatal(err)
	}

	vars, _ := json.Marshal(fake.Calls("ReportSet")[0].Vars)
	var got struct {
		SetID    int `json:"setId"`
		WinnerID int `json:"winnerId"`
		GameData []struct {
			GameNum, WinnerID int
			Selections        []struct{ EntrantID, CharacterID int }
		} `json:"gameData"`
	}
	if err := json.Unmarshal(vars, &got); err != nil {
		t.Fatal(err)
	}
	if got.SetID != 100 || got.WinnerID != 22 {
		t.Errorf("reported set %d won by %d, want set 100 won by 22", got.SetID, got.WinnerID)
	}
	if s := fmt.Sprint(got.GameData); s != "[{1 11 [{11 1302}]} {2 22 []} {3 22 [{22 1746}]}]" {
		t.Errorf("game data = %s", s)
	}
}

func TestReportSetResetsCompletedSets(t *testing.T) {
	for _, state := range []int{StateInProgress, StateCompleted} {
		fake := startggtest.Install(t, map[string]startggtest.Handler{
			"ReportSet": startggtest.JSON(`{}`), "ResetSet": startggtest.JSON(`{}`),
		})
		if err := ReportSet(context.Background(), Set{ID: 1, State: state}, results(1, 1)); err != nil {
			t.Fatal(err)
		}
		if reset := len(fake.Calls("ResetSet")) == 1; reset != (state == StateCompleted) {
			t.Errorf("state %d: reset = %v", state, reset)
		}
	}
}

func TestReportDQ(t *testing.T) {
	for _, tt := range []struct{ player, state, winner, resets int }{
		{1, StateInProgress, 22, 0}, {2, StateNotStarted, 11, 0}, {2, StateCompleted, 11, 1},
	} {
		fake := startggtest.Install(t, map[string]startggtest.Handler{
			"ReportDQ": startggtest.JSON(`{}`), "ResetSet": startggtest.JSON(`{}`),
		})
		set := Set{ID: 100, Entrant1: 11, Entrant2: 22, State: tt.state}
		if err := ReportDQ(context.Background(), set, tt.player); err != nil {
			t.Fatal(err)
		}
		if got := fake.Calls("ReportDQ")[0].Vars["winnerId"]; got != float64(tt.winner) {
			t.Errorf("DQ of player %d: winner = %v, want %d", tt.player, got, tt.winner)
		}
		if got := len(fake.Calls("ResetSet")); got != tt.resets {
			t.Errorf("state %d: %d resets, want %d", tt.state, got, tt.resets)
		}
	}

	fake := startggtest.Install(t, nil)
	if err := ReportDQ(context.Background(), Set{State: StateCompleted}, 3); err == nil || len(fake.Calls("ResetSet")) != 0 {
		t.Errorf("player 3: err = %v, want an error and no reset", err)
	}
}

func TestReportSetInvalidScoreTouchesNothing(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"ResetSet": startggtest.JSON(`{}`)})
	if err := ReportSet(context.Background(), Set{ID: 1, State: StateCompleted}, results(1)); err == nil {
		t.Error("expected an error for a 1-0 score")
	}
	if len(fake.Calls("ResetSet")) != 0 {
		t.Error("an invalid score must not reset the existing result")
	}
}

func TestReportSetStopsIfResetFails(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"ResetSet": startggtest.Error(errors.New("boom"))})
	if err := ReportSet(context.Background(), Set{ID: 1, State: StateCompleted}, results(1, 1)); err == nil {
		t.Error("expected an error")
	}
	if len(fake.Calls("ReportSet")) != 0 {
		t.Error("reported after a failed reset")
	}
}
