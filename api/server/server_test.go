package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/played"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/AaronLieb/octagon/startgg/startggtest"
	"github.com/gin-gonic/gin"
)

type handlers = map[string]startggtest.Handler

// setup isolates the config directory and cache and installs a fake start.gg.
func setup(t *testing.T, h handlers) *startggtest.Fake {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv("HOME", t.TempDir())
	db, err := cache.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if h == nil {
		h = handlers{}
	}
	if _, ok := h["GetTournament"]; !ok {
		h["GetTournament"] = startggtest.JSON(`{"tournament":{"slug":"tournament/octagon-136"}}`)
	}
	if _, ok := h["GetTournamentEvents"]; !ok { // no side brackets
		h["GetTournamentEvents"] = startggtest.JSON(`{"tournament":{"events":[{"slug":"tournament/octagon-136/event/ultimate-singles","name":"Ultimate Singles"},{"slug":"tournament/octagon-136/event/redemption-bracket","name":"Redemption Bracket"}]}}`)
	}
	return startggtest.Install(t, h)
}

// request sends a request and decodes the JSON response into out, if given.
func request(t *testing.T, method, path, body string, wantStatus int, out any) string {
	t.Helper()
	w := httptest.NewRecorder()
	New().ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	if w.Code != wantStatus {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, wantStatus, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	return w.Body.String()
}

func setNode(id, state int) string {
	return fmt.Sprintf(`{"id":%d,"round":1,"state":%d,"slots":[
		{"entrant":{"id":11,"participants":[{"player":{"id":1,"gamerTag":"Alice"}}]}},
		{"entrant":{"id":22,"participants":[{"player":{"id":2,"gamerTag":"Bob"}}]}}]}`, id, state)
}

func sets(nodes ...string) string {
	return fmt.Sprintf(`{"event":{"sets":{"pageInfo":{"totalPages":1},"nodes":[%s]}}}`, strings.Join(nodes, ","))
}

// perEvent answers with one document for the main event and one for redemption.
func perEvent(main, redemption startggtest.Handler) startggtest.Handler {
	return func(vars map[string]any) (string, error) {
		if strings.Contains(vars["slug"].(string), "redemption") {
			return redemption(vars)
		}
		return main(vars)
	}
}

type setsBody struct {
	Sets    []setResponse
	Warning string
}

func TestGetSetsCombinesBothEvents(t *testing.T) {
	setup(t, handlers{"GetReportableSets": perEvent(startggtest.JSON(sets(setNode(100, 2))), startggtest.JSON(sets(setNode(200, 1))))})
	if err := cache.SetPlayerCharacter(1, "Mario"); err != nil {
		t.Fatal(err)
	}

	var body setsBody
	request(t, "GET", "/api/sets", "", http.StatusOK, &body)
	if len(body.Sets) != 2 {
		t.Fatalf("got %d sets, want 2", len(body.Sets))
	}
	want := setResponse{ID: 100, Player1: player{"Alice", 1}, Player2: player{"Bob", 2}, Round: "WR1", State: 2, Entrant1: 11, Entrant2: 22, P1Char: "Mario", Event: "ultimate-singles"}
	if !reflect.DeepEqual(body.Sets[0], want) {
		t.Errorf("got %+v, want %+v", body.Sets[0], want)
	}
	if !body.Sets[1].IsRedemption || body.Sets[1].Event != "redemption-bracket" {
		t.Error("second set should be marked as redemption")
	}
}

// Several open report pages must not multiply the requests to start.gg.
// Regression: for a minute after a bracket starts, start.gg has no sets for it,
// and the report page looked broken.
func TestGetSetsSaysWhenStartGGIsBuildingTheBracket(t *testing.T) {
	building := `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[]}}}`
	notStarted := `{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[]}}}`
	running := `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[` + setNode(100, 1) + `]}}}`
	tests := []struct {
		name, main, redemption, want string
	}{
		{"singles just started", building, notStarted, `"building":["Ultimate Singles"]`},
		{"redemption just started", running, building, `"building":["Redemption Bracket"]`},
		{"nothing started", notStarted, notStarted, ""},
		{"running", running, notStarted, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, handlers{"GetReportableSets": perEvent(startggtest.JSON(tt.main), startggtest.JSON(tt.redemption))})
			got := request(t, "GET", "/api/sets", "", http.StatusOK, nil)
			if tt.want == "" && strings.Contains(got, "building") || tt.want != "" && !strings.Contains(got, tt.want) {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestStartBracket(t *testing.T) {
	notStarted := `{"event":{"state":"CREATED","phases":[{"id":1,"phaseGroups":{"nodes":[{"id":77,"state":1}]}}]}}`
	started := `{"event":{"state":"ACTIVE","phases":[{"id":1,"phaseGroups":{"nodes":[{"id":77,"state":2}]}}]}}`
	poolsOver := `{"event":{"state":"ACTIVE","phases":[{"id":1,"name":"Bracket","phaseGroups":{"nodes":[{"id":77,"state":3}]}},{"id":2,"name":"Top 16","phaseGroups":{"nodes":[{"id":78,"state":1}]}}]}}`
	tests := []struct {
		name, event, body string
		user              string
		want, starts      int
	}{
		{"starts it", notStarted, `{"event":"redemption-bracket"}`, `{"currentUser":{"id":5}}`, http.StatusOK, 1},
		{"already started", started, `{"event":"redemption-bracket"}`, `{"currentUser":{"id":5}}`, http.StatusConflict, 0},
		{"logged out", notStarted, `{"event":"redemption-bracket"}`, `{"currentUser":null}`, http.StatusForbidden, 0},
		{"unknown event", notStarted, `{"event":"squad-strike"}`, `{"currentUser":{"id":5}}`, http.StatusBadRequest, 0},
		{"side bracket", notStarted, `{"event":"spacies-side-bracket"}`, `{"currentUser":{"id":5}}`, http.StatusOK, 1},
		{"top 16", poolsOver, `{"event":"redemption-bracket","phase":"Top 16"}`, `{"currentUser":{"id":5}}`, http.StatusOK, 1},
		// Starting the bracket after the pools have, as from an old page, doesn't start the Top 16.
		{"bracket after pools", poolsOver, `{"event":"redemption-bracket"}`, `{"currentUser":{"id":5}}`, http.StatusConflict, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{"GetEventPhaseGroups": startggtest.JSON(tt.event), "GetTournamentEvents": startggtest.JSON(withSide)})
			if err := config.WriteJSONPrivate("startgg-session.json", startggprod.Session{Cookie: "gg_session=abc"}); err != nil {
				t.Fatal(err)
			}
			var starts []string
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				starts = append(starts, r.URL.Path)
				fmt.Fprint(w, `{}`)
			}))
			defer site.Close()
			prev := startggprod.RESTURL
			startggprod.RESTURL = site.URL + "/"
			defer func() { startggprod.RESTURL = prev }()
			startggtest.InstallProd(t, map[string]startggtest.Handler{"GetCurrentUser": startggtest.JSON(tt.user)})

			request(t, "POST", "/api/brackets/start", tt.body, tt.want, nil)
			if len(starts) != tt.starts {
				t.Errorf("started %v, want %d", starts, tt.starts)
			}
			if want := "tournament/octagon-136/event/" + strings.Split(tt.body, `"`)[3]; tt.starts > 0 && fake.Calls("GetEventPhaseGroups")[0].Vars["slug"] != want {
				t.Errorf("read %v", fake.Calls("GetEventPhaseGroups")[0].Vars)
			}
		})
	}
}

