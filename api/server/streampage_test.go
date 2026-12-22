package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// onStream is a set node on a stream.
func onStream(id, state, stream int) string {
	return strings.Replace(setNode(id, state), fmt.Sprintf(`"state":%d`, state), fmt.Sprintf(`"state":%d,"stream":{"id":%d,"streamName":"s%d"}`, state, stream, stream), 1)
}

// gamesSaved answers GetSetGames with games won by entrant 11 (1) or 22 (2).
func gamesSaved(winners ...int) startggtest.Handler {
	var games []string
	for i, w := range winners {
		games = append(games, fmt.Sprintf(`{"orderNum":%d,"winnerId":%d,"entrant1Score":%d,"entrant2Score":%d,"selections":[]}`, i+1, 11*w, 2-w, w-1))
	}
	return startggtest.JSON(`{"set":{"games":[` + strings.Join(games, ",") + `]}}`)
}

func streamFake(t *testing.T, h handlers) *startggtest.Fake {
	t.Helper()
	all := handlers{
		"GetReportableSets": perEvent(startggtest.JSON(sets(
			onStream(2, 1, 5), onStream(3, 1, 5), onStream(1, 2, 5), onStream(4, 1, 6), setNode(6, 1), onStream(7, 3, 5),
		)), startggtest.JSON(sets())),
		"GetTournamentStreams": startggtest.JSON(`{"tournament":{"streams":[
			{"id":5,"streamName":"satellitesmash","streamSource":"TWITCH","enabled":true},
			{"id":6,"streamName":"neturtle","streamSource":"TWITCH","enabled":true}]}}`),
		"GetStreamQueue": startggtest.JSON(`{"tournament":{"streamQueue":[
			{"stream":{"id":5},"sets":[{"id":1},{"id":3},{"id":2}]},
			{"stream":{"id":6},"sets":[{"id":4}]}]}}`),
		"GetSetGames": gamesSaved(1, 2),
	}
	for k, v := range h {
		all[k] = v
	}
	return setup(t, all)
}

func ids(sets []setResponse) string {
	var out []string
	for _, s := range sets {
		out = append(out, fmt.Sprint(s.ID))
	}
	return strings.Join(out, " ")
}

func TestStreamPage(t *testing.T) {
	fake := streamFake(t, nil)
	r := New()

	var got streamResponse
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.StreamID != 5 || got.Current == nil || got.Current.ID != 1 || got.Watcher != nil {
		t.Fatalf("stream %d, current %+v, watcher %+v; want set 1, in progress on 5, and no watcher", got.StreamID, got.Current, got.Watcher)
	}
	if fmt.Sprint(got.Games) != "[{1   1 0} {2   0 1}]" {
		t.Errorf("games %v, want the ones saved on set 1, with stocks", got.Games)
	}
	if q := ids(got.Queue); q != "3 2" {
		t.Errorf("queue %s, want start.gg's order", q)
	}
	if s := ids(got.Sets); s != "4 6" {
		t.Errorf("other sets %s, want the ones not finished and not on this stream", s)
	}
	if len(got.Streams) != 2 || !got.Streams[0].Twitch {
		t.Errorf("streams %+v", got.Streams)
	}

	// The watcher shows, and a swap of the set on stream.
	serve(t, r, "POST", "/api/stream/watchers", `{"streamId":5,"setId":1,"playing":true,"stocks":[3,3],"characters":["Palutena",""]}`, http.StatusOK, nil)
	serve(t, r, "POST", "/api/stream/watchers/swap", `{"setId":1,"swapped":true}`, http.StatusOK, nil)
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.Watcher == nil || !got.Watcher.Playing || !got.Swapped || got.Watcher.Characters != [2]string{"Palutena", ""} {
		t.Errorf("watcher %+v, swapped %v", got.Watcher, got.Swapped)
	}
	if n := len(fake.Calls("GetSetGames")); n != 1 {
		t.Errorf("read the games %d times in a row, want them kept", n)
	}

	// Without a stream asked for, the first.
	serve(t, r, "GET", "/api/stream", "", http.StatusOK, &got)
	if got.StreamID != 5 {
		t.Errorf("stream %d, want the first", got.StreamID)
	}
	serve(t, r, "GET", "/api/stream?stream=6", "", http.StatusOK, &got)
	if got.StreamID != 6 || got.Current == nil || got.Current.ID != 4 || len(got.Queue) != 0 || len(got.Games) != 0 {
		t.Errorf("stream 6: %+v", got)
	}
}

func TestStreamPageWithoutStreams(t *testing.T) {
	setup(t, handlers{
		"GetReportableSets":    perEvent(startggtest.JSON(sets(setNode(1, 1))), startggtest.JSON(sets())),
		"GetTournamentStreams": startggtest.JSON(`{"tournament":{"streams":[]}}`),
	})
	body := request(t, "GET", "/api/stream", "", http.StatusOK, nil)
	for _, want := range []string{`"streams":[]`, `"streamId":0`, `"current":null`, `"queue":[]`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
}

func TestFinishSet(t *testing.T) {
	tests := []struct {
		name    string
		state   int
		winners []int
		want    int
	}{
		{"a best of 3, won", 2, []int{1, 2, 1}, http.StatusOK},
		{"not won yet", 2, []int{1}, http.StatusConflict},
		{"tied", 2, []int{1, 2}, http.StatusConflict},
		{"already reported", 3, []int{1, 1}, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{
				"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, tt.state) + `}`),
				"GetSetGames":      gamesSaved(tt.winners...),
				"ReportSet":        startggtest.JSON(`{}`),
			})
			request(t, "POST", "/api/stream/finish", `{"setId":100,"entrant1":11,"entrant2":22}`, tt.want, nil)
			calls := fake.Calls("ReportSet")
			if (len(calls) == 1) != (tt.want == http.StatusOK) {
				t.Fatalf("reported %d times", len(calls))
			}
			if len(calls) == 1 {
				vars := calls[0].Vars
				if vars["winnerId"] != float64(11) || !strings.Contains(fmt.Sprint(vars["gameData"]), "entrant1Score:1 entrant2Score:0 gameNum:3") {
					t.Errorf("reported %v", vars)
				}
			}
		})
	}
	fake := setup(t, handlers{"GetReportableSet": startggtest.JSON(`{"set":` + setNode(100, 2) + `}`)})
	request(t, "POST", "/api/stream/finish", `{"setId":100,"entrant1":11,"entrant2":99}`, http.StatusConflict, nil)
	if len(fake.Calls("ReportSet")) != 0 {
		t.Error("finished a set whose players changed")
	}
}
