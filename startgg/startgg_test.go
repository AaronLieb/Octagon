package startgg_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestGetClientKeepsReturningMissingKeyError(t *testing.T) {
	t.Setenv("STARTGG_API_KEY", "")
	// Regression: the second call used to return a nil client and a nil error,
	// which crashed the long-running API server.
	for i := range 2 {
		if _, err := startgg.GetClient(context.Background()); err == nil {
			t.Fatalf("call %d: expected an error without an API key", i+1)
		}
	}
}

func TestGetTournamentSlug(t *testing.T) {
	tests := []struct {
		name    string
		handler startggtest.Handler
		want    string
		wantErr string
	}{
		{"found", startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-136"}}`), "tournament/octagon-136", ""},
		{"unknown slug", startggtest.JSON(`{"tournament":null}`), "", `no tournament found for "octagon"`},
		{"request fails", startggtest.Error(errors.New("boom")), "", "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			startggtest.Install(t, map[string]startggtest.Handler{"GetTournament": tt.handler})
			got, err := startgg.GetTournamentSlug(context.Background(), "octagon")
			if got != tt.want {
				t.Errorf("slug = %q, want %q", got, tt.want)
			}
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestAllParticipantsReadsEveryPage(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetParticipants": startggtest.Pages(
			`{"tournament":{"name":"Octagon","participants":{"pageInfo":{"totalPages":2},"nodes":[{"gamerTag":"A"},{"gamerTag":"B"}]}}}`,
			`{"tournament":{"name":"Octagon","participants":{"pageInfo":{"totalPages":2},"nodes":[{"gamerTag":"C"}]}}}`,
		),
	})
	info, got, err := startgg.AllParticipants(context.Background(), "octagon")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Octagon" || len(got) != 3 || got[2].GamerTag != "C" {
		t.Errorf("got %+v, %+v", info, got)
	}
	if n := len(fake.Calls("GetParticipants")); n != 2 {
		t.Errorf("made %d requests, want 2", n)
	}
}

func TestAllSetsFailsIfAnyPageFails(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetSets": startggtest.Pages(`{"event":{"sets":{"pageInfo":{"totalPages":2},"nodes":[{"id":1}]}}}`),
	})
	if got, err := startgg.AllSets(context.Background(), "e"); err == nil {
		t.Errorf("got %v with no error; a partial list must not look complete", got)
	}
}

func TestAllSeeds(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetSeedsPaginated": startggtest.Pages(
			`{"event":{"phases":[{"id":7,"seeds":{"pageInfo":{"totalPages":2},"nodes":[{"id":1}]}}]}}`,
			`{"event":{"phases":[{"id":7,"seeds":{"pageInfo":{"totalPages":2},"nodes":[{"id":2}]}}]}}`,
		),
	})
	phase, seeds, err := startgg.AllSeeds(context.Background(), "e")
	if err != nil || startgg.ToString(phase) != "7" || len(seeds) != 2 {
		t.Errorf("phase=%v seeds=%v err=%v", phase, seeds, err)
	}
}

func TestAllSeedsNoPhases(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetSeedsPaginated": startggtest.JSON(`{"event":{"phases":[]}}`),
	})
	phase, seeds, err := startgg.AllSeeds(context.Background(), "e")
	if err != nil || phase != nil || len(seeds) != 0 {
		t.Errorf("phase=%v seeds=%v err=%v", phase, seeds, err)
	}
}

func TestToStringAndToID(t *testing.T) {
	for _, id := range []any{float64(1234567), int64(1234567), 1234567, "1234567"} {
		if got := startgg.ToString(id); got != "1234567" {
			t.Errorf("ToString(%T) = %q", id, got)
		}
	}
	if got := startgg.ToID("1234567"); got != 1234567 {
		t.Errorf("ToID = %v (%T)", got, got)
	}
	if got := startgg.ToID("preview_1"); got != "preview_1" {
		t.Errorf("ToID(non-numeric) = %v", got)
	}
}