// withSide is a tournament with a side bracket, as #194 had.
const withSide = `{"tournament":{"events":[` +
	`{"slug":"tournament/octagon-136/event/spacies-side-bracket","name":"Spacies Side Bracket"},` +
	`{"slug":"tournament/octagon-136/event/ultimate-singles","name":"Ultimate Singles"},` +
	`{"slug":"tournament/octagon-136/event/redemption-bracket","name":"Redemption Bracket"}]}}`

// A side bracket's sets are listed with the others, named for it, and so is
// its bracket; it can be started like the others.
func TestGetSetsSideBrackets(t *testing.T) {
	preview := strings.Replace(setNode(5, 1), `"id":5,`, `"id":"preview_5",`, 1)
	fake := setup(t, handlers{
		"GetTournamentEvents": startggtest.JSON(withSide),
		"GetReportableSets": func(vars map[string]any) (string, error) {
			switch slug := vars["slug"].(string); {
			case strings.HasSuffix(slug, "/spacies-side-bracket"):
				return sets(setNode(300, 2)), nil
			case strings.HasSuffix(slug, "/redemption-bracket"):
				return `{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[` + preview + `]}}}`, nil
			default:
				return sets(setNode(100, 2)), nil
			}
		},
		"GetEventSeeds": startggtest.JSON(`{"event":{"phases":[]}}`),
	})
	var body setsBody
	got := request(t, "GET", "/api/sets?bracket=true", "", http.StatusOK, &body)
	if len(body.Sets) != 2 {
		t.Fatalf("sets = %+v, want singles' and the side bracket's", body.Sets)
	}
	for _, set := range body.Sets {
		if want := map[int]string{100: "", 300: "Spacies Side Bracket"}[set.ID]; set.SideBracket != want || set.IsRedemption {
			t.Errorf("set %d in side bracket %q, redemption %v; want %q", set.ID, set.SideBracket, set.IsRedemption, want)
		}
	}
	if !strings.Contains(got, `{"event":"spacies-side-bracket","title":"Spacies Side Bracket","sets":[`) {
		t.Errorf("no side bracket: %s", got)
	}
	// The tournament's events are read once a minute, not each refresh.
	before := len(fake.Calls("GetTournamentEvents"))
	router := New()
	for range 2 {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/sets", nil))
	}
	if n := len(fake.Calls("GetTournamentEvents")) - before; n != 1 {
		t.Errorf("read the events %d times", n)
	}
}

// Without its list of events, the report page still shows singles and
// redemption, and says the side brackets are missing.
func TestGetSetsWithoutTheSideBrackets(t *testing.T) {
	setup(t, handlers{
		"GetTournamentEvents": startggtest.Error(errors.New("boom")),
		"GetReportableSets":   startggtest.JSON(sets(setNode(100, 2))),
	})
	var body setsBody
	request(t, "GET", "/api/sets", "", http.StatusOK, &body)
	if len(body.Sets) != 2 || !strings.Contains(body.Warning, "side brackets") {
		t.Errorf("got %+v", body)
	}
}

