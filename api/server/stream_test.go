package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestSaveProgress(t *testing.T) {
	tests := []struct {
		name, games, want string
	}{
		{"games so far", `[{"winner":1,"p1Char":"Mario","p2Char":"Fox"}]`, `[map[entrant1Score:0 entrant2Score:0 gameNum:1 selections:[map[characterId:1302 entrantId:11] map[characterId:1286 entrantId:22]] stageId:<nil> winnerId:11]]`},
		{"with stocks left", `[{"winner":2,"p2Stocks":2}]`, `[map[entrant1Score:0 entrant2Score:2 gameNum:1 selections:<nil> stageId:<nil> winnerId:22]]`},
		// start.gg ignores an empty game list, so 0 - 0 is one game with no winner.
		{"back to 0 - 0", `[]`, `[map[entrant1Score:0 entrant2Score:0 gameNum:1 selections:<nil> stageId:<nil> winnerId:<nil>]]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{
				"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 2) + `}`),
				"SaveSetProgress":  startggtest.JSON(`{}`),
			})
			request(t, "POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"progress":true,"games":`+tt.games+`}`, http.StatusOK, nil)
			if len(fake.Calls("ReportSet")) != 0 {
				t.Error("finished the set")
			}
			vars := fake.Calls("SaveSetProgress")[0].Vars
			if vars["setId"] != float64(100) || fmt.Sprint(vars["gameData"]) != tt.want {
				t.Errorf("saved %v\nwant gameData %s", vars, tt.want)
			}
		})
	}
}

func TestSaveProgressRejects(t *testing.T) {
	open, completed := `{"set":`+setNode(100, 2)+`}`, `{"set":`+setNode(100, 3)+`}`
	tests := []struct {
		name, set, body string
		want            int
	}{
		{"with a DQ", open, `"dq":1,"games":[]`, http.StatusBadRequest},
		{"too many games", open, `"games":[{"winner":1},{"winner":2},{"winner":1},{"winner":2},{"winner":1},{"winner":2}]`, http.StatusBadRequest},
		{"a game with no winner", open, `"games":[{"winner":0}]`, http.StatusBadRequest},
		{"four wins", open, `"games":[{"winner":1},{"winner":1},{"winner":1},{"winner":1}]`, http.StatusBadRequest},
		{"a completed set", completed, `"games":[{"winner":1}]`, http.StatusConflict},
		{"negative stocks", open, `"games":[{"winner":1,"p1Stocks":-1}]`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{"GetReportableSet": startggtest.JSON(tt.set)})
			request(t, "POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"progress":true,`+tt.body+`}`, tt.want, nil)
			if n := len(fake.Calls("SaveSetProgress")); n != 0 {
				t.Errorf("saved progress %d times", n)
			}
		})
	}
}

func TestAssignStream(t *testing.T) {
	for _, streamID := range []int{1453783, 0} {
		fake := setup(t, handlers{
			"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 2) + `}`),
			"AssignStream":     startggtest.JSON(`{}`),
		})
		request(t, "POST", "/api/sets/stream", fmt.Sprintf(`{"setId":100,"entrant1":11,"entrant2":22,"streamId":%d}`, streamID), http.StatusOK, nil)
		if vars := fake.Calls("AssignStream")[0].Vars; vars["setId"] != float64(100) || vars["streamId"] != float64(streamID) {
			t.Errorf("assigned %v", vars)
		}
	}

	fake := setup(t, handlers{"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 2) + `}`)})
	request(t, "POST", "/api/sets/stream", `{"setId":100,"entrant1":11,"entrant2":99,"streamId":5}`, http.StatusConflict, nil)
	if len(fake.Calls("AssignStream")) != 0 {
		t.Error("assigned a stream to a set whose players changed")
	}
}

func TestSavedGames(t *testing.T) {
	setup(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 2) + `}`),
		// Out of order, with a game not played yet.
		"GetSetGames": startggtest.JSON(`{"set":{"games":[
			{"orderNum":2,"winnerId":11,"entrant1Score":3,"entrant2Score":0,"selections":[]},
			{"orderNum":3,"winnerId":null,"selections":[]},
			{"orderNum":1,"winnerId":22,"selections":[
				{"entrant":{"id":11},"character":{"id":1302}},
				{"entrant":{"id":22},"character":{"id":1286}}]}]}}`),
	})
	var body struct {
		Games []wire.Game `json:"games"`
	}
	request(t, "GET", "/api/sets/100/games?entrant1=11&entrant2=22", "", http.StatusOK, &body)
	if got := fmt.Sprint(body.Games); got != "[{2 Mario Fox 0 0} {1   3 0}]" {
		t.Errorf("games %s", got)
	}

	request(t, "GET", "/api/sets/100/games?entrant1=11&entrant2=99", "", http.StatusConflict, nil)
}

func TestGetSetsShowsStreams(t *testing.T) {
	onStream := strings.Replace(setNode(1, 2), `"state":2`, `"state":2,"stream":{"id":1453783,"streamName":"satellitesmash"}`, 1)
	setup(t, handlers{
		"GetReportableSets":    perEvent(startggtest.JSON(sets(onStream, setNode(2, 1))), startggtest.JSON(sets())),
		"GetTournamentStreams": startggtest.JSON(`{"tournament":{"streams":[{"id":1453783,"streamName":"satellitesmash","enabled":true},{"id":1453784,"streamName":"neturtle","enabled":false}]}}`),
	})
	got := request(t, "GET", "/api/sets", "", http.StatusOK, nil)
	for _, want := range []string{
		`"streams":[{"id":1453783,"name":"satellitesmash"}]`, // not the disabled one
		`"stream":{"id":1453783,"name":"satellitesmash"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Count(got, `"stream":`) != 1 {
		t.Errorf("only set 1 is on stream: %s", got)
	}
}
