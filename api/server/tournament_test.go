package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestGetTournament(t *testing.T) {
	fake := setup(t, handlers{"GetTournament": startggtest.JSON(`{"tournament":{"id":1,"name":"Octagon #193",
		"slug":"tournament/octagon-193","shortSlug":"octagon","startAt":1797994800,"timezone":"America/Los_Angeles"}}`)})
	var got tournamentInfo
	request(t, http.MethodGet, "/api/tournament?tournament=octagon", "", http.StatusOK, &got)
	if got.Name != "Octagon #193" || got.Slug != "octagon-193" {
		t.Errorf("got %+v, want Octagon #193, octagon-193", got)
	}
	// In the tournament's time zone, so the page shows the night it's on.
	if got.StartAt == nil || !got.StartAt.Equal(time.Unix(1797994800, 0)) {
		t.Fatalf("startAt = %v", got.StartAt)
	}
	if _, offset := got.StartAt.Zone(); offset != -8*3600 {
		t.Errorf("startAt offset = %d, want Seattle's", offset)
	}
	// Every page asks when it loads; start.gg is asked once.
	router := New()
	for range 2 {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/tournament?tournament=octagon", nil))
	}
	if n := len(fake.Calls("GetTournament")); n != 2 {
		t.Errorf("start.gg asked %d times, want 1", n)
	}
}

func TestGetUnknownTournament(t *testing.T) {
	setup(t, handlers{"GetTournament": startggtest.JSON(`{"tournament":null}`)})
	body := request(t, http.MethodGet, "/api/tournament?tournament=octgon-193", "", http.StatusNotFound, nil)
	if want := "octgon-193"; !strings.Contains(body, want) {
		t.Errorf("body %s doesn't name %q", body, want)
	}
}