func TestGetSetsSaysWhichBracketsCanStart(t *testing.T) {
	preview := strings.Replace(setNode(1, 1), `"id":1,`, `"id":"preview_1",`, 1)
	setup(t, handlers{"GetReportableSets": perEvent(
		startggtest.JSON(`{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[`+preview+`]}}}`),
		startggtest.JSON(`{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[]}}}`),
	)})
	got := request(t, "GET", "/api/sets", "", http.StatusOK, nil)
	if !strings.Contains(got, `"startable":[{"event":"ultimate-singles","title":"Ultimate Singles"}]`) {
		t.Errorf("got %s", got)
	}
}

// After the pools, the report page offers to start the Top 16, and says which
// pool each set is in.
func TestGetSetsPools(t *testing.T) {
	inPool := func(set, phase, pool string) string {
		return strings.Replace(set, `"slots"`, fmt.Sprintf(`"phaseGroup":{"displayIdentifier":%q,"phase":{"name":%q}},"slots"`, pool, phase), 1)
	}
	top16 := inPool(strings.Replace(setNode(1, 1), `"id":1,`, `"id":"preview_1",`, 1), "Top 16", "1")
	setup(t, handlers{"GetReportableSets": perEvent(
		startggtest.JSON(`{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[`+inPool(setNode(2, 1), "Bracket", "2")+`,`+inPool(setNode(3, 3), "Bracket", "1")+`,`+top16+`]}}}`),
		startggtest.JSON(`{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[]}}}`),
	)})
	got := request(t, "GET", "/api/sets", "", http.StatusOK, nil)
	if !strings.Contains(got, `"startable":[{"event":"ultimate-singles","title":"Ultimate Singles Top 16","phase":"Top 16"}]`) {
		t.Errorf("startable: %s", got)
	}
	if !strings.Contains(got, `"pool":"Pool 2"`) {
		t.Errorf("pool: %s", got)
	}
}

// The bracket view asks for every set, with seeds; the lists don't, so that
// they cost no seeds request.
func TestGetSetsBracket(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSets": startggtest.JSON(sets(setNode(100, 3), strings.Replace(strings.Replace(setNode(101, 1), `"id":101,`, `"id":"preview_5",`, 1), `{"entrant":{"id":22`, `{"prereqType":"seed","prereqId":"501","entrant":{"id":22`, 1))),
		"GetEventSeeds":     startggtest.JSON(`{"event":{"phases":[{"name":"Bracket","phaseOrder":1,"seeds":{"nodes":[{"id":1,"seedNum":4,"entrant":{"id":11},"phaseGroup":{"id":7,"displayIdentifier":"1"}}]}}]}}`),
	})
	if got := request(t, "GET", "/api/sets", "", http.StatusOK, nil); strings.Contains(got, "brackets") || len(fake.Calls("GetEventSeeds")) != 0 {
		t.Errorf("without bracket=true: %s, %d seeds requests", got, len(fake.Calls("GetEventSeeds")))
	}
	got := request(t, "GET", "/api/sets?bracket=true", "", http.StatusOK, nil)
	for _, want := range []string{`"brackets":[{"event":"ultimate-singles","title":"Ultimate Singles","sets":[`, `"id":"preview_5"`, `"seed":4`, `"setId":100`, `"seedId":"501"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	// The lists still leave out completed sets.
	if strings.Contains(got, `{"id":100,`) {
		t.Errorf("completed set listed: %s", got)
	}
}

func TestGetSetsSharesStartGGRequests(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSets": startggtest.JSON(sets(setNode(100, 2), setNode(101, 3))),
		"GetReportableSet":  startggtest.JSON(`{"set":` + setNode(100, 2) + `}`),
		"ReportSet":         startggtest.JSON(`{}`),
	})
	router := New()
	send := func(method, path, body string) string {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("%s %s = %d: %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	expect := func(when string, slugs, events int) {
		t.Helper()
		if s, e := len(fake.Calls("GetTournament")), len(fake.Calls("GetReportableSets")); s != slugs || e != events {
			t.Errorf("%s: %d tournament and %d set requests, want %d and %d", when, s, e, slugs, events)
		}
	}

	for range 3 {
		send("GET", "/api/sets", "")
	}
	expect("three page loads", 1, 2)

	// Regression: two TOs, one showing completed sets, doubled the requests.
	// start.gg is asked for every set either way.
	if got := send("GET", "/api/sets?includeCompleted=true", ""); !strings.Contains(got, `"id":101`) {
		t.Errorf("with completed sets: %s", got)
	}
	if got := send("GET", "/api/sets", ""); strings.Contains(got, `"id":101`) {
		t.Errorf("without completed sets: %s", got)
	}
	expect("with and without completed sets", 1, 2)

	// Reporting must not leave the old list in use.
	send("POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"games":[{"winner":1},{"winner":1}]}`)
	send("GET", "/api/sets", "")
	expect("after a report", 1, 4)
}

func TestGetSetsEmptyIsAnArray(t *testing.T) {
	setup(t, handlers{"GetReportableSets": startggtest.JSON(sets())})
	if got := request(t, "GET", "/api/sets", "", http.StatusOK, nil); got != `{"sets":[]}` {
		t.Errorf("got %s", got)
	}
}

