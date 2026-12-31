package main

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/Khan/genqlient/graphql"
)

// In Octagon #200's Pool 1, test18 beat test11 in WR1 (first), then waits in
// WR2 (winnersNext) against test2, while test11 waits in LR1 (losersNext) against test7.
const (
	first       = "111441037"
	winnersNext = "111441042"
	losersNext  = "111441050"
)

type withKey struct{}

func (withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+Key)
	return http.DefaultTransport.RoundTrip(r)
}

// unlimited talks to the fake without start.gg's request limit, as these tests
// read the whole bracket after every change.
func unlimited(t *testing.T) {
	t.Helper()
	reset(t)
	t.Cleanup(startgg.SetClient(graphql.NewClient(fakeAPI, &http.Client{Transport: withKey{}})))
}

type snapshot map[string]tournament.BracketSet

func snap(t *testing.T) snapshot {
	t.Helper()
	sets, err := tournament.FetchEventSets(context.Background(), singles, true)
	if err != nil {
		t.Fatal(err)
	}
	b := snapshot{}
	for _, s := range sets.Bracket {
		b[s.ID] = s
	}
	return b
}

func fetch(t *testing.T, id string) tournament.Set {
	t.Helper()
	n, err := strconv.Atoi(id)
	if err != nil {
		t.Fatal(err)
	}
	set, err := tournament.FetchSet(context.Background(), n)
	if err != nil {
		t.Fatalf("fetching set %s: %v", id, err)
	}
	return set
}

func win(player int) []tournament.GameResult {
	return []tournament.GameResult{{Winner: player}, {Winner: player}}
}

func (b snapshot) has(t *testing.T, id string, players ...string) {
	t.Helper()
	s := b[id]
	got := []string{s.Slots[0].Player.Name, s.Slots[1].Player.Name}
	slices.Sort(got)
	want := append(players, make([]string, 2-len(players))...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("set %s has %q, want %q", id, got, want)
	}
}

func (b snapshot) state(t *testing.T, id string, want int) {
	t.Helper()
	if s := b[id]; s.State != want {
		t.Errorf("set %s is in state %d, want %d", id, s.State, want)
	}
}

func TestFixtureForResets(t *testing.T) {
	unlimited(t)
	b := snap(t)
	b.state(t, first, tournament.StateCompleted)
	b.has(t, winnersNext, "test2", "test18")
	b.has(t, losersNext, "test7", "test11")
	b.state(t, winnersNext, tournament.StateNotStarted)
	b.state(t, losersNext, tournament.StateNotStarted)
}

func TestResetBeforeLaterSetsStart(t *testing.T) {
	unlimited(t)
	ctx := context.Background()
	set := fetch(t, first)
	if err := tournament.ResetSet(ctx, set.ID, false); err != nil {
		t.Fatal(err)
	}
	b := snap(t)
	b.state(t, first, tournament.StateNotStarted)
	b.has(t, winnersNext, "test2")
	b.has(t, losersNext, "test7")

	if err := tournament.ReportSet(ctx, fetch(t, first), win(1), false); err != nil {
		t.Fatal(err)
	}
	b = snap(t)
	b.has(t, winnersNext, "test2", "test11")
	b.has(t, losersNext, "test7", "test18")
}

func TestResetAfterLaterSetsStart(t *testing.T) {
	for _, tt := range []struct {
		name    string
		started []string
		play    func(context.Context, tournament.Set) error
	}{
		{"winner's next set started", []string{winnersNext}, playStart},
		{"winner's next set reported", []string{winnersNext}, playReport},
		{"loser's next set called", []string{losersNext}, playCall},
		{"both next sets started", []string{winnersNext, losersNext}, playStart},
	} {
		t.Run(tt.name, func(t *testing.T) {
			unlimited(t)
			ctx := context.Background()
			for _, id := range tt.started {
				if err := tt.play(ctx, fetch(t, id)); err != nil {
					t.Fatal(err)
				}
			}
			set := fetch(t, first)
			if n, ok := tournament.IsLaterSets(tournament.ResetSet(ctx, set.ID, false)); !ok || n != len(tt.started) {
				t.Fatalf("reset alone: later sets %d, %v; want %d, true", n, ok, len(tt.started))
			}
			b := snap(t)
			b.state(t, first, tournament.StateCompleted)
			b.has(t, winnersNext, "test2", "test18")

			if err := tournament.ResetSet(ctx, set.ID, true); err != nil {
				t.Fatal(err)
			}
			b = snap(t)
			for _, id := range []string{first, winnersNext, losersNext} {
				b.state(t, id, tournament.StateNotStarted)
			}
			b.has(t, winnersNext, "test2")
			b.has(t, losersNext, "test7")
		})
	}
}

