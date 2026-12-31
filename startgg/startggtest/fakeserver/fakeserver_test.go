package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/ratings"
	"github.com/AaronLieb/octagon/results"
	"github.com/AaronLieb/octagon/seeding"
	"github.com/AaronLieb/octagon/startgg"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/AaronLieb/octagon/tournament"
)

var (
	fake    *server
	fakeAPI string
)

const singles = "tournament/octagon-200/event/ultimate-singles"

// TestMain points the real start.gg clients at the fake, as the end-to-end tests point the API.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "fakeserver-home")
	if err != nil {
		panic(err)
	}
	code := func() int {
		defer os.RemoveAll(home)
		fake, err = newServer("testdata")
		if err != nil {
			panic(err)
		}
		srv := httptest.NewServer(fake)
		defer srv.Close()
		os.Setenv("HOME", home)
		os.Setenv("STARTGG_API_KEY", Key)
		fakeAPI = srv.URL + "/gql/alpha"
		os.Setenv("STARTGG_API_URL", fakeAPI)
		startggprod.URL, startggprod.RESTURL = srv.URL+"/api/-/gql", srv.URL+"/api/-/rest/"
		if err := config.WriteJSONPrivate("startgg-session.json", startggprod.Session{Cookie: Cookie, User: "Fake TO"}); err != nil {
			panic(err)
		}
		return m.Run()
	}()
	os.Exit(code)
}

func reset(t *testing.T) {
	t.Helper()
	if err := fake.reset(); err != nil {
		t.Fatal(err)
	}
}