func TestGetSetsOneEventFailing(t *testing.T) {
	setup(t, handlers{"GetReportableSets": perEvent(startggtest.JSON(sets(setNode(100, 1))), startggtest.Error(errors.New("boom")))})
	var body setsBody
	request(t, "GET", "/api/sets", "", http.StatusOK, &body)
	if len(body.Sets) != 1 {
		t.Errorf("got %d sets, want the working event's 1", len(body.Sets))
	}
	if !strings.Contains(body.Warning, "Redemption Bracket") {
		t.Errorf("warning = %q, want it to name the failed event", body.Warning)
	}
}

// Regression: a start.gg outage used to look like an empty bracket.
func TestGetSetsBothEventsFailing(t *testing.T) {
	setup(t, handlers{"GetReportableSets": startggtest.Error(errors.New("boom"))})
	request(t, "GET", "/api/sets", "", http.StatusInternalServerError, nil)
}

func TestUnknownTournament(t *testing.T) {
	setup(t, handlers{"GetTournament": startggtest.JSON(`{"tournament":null}`)})
	if got := request(t, "GET", "/api/sets?tournament=nope", "", http.StatusInternalServerError, nil); !strings.Contains(got, "nope") {
		t.Errorf("error doesn't name the tournament: %s", got)
	}
}

func TestReportSet(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 2) + `}`),
		"ReportSet":        startggtest.JSON(`{}`),
	})
	request(t, "POST", "/api/sets/report",
		`{"setId":100,"entrant1":11,"entrant2":22,"games":[{"winner":2,"p1Char":"Mario","p2Char":"Random"},{"winner":2,"p1Char":"Fox"}]}`, http.StatusOK, nil)

	vars := fake.Calls("ReportSet")[0].Vars
	if vars["setId"] != float64(100) || vars["winnerId"] != float64(22) {
		t.Errorf("reported %v", vars)
	}
	if got := fmt.Sprint(vars["gameData"]); !strings.Contains(got, "1302") || !strings.Contains(got, "1746") || !strings.Contains(got, "1286") {
		t.Errorf("character IDs missing from %s", got)
	}
	for id, want := range map[int]string{1: "Fox", 2: "Random"} {
		if got, _ := cache.GetPlayerCharacter(id); got != want {
			t.Errorf("remembered %q for player %d, want %q", got, id, want)
		}
	}
}

// A reported set's characters count towards what its players have played,
// which the stream watcher tells their sides by; saving progress doesn't, as
// a set counts once.
func TestReportSetRecordsCharactersPlayed(t *testing.T) {
	setup(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 2) + `}`),
		"SaveSetProgress":  startggtest.JSON(`{}`),
		"ReportSet":        startggtest.JSON(`{}`),
	})
	games := `[{"winner":2,"p1Char":"Mario","p2Char":"Fox"},{"winner":2,"p1Char":"Mario","p2Char":"Fox"}]`
	known := func(player int) bool {
		odds, err := played.Of(player)
		if err != nil {
			t.Fatal(err)
		}
		return odds.Known()
	}
	request(t, "POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"progress":true,"games":`+games+`}`, http.StatusOK, nil)
	if known(1) {
		t.Error("saving progress counted the set")
	}
	request(t, "POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"games":`+games+`}`, http.StatusOK, nil)
	mario, _ := played.Of(1)
	if !mario.Known() || mario.Chance(1302) <= mario.Chance(1286) {
		t.Error("player 1's Mario wasn't counted")
	}
}

func TestReportDQ(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 1) + `}`),
		"ReportDQ":         startggtest.JSON(`{}`),
	})
	request(t, "POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"dq":2,"games":[]}`, http.StatusOK, nil)
	if vars := fake.Calls("ReportDQ")[0].Vars; vars["setId"] != float64(100) || vars["winnerId"] != float64(11) {
		t.Errorf("reported %v", vars)
	}
}

func TestReportSetRejects(t *testing.T) {
	const games = `"games":[{"winner":1},{"winner":1}]`
	open, completed := `{"set":`+setNode(100, 2)+`}`, `{"set":`+setNode(100, 3)+`}`
	tests := []struct {
		name, set, body string
		want            int
	}{
		{"malformed JSON", open, `{`, http.StatusBadRequest},
		{"unfinished set", open, `{"setId":100,"entrant1":11,"entrant2":22,"games":[{"winner":1}]}`, http.StatusBadRequest},
		{"unknown set", `{"set":null}`, `{"setId":999,"entrant1":11,"entrant2":22,` + games + `}`, http.StatusNotFound},
		// Regression: an out-of-date page silently replaced a result someone else reported.
		{"already reported", completed, `{"setId":100,"entrant1":11,"entrant2":22,` + games + `}`, http.StatusConflict},
		{"DQ of an already reported set", completed, `{"setId":100,"entrant1":11,"entrant2":22,"dq":1}`, http.StatusConflict},
		{"DQ of nobody", open, `{"setId":100,"entrant1":11,"entrant2":22,"dq":3}`, http.StatusBadRequest},
		{"players changed", open, `{"setId":100,"entrant1":11,"entrant2":33,` + games + `}`, http.StatusConflict},
		{"players swapped", open, `{"setId":100,"entrant1":22,"entrant2":11,` + games + `}`, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{"GetReportableSet": startggtest.JSON(tt.set)})
			request(t, "POST", "/api/sets/report", tt.body, tt.want, nil)
			if len(fake.Calls("ReportSet"))+len(fake.Calls("ReportDQ"))+len(fake.Calls("ResetSet")) != 0 {
				t.Error("changed the set anyway")
			}
		})
	}
}

