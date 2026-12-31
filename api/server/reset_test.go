package server

import (
	"errors"
	"net/http"
	"testing"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

var errLaterSets = errors.New("resetSet Resetting this set will also reset 1 dependent sets. Please pass the argument resetDependentSets: true to this call in order to reset all dependent sets")

func TestResetSet(t *testing.T) {
	const body = `{"setId":100,"entrant1":11,"entrant2":22}`
	tests := []struct {
		name, set, body string
		want, resets    int
	}{
		{"reported", setNode(100, 3), body, http.StatusOK, 1},
		{"in progress", setNode(100, 2), body, http.StatusOK, 1},
		{"called", setNode(100, 6), body, http.StatusOK, 1},
		{"not started", setNode(100, 1), body, http.StatusOK, 0},
		{"players changed", setNode(100, 3), `{"setId":100,"entrant1":11,"entrant2":33}`, http.StatusConflict, 0},
		{"unknown set", "null", body, http.StatusNotFound, 0},
		{"malformed JSON", setNode(100, 3), `{`, http.StatusBadRequest, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{
				"GetReportableSet": startggtest.JSON(`{"set":` + tt.set + `}`),
				"ResetSet":         startggtest.JSON(`{"resetSet":{"id":100,"state":1}}`),
			})
			request(t, "POST", "/api/sets/reset", tt.body, tt.want, nil)
			calls := fake.Calls("ResetSet")
			if len(calls) != tt.resets {
				t.Fatalf("reset %d times, want %d", len(calls), tt.resets)
			}
			if tt.resets > 0 && (calls[0].Vars["setId"] != float64(100) || calls[0].Vars["resetDependentSets"] != false) {
				t.Errorf("reset %v", calls[0].Vars)
			}
		})
	}
}

func TestResetSetAsksBeforeResettingLaterSets(t *testing.T) {
	reset := func(vars map[string]any) (string, error) {
		if vars["resetDependentSets"] != true {
			return "", errLaterSets
		}
		return `{"resetSet":{"id":100,"state":1}}`, nil
	}
	fake := setup(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 3) + `}`),
		"ResetSet":         reset,
	})
	var refused wire.Error
	request(t, "POST", "/api/sets/reset", `{"setId":100,"entrant1":11,"entrant2":22}`, http.StatusConflict, &refused)
	if refused.Code != wire.CodeResetsLaterSets || refused.Error != "Resetting this set also resets a later set that has started, and their results are lost" {
		t.Errorf("refused with %+v", refused)
	}
	request(t, "POST", "/api/sets/reset", `{"setId":100,"entrant1":11,"entrant2":22,"resetLater":true}`, http.StatusOK, nil)
	if n := len(fake.Calls("ResetSet")); n != 2 {
		t.Errorf("%d resets, want 2", n)
	}
}

func TestReplaceAsksBeforeResettingLaterSets(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 3) + `}`),
		"ResetSet":         startggtest.Error(errLaterSets),
	})
	var refused wire.Error
	request(t, "POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"replace":true,"games":[{"winner":1},{"winner":1}]}`, http.StatusConflict, &refused)
	if refused.Code != wire.CodeResetsLaterSets {
		t.Errorf("refused with %+v", refused)
	}
	if len(fake.Calls("ReportSet")) != 0 {
		t.Error("reported after the reset was refused")
	}
}

func TestMarkSetCalled(t *testing.T) {
	const body = `{"setId":100,"entrant1":11,"entrant2":22}`
	tests := []struct {
		name, set, body string
		want, calls     int
	}{
		{"not started", setNode(100, 1), body, http.StatusOK, 1},
		{"in progress", setNode(100, 2), body, http.StatusOK, 1},
		{"already reported", setNode(100, 3), body, http.StatusConflict, 0},
		{"players changed", setNode(100, 1), `{"setId":100,"entrant1":11,"entrant2":33}`, http.StatusConflict, 0},
		{"unknown set", "null", body, http.StatusNotFound, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{
				"GetReportableSet": startggtest.JSON(`{"set":` + tt.set + `}`),
				"MarkSetCalled":    startggtest.JSON(`{"markSetCalled":{"id":100,"state":6}}`),
			})
			request(t, "POST", "/api/sets/called", tt.body, tt.want, nil)
			calls := fake.Calls("MarkSetCalled")
			if len(calls) != tt.calls {
				t.Fatalf("marked called %d times, want %d", len(calls), tt.calls)
			}
			if tt.calls > 0 && calls[0].Vars["setId"] != float64(100) {
				t.Errorf("marked %v", calls[0].Vars)
			}
		})
	}
}