func bracket(t *testing.T, slug string) []tournament.BracketSet {
	t.Helper()
	sets, err := tournament.FetchEventSets(context.Background(), slug, true)
	if err != nil {
		t.Fatal(err)
	}
	seeds, err := tournament.FetchSeeds(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return seeds.Apply(sets.Bracket)
}

// signatures describe a bracket without its IDs: each set by where it is and who is in it, and where its players come from.
func signatures(sets []tournament.BracketSet) []string {
	byID := map[string]tournament.BracketSet{}
	for _, s := range sets {
		byID[s.ID] = s
	}
	where := func(id string) string {
		s, ok := byID[id]
		if !ok {
			if id == "" {
				return ""
			}
			return "unlisted"
		}
		return fmt.Sprintf("%s %s %s %s v %s", s.Phase, s.Pool, s.RoundText, s.Slots[0].Player.Name, s.Slots[1].Player.Name)
	}
	var out []string
	for _, s := range sets {
		sig := where(s.ID)
		for _, slot := range s.Slots {
			sig += fmt.Sprintf(" | seed %d from %q pool %q set %q loser %v", slot.Seed, where(slot.From), slot.FromPool, where(slot.FromSet), slot.FromLoser)
		}
		out = append(out, sig)
	}
	slices.Sort(out)
	return out
}

// The fake lays out #200 as start.gg did: the bracket view's saved copy of it has every set and slot the same, but for who is playing now.
func TestOctagon200IsStartgg(t *testing.T) {
	reset(t)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "components", "report", "bracket", "octagon200.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved []struct {
		ID, Phase, Pool, RoundText string
		Slots                      [2]struct {
			Player         *struct{ Name string }
			Seed           int
			From, FromPool string
			FromSet        string
			FromLoser      bool
		}
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, s := range saved {
		listed[s.ID] = true
	}
	var want []tournament.BracketSet
	for _, s := range saved {
		set := tournament.BracketSet{ID: s.ID, Phase: s.Phase, Pool: s.Pool, RoundText: s.RoundText}
		for i, slot := range s.Slots {
			set.Slots[i] = tournament.BracketSlot{Seed: slot.Seed, From: slot.From, FromPool: slot.FromPool, FromSet: slot.FromSet, FromLoser: slot.FromLoser}
			// A slot fed by a listed set takes its player from that set, not a pool's (TestSeedsSayWhichPoolSetFeedsEachSlot).
			if listed[slot.From] {
				set.Slots[i].FromSet, set.Slots[i].FromLoser = "", false
			}
			if slot.Player != nil {
				set.Slots[i].Player.Name = slot.Player.Name
			}
		}
		want = append(want, set)
	}
	got := signatures(bracket(t, singles))
	if w := signatures(want); !slices.Equal(got, w) {
		t.Errorf("#200's bracket differs from start.gg's:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(w, "\n     "))
	}
}

func TestCallReportAndStream(t *testing.T) {
	reset(t)
	ctx := context.Background()
	sets, err := tournament.FetchReportableSets(ctx, singles, false)
	if err != nil {
		t.Fatal(err)
	}
	var ready []tournament.Set
	for _, s := range sets {
		if s.State == tournament.StateNotStarted {
			ready = append(ready, s)
		}
	}
	if len(ready) != 5 {
		t.Fatalf("%d sets ready, want 5: %+v", len(ready), sets)
	}
	set := ready[0]
	if err := tournament.StartSet(ctx, set.ID); err != nil {
		t.Fatal(err)
	}
	streams, err := tournament.Streams(ctx, "tournament/octagon-200")
	if err != nil || len(streams) != 1 {
		t.Fatalf("streams %+v, %v", streams, err)
	}
	if err := tournament.AssignStream(ctx, set.ID, streams[0].ID); err != nil {
		t.Fatal(err)
	}
	set, err = tournament.FetchSet(ctx, set.ID)
	if err != nil {
		t.Fatal(err)
	}
	if set.State != tournament.StateInProgress || set.StartedAt.IsZero() || set.Stream.Name != "neturtle" {
		t.Errorf("called set is %+v", set)
	}
	games := []tournament.GameResult{{Winner: 1, P1Stocks: 2}, {Winner: 2, P2Stocks: 1}, {Winner: 1, P1Stocks: 1}, {Winner: 1, P1Stocks: 3}}
	if err := tournament.SaveProgress(ctx, set, games[:2]); err != nil {
		t.Fatal(err)
	}
	saved, err := tournament.FetchSavedGames(ctx, set)
	if err != nil || len(saved) != 2 || saved[1].P2Stocks != 1 {
		t.Errorf("saved games %+v, %v", saved, err)
	}
	if err := tournament.ReportSet(ctx, set, games, false); err != nil {
		t.Fatal(err)
	}
	set, err = tournament.FetchSet(ctx, set.ID)
	if err != nil || set.State != tournament.StateCompleted {
		t.Errorf("reported set is %+v, %v", set, err)
	}
	queues, err := tournament.StreamQueues(ctx, "tournament/octagon-200")
	if err != nil {
		t.Fatal(err)
	}
	if q := queues[streams[0].ID]; len(q) != 2 {
		t.Errorf("stream queue %v: want the two sets still on stream", q)
	}
}

func TestStartBracket(t *testing.T) {
	reset(t)
	ctx := context.Background()
	slug := "tournament/octagon-200/event/redemption-bracket"
	before, err := tournament.FetchEventSets(ctx, slug, false)
	if err != nil {
		t.Fatal(err)
	}
	if !before.Startable || len(before.Sets) != 0 {
		t.Fatalf("redemption before starting: %+v", before)
	}
	if err := tournament.StartBracket(ctx, slug, ""); err != nil {
		t.Fatal(err)
	}
	if err := tournament.StartBracket(ctx, slug, ""); !errors.Is(err, tournament.ErrAlreadyStarted) {
		t.Errorf("starting again: %v", err)
	}
	after, err := tournament.FetchEventSets(ctx, slug, false)
	if err != nil {
		t.Fatal(err)
	}
	if after.Startable || len(after.Sets) == 0 {
		t.Errorf("redemption after starting: %+v", after)
	}
}

func TestRegistrations(t *testing.T) {
	reset(t)
	ctx := context.Background()
	_, people, err := startgg.AllParticipants(ctx, "octagon")
	if err != nil {
		t.Fatal(err)
	}
	alieb := people[0]
	changed, err := startggprod.SetEvent(ctx, int(alieb.Id.(float64)), startgg.EventRedemptionBracket, true)
	if err != nil || !changed {
		t.Fatalf("SetEvent = %v, %v", changed, err)
	}
	entrants, err := startgg.AllEntrants(ctx, "tournament/octagon-200/event/redemption-bracket")
	if err != nil || len(entrants) != 8 {
		t.Errorf("%d in redemption, %v", len(entrants), err)
	}
	if _, err := startggprod.RemoveParticipant(ctx, int(alieb.Id.(float64))); err == nil {
		t.Error("removed a player from a bracket that has started")
	}
	test15 := people[16]
	if test15.GamerTag != "test15" {
		t.Fatalf("player 17 is %s", test15.GamerTag)
	}
	if _, err := startggprod.SetEvent(ctx, int(test15.Id.(float64)), startgg.EventUltimateSingles, false); err == nil {
		t.Error("took a player out of a bracket that has started")
	}
}

func TestPublishSeeding(t *testing.T) {
	reset(t)
	ctx := context.Background()
	slug := "tournament/octagon-200/event/redemption-bracket"
	_, seeds, err := startgg.AllSeeds(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	var players []brackets.Player
	for _, s := range slices.Backward(seeds) {
		players = append(players, brackets.Player{Name: s.Players[0].GamerTag, ID: s.Players[0].Id})
	}
	if err := seeding.PublishSeeding(ctx, slug, players); err != nil {
		t.Fatal(err)
	}
	_, after, err := startgg.AllSeeds(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	if after[0].Players[0].GamerTag != players[0].Name {
		t.Errorf("seed 1 is %s, want %s", after[0].Players[0].GamerTag, players[0].Name)
	}
}

func TestInjectedFailures(t *testing.T) {
	reset(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	post := func(path string) {
		resp, err := http.Post(srv.URL+path, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %s", path, resp.Status)
		}
	}
	post("/_fake/fail?op=GetTournament&status=500&times=1")
	if _, err := startgg.GetTournament(context.Background(), "octagon"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("first request: %v, want a 500", err)
	}
	if _, err := startgg.GetTournament(context.Background(), "octagon"); err != nil {
		t.Errorf("second request: %v", err)
	}
}

// Every query Octagon sends decodes from the fake's answers, so the fake's shapes are start.gg's.
func TestEveryQueryDecodes(t *testing.T) {
	reset(t)
	ctx := context.Background()
	tournamentSlug := "tournament/octagon-200"
	info, people, err := startgg.AllParticipants(ctx, "octagon")
	if err != nil || len(people) != 21 {
		t.Fatalf("%d participants, %v", len(people), err)
	}
	sets, err := tournament.FetchReportableSets(ctx, singles, true)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := startgg.GetEventPhaseGroups(ctx, singles)
	if err != nil {
		t.Fatal(err)
	}
	tournamentID, eventID := 0, 0
	fmt.Sscan(info.ID, &tournamentID)
	fmt.Sscan(info.Events[1].ID, &eventID)
	queries := map[string]func() error{
		"GetCurrentUser":        func() error { _, err := startgg.GetCurrentUser(ctx); return err },
		"GetEvent":              func() error { _, err := startgg.GetEvent(ctx, singles); return err },
		"GetEntrantsOut":        func() error { _, err := startgg.AllStandings(ctx, singles); return err },
		"GetSets":               func() error { _, err := startgg.AllSets(ctx, singles); return err },
		"GetSetGames":           func() error { _, err := tournament.FetchSavedGames(ctx, sets[0]); return err },
		"GetTournamentStreams":  func() error { _, err := tournament.Streams(ctx, tournamentSlug); return err },
		"GetTournamentEvents":   func() error { _, err := tournament.SideEvents(ctx, tournamentSlug); return err },
		"GetEventSetsWithGames": func() error { _, err := startgg.GetEventSetsWithGames(ctx, info.Events[0].ID, 1, 20); return err },
		"GetResultSets":         func() error { _, err := results.Fetch(ctx, singles); return err },
		"GetByeSets": func() error {
			_, err := startgg.AllByeSets(ctx, groups.Event.Phases[1].PhaseGroups.Nodes[0].Id)
			return err
		},
		"GetPlayers": func() error {
			_, err := startggprod.GetPlayers(ctx, []int{int(people[0].Player.Id.(float64))}, tournamentID)
			return err
		},
		"SearchPlayers":    func() error { _, err := startggprod.SearchPlayers(ctx, "test1", tournamentID, 10); return err },
		"FindParticipants": func() error { _, err := startggprod.FindParticipants(ctx, tournamentID, eventID, "alieb"); return err },
		"Register": func() error {
			_, err := startggprod.Register(ctx, tournamentID, eventID, startggprod.NewPlayer{GamerTag: "Newcomer"})
			return err
		},
	}
	for name, query := range queries {
		if err := query(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCacheRatings(t *testing.T) {
	reset(t)
	if err := fake.cacheRatings(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	db := cache.Open()
	defer func() { _ = db.Close() }()
	alieb := fake.tournament("octagon").people[0]
	if got, err := ratings.Get(context.Background(), alieb.playerID); err != nil || got != alieb.rating {
		t.Errorf("alieb's rating = %v, %v; want %v from the cache", got, err, alieb.rating)
	}
}