func TestStartSet(t *testing.T) {
	const body = `{"setId":100,"entrant1":11,"entrant2":22}`
	tests := []struct {
		name, set, body string
		want, starts    int
	}{
		{"not started", setNode(100, 1), body, http.StatusOK, 1},
		{"called", setNode(100, 6), body, http.StatusOK, 1},
		{"already started", setNode(100, 2), body, http.StatusOK, 0},
		{"already reported", setNode(100, 3), body, http.StatusConflict, 0},
		{"players changed", setNode(100, 1), `{"setId":100,"entrant1":11,"entrant2":33}`, http.StatusConflict, 0},
		{"unknown set", "null", body, http.StatusNotFound, 0},
		{"malformed JSON", setNode(100, 1), `{`, http.StatusBadRequest, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{
				"GetReportableSet": startggtest.JSON(`{"set":` + tt.set + `}`),
				"StartSet":         startggtest.JSON(`{"markSetInProgress":{"id":100,"state":2}}`),
			})
			request(t, "POST", "/api/sets/start", tt.body, tt.want, nil)
			calls := fake.Calls("StartSet")
			if len(calls) != tt.starts {
				t.Fatalf("started %d times, want %d", len(calls), tt.starts)
			}
			if tt.starts > 0 && calls[0].Vars["setId"] != float64(100) {
				t.Errorf("started %v", calls[0].Vars)
			}
		})
	}
}

// A started set must show as started on the next refresh, not 5 seconds later.
func TestStartSetRefreshesSets(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSets": startggtest.JSON(sets(setNode(100, 1))),
		"GetReportableSet":  startggtest.JSON(`{"set":` + setNode(100, 1) + `}`),
		"StartSet":          startggtest.JSON(`{}`),
	})
	router := New()
	send := func(method, path, body string) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	}
	send("GET", "/api/sets", "")
	send("POST", "/api/sets/start", `{"setId":100,"entrant1":11,"entrant2":22}`)
	send("GET", "/api/sets", "")
	if n := len(fake.Calls("GetReportableSets")); n != 4 {
		t.Errorf("%d set requests, want 4 (two events, twice)", n)
	}
}

func TestReportSetReplacesACompletedSetWhenAsked(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 3) + `}`),
		"ResetSet":         startggtest.JSON(`{}`),
		"ReportSet":        startggtest.JSON(`{}`),
	})
	request(t, "POST", "/api/sets/report",
		`{"setId":100,"entrant1":11,"entrant2":22,"replace":true,"games":[{"winner":1},{"winner":1}]}`, http.StatusOK, nil)
	if len(fake.Calls("ResetSet")) != 1 || len(fake.Calls("ReportSet")) != 1 {
		t.Error("the result wasn't replaced")
	}
}

func TestConflictsRoundTrip(t *testing.T) {
	setup(t, nil)
	if got := request(t, "GET", "/api/conflicts", "", http.StatusOK, nil); got != `{"conflicts":[]}` {
		t.Errorf("empty list = %s", got)
	}

	request(t, "POST", "/api/conflicts", `{"players":[{"id":"1","name":"A"},{"id":"2","name":"B"},{"id":"5","name":"E"}],"reason":"crew","priority":2,"round":"wr1","expiration":"2999-01-02T15:04:00-08:00"}`, http.StatusOK, nil)
	request(t, "POST", "/api/conflicts", `{"players":[{"id":"3","name":"C"},{"id":"4","name":"D"}],"priority":-1}`, http.StatusOK, nil)

	var body struct{ Conflicts []conflictResponse }
	request(t, "GET", "/api/conflicts", "", http.StatusOK, &body)
	if len(body.Conflicts) != 2 {
		t.Fatalf("got %+v, want 2 conflicts", body.Conflicts)
	}
	// Newest first.
	req, crew := body.Conflicts[0], body.Conflicts[1]
	if len(req.Players) != 2 || req.Players[0].Name != "C" || req.Priority != -1 || req.Round != nil || req.Expiration != "" {
		t.Errorf("first = %+v, want the newest: C must play D", req)
	}
	if crew.Round == nil || *crew.Round != "WR1" || crew.Reason != "crew" || crew.Expiration != "2999-01-02T15:04:00-08:00" {
		t.Errorf("second = %+v", crew)
	}
	if want := []conflictPlayer{{"1", "A"}, {"2", "B"}, {"5", "E"}}; !slices.Equal(crew.Players, want) {
		t.Errorf("players = %+v, want %+v", crew.Players, want)
	}
	if created, err := time.Parse(time.RFC3339, crew.Created); err != nil || time.Since(created) > time.Minute {
		t.Errorf("created = %q", crew.Created)
	}

	request(t, "DELETE", "/api/conflicts/"+crew.ID, "", http.StatusOK, nil)
	if left := conflicts.GetConflicts(nil); len(left) != 1 || left[0].Players[0].Name != "C" {
		t.Errorf("left %+v, want only C vs D", left)
	}
	// A second click on a stale page must not delete anything else.
	request(t, "DELETE", "/api/conflicts/"+crew.ID, "", http.StatusNotFound, nil)
	if left := conflicts.GetConflicts(nil); len(left) != 1 {
		t.Errorf("left %+v after a repeated delete", left)
	}
}