func TestChangingTheWinnerMovesBothPlayers(t *testing.T) {
	unlimited(t)
	ctx := context.Background()
	if err := playReport(ctx, fetch(t, winnersNext)); err != nil {
		t.Fatal(err)
	}

	if _, ok := tournament.IsLaterSets(tournament.ReportSet(ctx, fetch(t, first), win(1), false)); !ok {
		t.Fatal("changing the winner after the next set was reported must ask first")
	}
	b := snap(t)
	b.state(t, winnersNext, tournament.StateCompleted)
	if s := b[first]; s.Winner != 2 {
		t.Errorf("a refused change left set %s won by %d, want 2", first, s.Winner)
	}

	if err := tournament.ReportSet(ctx, fetch(t, first), win(1), true); err != nil {
		t.Fatal(err)
	}
	b = snap(t)
	if s := b[first]; s.State != tournament.StateCompleted || s.Winner != 1 {
		t.Errorf("set %s is in state %d won by %d, want test11 to have won", first, s.State, s.Winner)
	}
	b = snap(t)
	b.state(t, winnersNext, tournament.StateNotStarted)
	b.has(t, winnersNext, "test2", "test11")
	b.has(t, losersNext, "test7", "test18")
}

func TestChangingTheWinnerOfADQ(t *testing.T) {
	unlimited(t)
	ctx := context.Background()
	if err := tournament.ReportDQ(ctx, fetch(t, first), 2, false); err != nil {
		t.Fatal(err)
	}
	b := snap(t)
	b.has(t, winnersNext, "test2", "test11")
	if err := tournament.ReportSet(ctx, fetch(t, first), win(2), false); err != nil {
		t.Fatal(err)
	}
	b = snap(t)
	b.has(t, winnersNext, "test2", "test18")
	b.has(t, losersNext, "test7", "test11")
}

func TestNewScoreWithTheSameWinnerKeepsLaterSets(t *testing.T) {
	unlimited(t)
	ctx := context.Background()
	if err := playReport(ctx, fetch(t, winnersNext)); err != nil {
		t.Fatal(err)
	}
	if err := playStart(ctx, fetch(t, losersNext)); err != nil {
		t.Fatal(err)
	}

	closer := []tournament.GameResult{{Winner: 2, P2Stocks: 1}, {Winner: 1, P1Stocks: 2}, {Winner: 2, P2Stocks: 3}}
	if err := tournament.ReportSet(ctx, fetch(t, first), closer, false); err != nil {
		t.Fatal(err)
	}
	b := snap(t)
	b.state(t, winnersNext, tournament.StateCompleted)
	b.state(t, losersNext, tournament.StateInProgress)
	b.has(t, winnersNext, "test2", "test18")
	saved, err := tournament.FetchSavedGames(ctx, fetch(t, first))
	if err != nil || len(saved) != 3 || saved[2].P2Stocks != 3 {
		t.Errorf("games %+v, %v; want the new 2-1", saved, err)
	}
}

func TestMarkCalled(t *testing.T) {
	unlimited(t)
	ctx := context.Background()
	if err := playCall(ctx, fetch(t, winnersNext)); err != nil {
		t.Fatal(err)
	}
	if s := fetch(t, winnersNext); s.State != tournament.StateCalled || s.StartedAt.IsZero() {
		t.Errorf("called set is %+v", s)
	}
	if err := playStart(ctx, fetch(t, winnersNext)); err != nil {
		t.Fatal(err)
	}
	b := snap(t)
	b.state(t, winnersNext, tournament.StateInProgress)
	if err := tournament.ResetSet(ctx, fetch(t, winnersNext).ID, false); err != nil {
		t.Fatal(err)
	}
	b = snap(t)
	b.state(t, winnersNext, tournament.StateNotStarted)
	if err := playCall(ctx, fetch(t, first)); err == nil {
		t.Error("a completed set can't be called")
	}
}

func playStart(ctx context.Context, s tournament.Set) error { return tournament.StartSet(ctx, s.ID) }
func playCall(ctx context.Context, s tournament.Set) error  { return tournament.MarkCalled(ctx, s.ID) }
func playReport(ctx context.Context, s tournament.Set) error {
	return tournament.ReportSet(ctx, s, win(1), false)
}
