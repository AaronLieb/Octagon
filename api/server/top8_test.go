package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

const (
	top8Singles    = "tournament/octagon-136/event/ultimate-singles"
	top8Redemption = "tournament/octagon-136/event/redemption-bracket"
)

// threePlayers is a double-elimination bracket of three: the first beats the second in
// winners finals and again in grand finals, and the third goes out in losers.
// Entrant IDs start at first, and a player's ID is ten times their entrant's.
func threePlayers(first int, names [3]string, finished bool) string {
	entrant := func(i int) string {
		id, tag := first+i, names[i]
		if _, after, found := strings.Cut(tag, " | "); found {
			tag = after
		}
		return fmt.Sprintf(`{"id":%d,"name":%q,"participants":[{"player":{"id":%d,"gamerTag":%q}}]}`, id, names[i], id*10, tag)
	}
	set := func(id, round int, a, b string, winner int) string {
		state := 3
		if winner == 0 {
			state = 1
		}
		return fmt.Sprintf(`{"id":%d,"round":%d,"fullRoundText":"Round %d","state":%d,"winnerId":%d,"displayScore":"A 2 - B 0",
			"phaseGroup":{"phase":{"phaseOrder":1}},"slots":[%s,%s]}`, id, round, round, state, winner, a, b)
	}
	slot := func(from string, i int) string {
		kind := "set"
		if from == "" {
			kind = "seed"
		}
		return fmt.Sprintf(`{"prereqId":%q,"prereqType":%q,"entrant":%s}`, from, kind, entrant(i))
	}
	state, champion := "COMPLETED", first
	if !finished {
		state, champion = "ACTIVE", 0
	}
	sets := []string{
		set(1, 1, slot("", 1), slot("", 2), first+1),
		set(2, 2, slot("", 0), slot("1", 1), first),
		set(3, -1, slot("2", 1), slot("1", 2), first+1),
		set(4, 3, slot("2", 0), slot("3", 1), champion),
	}
	return fmt.Sprintf(`{"event":{"state":%q,"sets":{"pageInfo":{"totalPages":1},"nodes":[%s]}}}`, state, strings.Join(sets, ","))
}

// gamesOf is a page of one set, whose every game has the characters given by entrant ID.
func gamesOf(entrants []int, games ...map[int]int) string {
	var slots, nodes []string
	for _, id := range entrants {
		slots = append(slots, fmt.Sprintf(`{"entrant":{"id":%d,"participants":[{"player":{"id":%d,"gamerTag":""}}]}}`, id, id*10))
	}
	for i, g := range games {
		var selections []string
		for _, id := range entrants {
			if g[id] != 0 {
				selections = append(selections, fmt.Sprintf(`{"entrant":{"id":%d},"character":{"id":%d}}`, id, g[id]))
			}
		}
		nodes = append(nodes, fmt.Sprintf(`{"orderNum":%d,"selections":[%s]}`, i+1, strings.Join(selections, ",")))
	}
	return fmt.Sprintf(`{"event":{"sets":{"pageInfo":{"totalPages":1},"nodes":[{"id":1,"slots":[%s],"games":[%s]}]}}}`,
		strings.Join(slots, ","), strings.Join(nodes, ","))
}

func top8Handlers(singles, redemption string) handlers {
	bySlug := func(answers map[string]string) startggtest.Handler {
		return func(vars map[string]any) (string, error) {
			return answers[fmt.Sprint(vars["slug"])], nil
		}
	}
	return handlers{
		"GetTournament": startggtest.JSON(`{"tournament":{"name":"The Octagon #136","slug":"tournament/octagon-136",
			"startAt":1791250200,"timezone":"America/Los_Angeles"}}`),
		"GetResultSets":     bySlug(map[string]string{top8Singles: singles, top8Redemption: redemption}),
		"GetSeedsPaginated": startggtest.JSON(`{"event":{"phases":[]}}`),
		"GetEvent":          bySlug(map[string]string{top8Singles: `{"event":{"id":501}}`, top8Redemption: `{"event":{"id":502}}`}),
		"GetEventSetsWithGames": func(vars map[string]any) (string, error) {
			if fmt.Sprint(vars["eventId"]) == "502" {
				return gamesOf([]int{4, 5}, map[int]int{4: 1338}), nil
			}
			// Ann plays four characters, and nobody says what Bo played.
			return gamesOf([]int{1, 3},
				map[int]int{1: 1766, 3: 1331}, map[int]int{1: 1766}, map[int]int{1: 1747}, map[int]int{1: 1747},
				map[int]int{1: 1766}, map[int]int{1: 1453}, map[int]int{1: 1295}), nil
		},
	}
}