func TestConflictsReject(t *testing.T) {
	setup(t, nil)
	two := `"players":[{"id":"1","name":"A"},{"id":"2","name":"B"}]`
	for _, body := range []string{
		`{` + two + `,"priority":1,"round":"finals"}`,
		`{` + two + `,"priority":1,"expiration":"tomorrow"}`,
		// Regression: a time with no offset was read as UTC and expired hours early.
		`{` + two + `,"priority":1,"expiration":"2999-01-02T15:04"}`,
		`{"players":[{"id":"1","name":"A"}],"priority":1}`,
		`{"players":[{"id":"1","name":"A"},{"id":"1","name":"A"}],"priority":1}`,
		`{` + two + `,"priority":0}`,
		`{` + two + `,"priority":4}`,
		`{"players":[{"id":"1"},{"id":"2"},{"id":"3"}],"priority":-1}`,
	} {
		request(t, "POST", "/api/conflicts", body, http.StatusBadRequest, nil)
	}
	if left := conflicts.GetConflicts(nil); len(left) != 0 {
		t.Errorf("saved %+v", left)
	}
}

func TestBiasesRoundTrip(t *testing.T) {
	setup(t, nil)
	if got := request(t, "GET", "/api/biases", "", http.StatusOK, nil); got != `{"biases":[]}` {
		t.Errorf("empty list = %s", got)
	}
	request(t, "POST", "/api/biases", `{"playerId":"1","name":"Alice","spr":1,"reason":"won a regional","expiration":"2999-01-02T15:04:00-08:00"}`, http.StatusOK, nil)
	request(t, "POST", "/api/biases", `{"playerId":"2","name":"Bob","spr":-1}`, http.StatusOK, nil)
	request(t, "POST", "/api/biases", `{"playerId":"1","name":"Alice","spr":1.5}`, http.StatusOK, nil)

	var body struct{ Biases []biasBody }
	request(t, "GET", "/api/biases", "", http.StatusOK, &body)
	if len(body.Biases) != 2 || body.Biases[0].Name != "Alice" || body.Biases[0].SPR != 1.5 || body.Biases[1].Name != "Bob" {
		t.Fatalf("biases = %+v, want Alice's latest, then Bob's", body.Biases)
	}
	if b, ok := config.ActiveBias("1"); !ok || b.SPR != 1.5 {
		t.Error("seeding doesn't use the new bias")
	}

	request(t, "DELETE", "/api/biases/1", "", http.StatusOK, nil)
	request(t, "DELETE", "/api/biases/1", "", http.StatusNotFound, nil)
	if _, ok := config.ActiveBias("1"); ok {
		t.Error("the deleted bias is still used")
	}

	for _, bad := range []string{`{"spr":1}`, `{"playerId":"1","spr":0}`, `{"playerId":"1","spr":-6}`, `{"playerId":"1","spr":5.5}`, `{"playerId":"1","spr":1,"expiration":"tomorrow"}`} {
		request(t, "POST", "/api/biases", bad, http.StatusBadRequest, nil)
	}
}

func TestAttendeesAndPayments(t *testing.T) {
	fake := setup(t, handlers{"GetParticipants": startggtest.JSON(`{"tournament":{"name":"Octagon","slug":"tournament/octagon-1",
		"events":[{"name":"Ultimate Singles","slug":"tournament/octagon-1/event/ultimate-singles"},{"name":"Redemption Bracket","slug":"tournament/octagon-1/event/redemption-bracket"}],
		"participants":{"pageInfo":{"totalPages":1},
		"nodes":[{"id":23456789,"gamerTag":"Alice","contactInfo":{"nameFirst":"Al","nameLast":"Ice"},"player":{"id":1234567},
		"events":[{"name":"Ultimate Singles","slug":"tournament/octagon-1/event/ultimate-singles"}]}]}}}`)})
	router := New()
	send := func(method, path, body string) (int, string) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	expectRecord := func(payment, notes string) {
		t.Helper()
		// Regression: large IDs used to come back as "2.3456789e+07".
		want := `{"attendees":[{"id":"23456789","gamerTag":"Alice","firstName":"Al","lastName":"Ice","playerId":"1234567",` +
			`"events":[{"name":"Ultimate Singles","slug":"ultimate-singles"}],"payment":"` + payment + `","notes":"` + notes + `"}],` +
			`"events":[{"name":"Ultimate Singles","slug":"ultimate-singles"},{"name":"Redemption Bracket","slug":"redemption-bracket"}],` +
			`"slug":"tournament/octagon-1","tournament":"Octagon"}`
		if code, got := send("GET", "/api/attendees", ""); code != http.StatusOK || got != want {
			t.Errorf("got %d %s\nwant %s", code, got, want)
		}
	}

	expectRecord("", "")
	for _, payment := range []string{"15", "unpaid", ""} {
		body := `{"tournament":"tournament/octagon-1","playerId":"1234567","payment":"` + payment + `"}`
		if code, got := send("PUT", "/api/attendees/payment", body); code != http.StatusOK {
			t.Fatalf("saving %q: %d %s", payment, code, got)
		}
		expectRecord(payment, "")
	}
	if code, got := send("PUT", "/api/attendees/notes", `{"tournament":"tournament/octagon-1","playerId":"1234567","notes":"owes $5"}`); code != http.StatusOK {
		t.Fatalf("saving notes: %d %s", code, got)
	}
	expectRecord("", "owes $5")
	if n := len(fake.Calls("GetParticipants")); n != 1 {
		t.Errorf("asked start.gg %d times, want 1", n)
	}
	if code, _ := send("PUT", "/api/attendees/payment", `{"tournament":"octagon","playerId":"1","payment":"15"}`); code == http.StatusOK {
		t.Error("saved a payment under a short slug")
	}
}

