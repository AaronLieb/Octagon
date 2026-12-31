package tournament

import (
	"context"
	"errors"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// start.gg's answer to a reset while a later set has started.
var errLaterSets = errors.New("input:3:2: resetSet Resetting this set will also reset 2 dependent sets. Please pass the argument resetDependentSets: true to this call in order to reset all dependent sets")

func TestResetSet(t *testing.T) {
	for _, later := range []bool{false, true} {
		fake := startggtest.Install(t, map[string]startggtest.Handler{"ResetSet": startggtest.JSON(`{"resetSet":{"id":7,"state":1}}`)})
		if err := ResetSet(context.Background(), 7, later); err != nil {
			t.Fatal(err)
		}
		calls := fake.Calls("ResetSet")
		if len(calls) != 1 || calls[0].Vars["setId"] != float64(7) || calls[0].Vars["resetDependentSets"] != later {
			t.Errorf("later=%v: calls %+v", later, calls)
		}
	}
}

func TestResetSetSaysHowManyLaterSetsWouldReset(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"ResetSet": startggtest.Error(errLaterSets)})
	err := ResetSet(context.Background(), 7, false)
	if n, ok := IsLaterSets(err); !ok || n != 2 {
		t.Errorf("err = %v: later sets %d, %v; want 2, true", err, n, ok)
	}
}

func TestResetSetOtherErrors(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"ResetSet": startggtest.Error(errors.New("boom"))})
	err := ResetSet(context.Background(), 7, false)
	if _, ok := IsLaterSets(err); ok || err == nil {
		t.Errorf("err = %v: want a plain error", err)
	}
}

func TestMarkCalled(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"MarkSetCalled": startggtest.JSON(`{"markSetCalled":{"id":7,"state":6}}`)})
	if err := MarkCalled(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if calls := fake.Calls("MarkSetCalled"); len(calls) != 1 || calls[0].Vars["setId"] != float64(7) {
		t.Errorf("calls %+v", calls)
	}
}

func TestReplacingAResult(t *testing.T) {
	completed := Set{ID: 100, Entrant1: 11, Entrant2: 22, State: StateCompleted, winner: 11}
	for _, tt := range []struct {
		name                   string
		set                    Set
		games                  []GameResult
		resetLater             bool
		updates, resets, sends int
	}{
		{"same winner: only the games change, nothing resets", completed, results(1, 2, 1), false, 1, 0, 0},
		{"new winner: reset, then reported", completed, results(2, 2), false, 0, 1, 1},
		{"new winner, later sets agreed to", completed, results(2, 2), true, 0, 1, 1},
		{"was a DQ: reset, as games can't replace a DQ", Set{ID: 100, Entrant1: 11, Entrant2: 22, State: StateCompleted, winner: 11, dq: true}, results(1, 1), false, 0, 1, 1},
		{"not reported yet: just reported", Set{ID: 100, Entrant1: 11, Entrant2: 22, State: StateInProgress}, results(1, 1), false, 0, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := startggtest.Install(t, map[string]startggtest.Handler{
				"UpdateSetGames": startggtest.JSON(`{}`), "ResetSet": startggtest.JSON(`{}`), "ReportSet": startggtest.JSON(`{}`),
			})
			if err := ReportSet(context.Background(), tt.set, tt.games, tt.resetLater); err != nil {
				t.Fatal(err)
			}
			if got := [3]int{len(fake.Calls("UpdateSetGames")), len(fake.Calls("ResetSet")), len(fake.Calls("ReportSet"))}; got != [3]int{tt.updates, tt.resets, tt.sends} {
				t.Errorf("updates, resets, reports = %v, want %v", got, [3]int{tt.updates, tt.resets, tt.sends})
			}
			if resets := fake.Calls("ResetSet"); len(resets) == 1 && resets[0].Vars["resetDependentSets"] != tt.resetLater {
				t.Errorf("reset later sets = %v, want %v", resets[0].Vars["resetDependentSets"], tt.resetLater)
			}
			if u := fake.Calls("UpdateSetGames"); len(u) == 1 && u[0].Vars["winnerId"] != float64(11) {
				t.Errorf("updated with winner %v, want 11", u[0].Vars["winnerId"])
			}
		})
	}
}

func TestReplacingAResultStopsWhenLaterSetsWouldReset(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"ResetSet": startggtest.Error(errLaterSets)})
	set := Set{ID: 100, Entrant1: 11, Entrant2: 22, State: StateCompleted, winner: 11}
	if n, ok := IsLaterSets(ReportSet(context.Background(), set, results(2, 2), false)); !ok || n != 2 {
		t.Errorf("later sets %d, %v; want 2, true", n, ok)
	}
	if n, ok := IsLaterSets(ReportDQ(context.Background(), set, 1, false)); !ok || n != 2 {
		t.Errorf("DQ: later sets %d, %v; want 2, true", n, ok)
	}
	if len(fake.Calls("ReportSet"))+len(fake.Calls("ReportDQ")) != 0 {
		t.Error("reported after the reset was refused")
	}
}