func TestTop8(t *testing.T) {
	singles := threePlayers(1, [3]string{"TS | Ann", "Bo", "Cy"}, true)
	redemption := threePlayers(4, [3]string{"Dee", "Eli", "Flo"}, true)
	setup(t, top8Handlers(singles, redemption))

	var got top8Response
	request(t, "GET", "/api/results/top8?tournament=octagon", "", http.StatusOK, &got)
	start := time.Unix(1791250200, 0)
	if got.StartAt == nil || !got.StartAt.Equal(start) {
		t.Errorf("startAt = %v, want %v", got.StartAt, start)
	}
	got.StartAt = nil
	want := top8Response{
		Name: "The Octagon #136", Slug: "octagon-136", Entrants: 3, Finished: true,
		Top8: []top8Player{
			{ID: "10", Placement: 1, Tag: "Ann", Sponsor: "TS", Characters: []top8Character{{ID: 1766, Games: 3, Costume: 1}, {ID: 1747, Games: 2, Costume: 1}, {ID: 1295, Games: 1, Costume: 1}}},
			{ID: "20", Placement: 2, Tag: "Bo", Characters: []top8Character{}},
			{ID: "30", Placement: 3, Tag: "Cy", Characters: []top8Character{{ID: 1331, Games: 1, Costume: 1}}},
		},
		Redemption: []top8Player{
			{ID: "40", Placement: 1, Tag: "Dee", Characters: []top8Character{{ID: 1338, Games: 1, Costume: 1}}},
			{ID: "50", Placement: 2, Tag: "Eli", Characters: []top8Character{}},
			{ID: "60", Placement: 3, Tag: "Flo", Characters: []top8Character{}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestTop8DrawsTheSavedCostumes(t *testing.T) {
	singles := threePlayers(1, [3]string{"TS | Ann", "Bo", "Cy"}, true)
	redemption := threePlayers(4, [3]string{"Dee", "Eli", "Flo"}, true)
	setup(t, top8Handlers(singles, redemption))
	for _, body := range []string{
		`{"playerId":"10","character":1766,"costume":7}`,
		`{"playerId":"10","character":1295,"costume":3}`,
		`{"playerId":"40","character":1338,"costume":2}`,
		// Another player's Steve, which isn't Ann's.
		`{"playerId":"30","character":1766,"costume":5}`,
	} {
		var got wire.Message
		request(t, "PUT", "/api/alts", body, http.StatusOK, &got)
		if got.Message != "Costume saved" {
			t.Errorf("PUT %s = %q, want Costume saved", body, got.Message)
		}
	}

	var got top8Response
	request(t, "GET", "/api/results/top8?tournament=octagon", "", http.StatusOK, &got)
	ann := []top8Character{{ID: 1766, Games: 3, Costume: 7}, {ID: 1747, Games: 2, Costume: 1}, {ID: 1295, Games: 1, Costume: 3}}
	if !reflect.DeepEqual(got.Top8[0].Characters, ann) {
		t.Errorf("Ann's characters = %+v, want %+v", got.Top8[0].Characters, ann)
	}
	cy := []top8Character{{ID: 1331, Games: 1, Costume: 1}}
	if !reflect.DeepEqual(got.Top8[2].Characters, cy) {
		t.Errorf("Cy's characters = %+v, want %+v", got.Top8[2].Characters, cy)
	}
	dee := []top8Character{{ID: 1338, Games: 1, Costume: 2}}
	if !reflect.DeepEqual(got.Redemption[0].Characters, dee) {
		t.Errorf("Dee's characters = %+v, want %+v", got.Redemption[0].Characters, dee)
	}
}

func TestSetAltRefuses(t *testing.T) {
	for _, tt := range []struct{ name, body, want string }{
		{"no player", `{"character":1302,"costume":2}`, "the request has no playerId"},
		{"no costume", `{"playerId":"10","character":1302}`, "the request has no costume"},
		{"an unknown character", `{"playerId":"10","character":9999,"costume":2}`, "That character isn't known"},
		{"costume 9", `{"playerId":"10","character":1302,"costume":9}`, "That character has no such costume"},
		{"a Mii's second costume", `{"playerId":"10","character":1311,"costume":2}`, "That character has no such costume"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, nil)
			var got wire.Error
			request(t, "PUT", "/api/alts", tt.body, http.StatusBadRequest, &got)
			if !strings.HasPrefix(got.Error, tt.want) {
				t.Errorf("error = %q, want one starting %q", got.Error, tt.want)
			}
		})
	}
}

func TestTop8FailsOnAnInvalidCostumesFile(t *testing.T) {
	setup(t, top8Handlers(threePlayers(1, [3]string{"Ann", "Bo", "Cy"}, true), ""))
	path := filepath.Join(config.GetConfigPath(), "alts.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var got wire.Error
	request(t, "GET", "/api/results/top8?tournament=octagon", "", http.StatusInternalServerError, &got)
	if !strings.Contains(got.Error, "alts.json is not valid JSON") {
		t.Errorf("error = %q, want it to name alts.json", got.Error)
	}
	request(t, "PUT", "/api/alts", `{"playerId":"10","character":1302,"costume":2}`, http.StatusInternalServerError, &got)
	if data, _ := os.ReadFile(path); string(data) != "{" {
		t.Errorf("alts.json = %s, want it untouched", data)
	}
}

func TestTop8WaitsForSingles(t *testing.T) {
	fake := setup(t, top8Handlers(threePlayers(1, [3]string{"Ann", "Bo", "Cy"}, false), ""))

	var got top8Response
	request(t, "GET", "/api/results/top8?tournament=octagon", "", http.StatusOK, &got)
	if got.Finished || got.Entrants != 3 || len(got.Top8) != 0 || len(got.Redemption) != 0 {
		t.Errorf("got %+v, want an unfinished bracket of 3 with nobody listed", got)
	}
	if calls := fake.Calls("GetEventSetsWithGames"); len(calls) != 0 {
		t.Errorf("fetched the games of an unfinished bracket: %v", calls)
	}
}

func TestTop8LeavesOutRedemption(t *testing.T) {
	singles := threePlayers(1, [3]string{"Ann", "Bo", "Cy"}, true)
	for _, tt := range []struct {
		name, redemption string
		unfinished       bool
	}{
		{"still being played", threePlayers(4, [3]string{"Dee", "Eli", "Flo"}, false), true},
		{"never run", `{"event":null}`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, top8Handlers(singles, tt.redemption))
			var got top8Response
			request(t, "GET", "/api/results/top8?tournament=octagon", "", http.StatusOK, &got)
			if !got.Finished || len(got.Top8) != 3 || len(got.Redemption) != 0 || got.RedemptionUnfinished != tt.unfinished {
				t.Errorf("got %+v, want the top 8 without redemption, unfinished = %v", got, tt.unfinished)
			}
		})
	}
}

func TestTop8Fails(t *testing.T) {
	singles := threePlayers(1, [3]string{"Ann", "Bo", "Cy"}, true)
	redemption := threePlayers(4, [3]string{"Dee", "Eli", "Flo"}, true)
	down := startggtest.Error(errors.New("start.gg is down"))
	for _, tt := range []struct {
		name   string
		change func(h handlers)
		status int
		want   string
	}{
		{"no such tournament", func(h handlers) { h["GetTournament"] = startggtest.JSON(`{"tournament":null}`) }, http.StatusNotFound, "start.gg has no tournament called octagon"},
		{"the tournament", func(h handlers) { h["GetTournament"] = down }, http.StatusInternalServerError, ""},
		{"singles' results", func(h handlers) { h["GetResultSets"] = down }, http.StatusInternalServerError, ""},
		{"singles' games", func(h handlers) { h["GetEventSetsWithGames"] = down }, http.StatusInternalServerError, ""},
		{"redemption's results", func(h handlers) {
			h["GetResultSets"] = func(vars map[string]any) (string, error) {
				if vars["slug"] == top8Redemption {
					return "", errors.New("start.gg is down")
				}
				return singles, nil
			}
		}, http.StatusInternalServerError, ""},
		{"redemption's games", func(h handlers) {
			h["GetEventSetsWithGames"] = func(vars map[string]any) (string, error) {
				if fmt.Sprint(vars["eventId"]) == "502" {
					return "", errors.New("start.gg is down")
				}
				return gamesOf([]int{1, 2}, map[int]int{1: 1766}), nil
			}
		}, http.StatusInternalServerError, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := top8Handlers(singles, redemption)
			tt.change(h)
			setup(t, h)
			var got wire.Error
			request(t, "GET", "/api/results/top8?tournament=octagon", "", tt.status, &got)
			if got.Error == "" || !strings.Contains(got.Error, tt.want) {
				t.Errorf("error = %q, want one with %q", got.Error, tt.want)
			}
		})
	}
}