func TestStartGGSession(t *testing.T) {
	setup(t, nil)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "good=1" {
			fmt.Fprint(w, `{"data":{"currentUser":{"id":5,"player":{"gamerTag":"alieb"}}}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"currentUser":null}}`)
	}))
	defer site.Close()
	prev := startggprod.URL
	startggprod.URL = site.URL
	defer func() { startggprod.URL = prev }()

	status := func() string { return request(t, "GET", "/api/startgg/session", "", http.StatusOK, nil) }
	if got := status(); got != `{"connected":false}` {
		t.Errorf("before login: %s", got)
	}
	request(t, "PUT", "/api/startgg/session", `{"cookie":"bad=1"}`, http.StatusBadRequest, nil)
	request(t, "PUT", "/api/startgg/session", `{"cookie":"good=1","userAgent":"Safari"}`, http.StatusOK, nil)
	got := status()
	if !strings.Contains(got, `"connected":true,"user":"alieb"`) || strings.Contains(got, "good=1") {
		t.Errorf("after login: %s", got)
	}
	request(t, "DELETE", "/api/startgg/session", "", http.StatusOK, nil)
	if got := status(); got != `{"connected":false}` {
		t.Errorf("after logout: %s", got)
	}
}

func TestSetEvent(t *testing.T) {
	dev := setup(t, handlers{"GetParticipants": startggtest.JSON(`{"tournament":{"name":"Octagon","slug":"tournament/octagon-1","participants":{"pageInfo":{"totalPages":1},"nodes":[]}}}`)})
	prod := startggtest.InstallProd(t, map[string]startggtest.Handler{
		"GetParticipantRegistration": startggtest.JSON(`{"participant":{"id":7,"gamerTag":"Alice","events":[{"id":1}],"eventsInfo":[{"eventId":1,"paid":true}],
			"tournament":{"events":[{"id":1,"slug":"tournament/t/event/ultimate-singles"},{"id":2,"slug":"tournament/t/event/redemption-bracket"}]}}}`),
		"UpdateParticipantEvents": startggtest.JSON(`{"updateParticipantRegistration":{"id":7,"events":[{"id":1},{"id":2}]}}`),
		"GetCurrentUser":          startggtest.JSON(`{"currentUser":{"id":5}}`),
	})
	router := New()
	send := func(body string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("PUT", "/api/attendees/event", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s = %d, want %d: %s", body, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	list := func() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/attendees", nil))
	}

	list()
	if got := send(`{"participantId":"7","event":"redemption-bracket","in":true}`, http.StatusOK); got != `{"changed":true}` {
		t.Errorf("got %s", got)
	}
	list() // the change must show without waiting for the attendees to expire
	if n := len(dev.Calls("GetParticipants")); n != 2 {
		t.Errorf("read attendees %d times, want 2", n)
	}
	if n := len(prod.Calls("UpdateParticipantEvents")); n != 1 {
		t.Errorf("%d changes, want 1", n)
	}

	send(`{"participantId":"x","event":"redemption-bracket","in":true}`, http.StatusBadRequest)
	startggtest.InstallProd(t, map[string]startggtest.Handler{
		"GetParticipantRegistration": startggtest.Error(errors.New("401")),
		"GetCurrentUser":             startggtest.JSON(`{"currentUser":null}`),
	})
	if got := send(`{"participantId":"7","event":"redemption-bracket","in":true}`, http.StatusForbidden); !strings.Contains(got, "octagon login") || !strings.Contains(got, `"login":true`) {
		t.Errorf("logged out: %s", got)
	}

	startggtest.InstallProd(t, map[string]startggtest.Handler{
		"GetCurrentUser":             startggtest.JSON(`{"currentUser":{"id":5}}`),
		"GetParticipantRegistration": startggtest.JSON(`{"participant":{"id":7,"gamerTag":"Alice","events":[{"id":1}],"eventsInfo":[{"eventId":1,"paid":null}],"tournament":{"events":[{"id":2,"slug":"t/event/redemption-bracket"}]}}}`),
	})
	if got := send(`{"participantId":"7","event":"redemption-bracket","in":true}`, http.StatusForbidden); !strings.Contains(got, "admin") || strings.Contains(got, `"login"`) {
		t.Errorf("not an admin: %s", got)
	}
}

