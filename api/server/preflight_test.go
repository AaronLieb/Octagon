package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/payments"
	"github.com/AaronLieb/octagon/ratings"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestGetPreflight(t *testing.T) {
	var nodes []string
	for i, tag := range []string{"Dee", "Ace", "Cal", "Bea"} {
		nodes = append(nodes, fmt.Sprintf(`{"id":%d,"participants":[{"gamerTag":%q,"player":{"id":%d}}]}`, 100+i, tag, i+1))
	}
	setup(t, handlers{
		"GetUsersForEvent":    startggtest.JSON(`{"event":{"entrants":{"pageInfo":{"totalPages":1},"nodes":[` + strings.Join(nodes, ",") + `]}}}`),
		"GetEventPhaseGroups": startggtest.JSON(`{"event":{"phases":[{"phaseGroups":{"nodes":[{"id":1},{"id":2}]}}]}}`),
	})
	// Dee (1) and Ace (2) are rated; Cal (3) and Bea (4) aren't.
	t.Cleanup(func() { rating = ratings.Get })
	rating = func(_ context.Context, id startgg.ID) (float64, error) {
		if r, ok := map[string]float64{"1": 50, "2": 40}[startgg.ToString(id)]; ok {
			return r, nil
		}
		return 0, errors.New("no rating")
	}
	slug := "tournament/octagon-136"
	for _, id := range []string{"1", "3"} {
		if err := payments.Set(slug, id, payments.Ten); err != nil {
			t.Fatal(err)
		}
	}
	for _, con := range []conflicts.Conflict{
		{Priority: 2, Reason: "same crew", Players: []conflicts.Player{{Name: "Dee", ID: "1"}, {Name: "Ace", ID: "2"}}},
		// Only one of them is entered, so it can't be broken tonight.
		{Priority: 1, Reason: "roommates", Players: []conflicts.Player{{Name: "Dee", ID: "1"}, {Name: "Zed", ID: "9"}}},
		{Priority: -1, Reason: "asked for it", Players: []conflicts.Player{{Name: "old tag", ID: "3"}, {Name: "Bea", ID: "4"}}},
	} {
		if err := conflicts.SaveConflict(con); err != nil {
			t.Fatal(err)
		}
	}
	if err := config.SaveBias(config.Bias{PlayerID: "2", SPR: 1, Reason: "back from a break"}); err != nil {
		t.Fatal(err)
	}

	var got preflight
	request(t, http.MethodGet, "/api/seed/preflight?tournament=octagon", "", http.StatusOK, &got)
	if got.Entered != 4 || got.CheckedIn != 2 || got.Pools != 2 {
		t.Errorf("entered %d, checked in %d, pools %d; want 4, 2, 2", got.Entered, got.CheckedIn, got.Pools)
	}
	names := func(ps []seedPlayer) string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Name)
		}
		return strings.Join(out, ", ")
	}
	if n := names(got.Unrated); n != "Bea, Cal" {
		t.Errorf("unrated %q, want Bea, Cal", n)
	}
	if n := names(got.Absent); n != "Ace, Bea" {
		t.Errorf("not checked in %q, want Ace, Bea", n)
	}
	if len(got.Conflicts) != 2 || got.Skipped != 1 {
		t.Fatalf("conflicts %+v, skipped %d", got.Conflicts, got.Skipped)
	}
	// By tonight's tags.
	if n := names(got.Conflicts[1].Players); n != "Cal, Bea" || !got.Conflicts[1].Request {
		t.Errorf("set request %+v", got.Conflicts[1])
	}
	if len(got.Biases) != 1 || got.Biases[0].Name != "Ace" || got.Biases[0].SPR != 1 {
		t.Errorf("biases %+v", got.Biases)
	}
}