func TestStartGGLoginExpires(t *testing.T) {
	setup(t, nil)
	accepted, checks := true, 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checks++
		if accepted && r.Header.Get("Cookie") == "good=1" {
			fmt.Fprint(w, `{"data":{"currentUser":{"id":5,"player":{"gamerTag":"alieb"}}}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"currentUser":null}}`)
	}))
	defer site.Close()
	prev := startggprod.URL
	startggprod.URL = site.URL
	defer func() { startggprod.URL = prev }()

	router := New()
	send := func(method, path, body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w.Body.String()
	}
	send("PUT", "/api/startgg/session", `{"cookie":"good=1"}`)
	if got := send("GET", "/api/startgg/session", ""); !strings.Contains(got, `"connected":true`) {
		t.Fatalf("after login: %s", got)
	}
	before := checks
	send("GET", "/api/startgg/session", "")
	if checks != before {
		t.Error("asked start.gg again on the next poll")
	}

	// The login expires. A page finds out when a change is refused...
	accepted = false
	startggtest.InstallProd(t, map[string]startggtest.Handler{"GetCurrentUser": startggtest.JSON(`{"currentUser":null}`)})
	send("PUT", "/api/attendees/event", `{"participantId":"7","event":"redemption-bracket","in":true}`)
	if got := send("GET", "/api/startgg/session", ""); !strings.Contains(got, `"connected":false,"expired":true,"user":"alieb"`) {
		t.Errorf("after a refused change: %s", got)
	}
	// ...and a page opened later, from the status alone.
	if got := request(t, "GET", "/api/startgg/session", "", http.StatusOK, nil); !strings.Contains(got, `"expired":true`) {
		t.Errorf("new page: %s", got)
	}
}

func TestAttendeesUnknownTournament(t *testing.T) {
	setup(t, handlers{"GetParticipants": startggtest.JSON(`{"tournament":null}`)})
	request(t, "GET", "/api/attendees?tournament=nope", "", http.StatusInternalServerError, nil)
}

func TestPublishSeeding(t *testing.T) {
	fake := setup(t, handlers{
		"GetSeedsPaginated": startggtest.JSON(`{"event":{"phases":[{"id":7,"seeds":{"pageInfo":{"totalPages":1},"nodes":[{"id":501,"players":[{"id":1}]}]}}]}}`),
		"UpdateSeeding":     startggtest.JSON(`{}`),
	})
	request(t, "POST", "/api/seed/publish", `{"redemption":true,"players":[{"name":"A","id":"1"}]}`, http.StatusOK, nil)
	if got := fake.Calls("GetSeedsPaginated")[0].Vars["slug"]; got != "tournament/octagon-136/event/redemption-bracket" {
		t.Errorf("published to %v", got)
	}
	if len(fake.Calls("UpdateSeeding")) != 1 {
		t.Error("nothing was published")
	}
	request(t, "POST", "/api/seed/publish", `{"players":[]}`, http.StatusBadRequest, nil)
}

func TestGetCharacters(t *testing.T) {
	setup(t, nil)
	if got := request(t, "GET", "/api/characters", "", http.StatusOK, nil); !strings.Contains(got, `"name":"Random"`) {
		t.Error("Random is missing")
	}
}

func TestGetSetsSaysWhenEachSetStarted(t *testing.T) {
	started := strings.Replace(setNode(1, 2), `"state":2`, `"state":2,"startedAt":1797489529`, 1)
	setup(t, handlers{"GetReportableSets": perEvent(startggtest.JSON(sets(started, setNode(2, 1))), startggtest.JSON(sets()))})
	var body struct {
		Sets []struct {
			ID        int        `json:"id"`
			StartedAt *time.Time `json:"startedAt"`
		} `json:"sets"`
	}
	request(t, "GET", "/api/sets", "", http.StatusOK, &body)
	if len(body.Sets) != 2 {
		t.Fatalf("got %d sets, want 2", len(body.Sets))
	}
	if s := body.Sets[0]; s.StartedAt == nil || !s.StartedAt.Equal(time.Unix(1797489529, 0)) {
		t.Errorf("started set: startedAt = %v", s.StartedAt)
	}
	if s := body.Sets[1]; s.StartedAt != nil {
		t.Errorf("set not started: startedAt = %v, want none", s.StartedAt)
	}
}

func TestGetSetsListsSetsInCallingOrder(t *testing.T) {
	losers := func(id int) string { return strings.Replace(setNode(id, 1), `"round":1`, `"round":-1`, 1) }
	// Carol is in the Redemption grand final, waiting on set 200.
	waiting := `{"id":201,"round":2,"state":1,"slots":[
		{"prereqType":"set","prereqId":"200","entrant":null},
		{"prereqType":"set","prereqId":"199","entrant":{"id":33,"participants":[{"player":{"id":3,"gamerTag":"Carol"}}]}}]}`
	setup(t, handlers{"GetReportableSets": perEvent(
		startggtest.JSON(sets(setNode(100, 1), losers(101))),
		startggtest.JSON(sets(losers(200), waiting)),
	)})
	var body struct {
		Sets []struct {
			ID      int      `json:"id"`
			Waiting []string `json:"waiting"`
		} `json:"sets"`
	}
	request(t, "GET", "/api/sets", "", http.StatusOK, &body)
	var ids []int
	for _, s := range body.Sets {
		ids = append(ids, s.ID)
	}
	// Main losers first, then Redemption's set that Carol waits on, then main winners.
	if fmt.Sprint(ids) != "[101 200 100]" {
		t.Fatalf("order %v, want [101 200 100]", ids)
	}
	if fmt.Sprint(body.Sets[1].Waiting) != "[Carol]" {
		t.Errorf("waiting on 200: %v, want [Carol]", body.Sets[1].Waiting)
	}
}
