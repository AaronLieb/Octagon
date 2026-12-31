package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/tournament"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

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

func ids(sets []wire.Set) string {
	var out []string
	for _, s := range sets {
		out = append(out, fmt.Sprint(s.ID))
	}
	return strings.Join(out, " ")
}

func TestStreamPage(t *testing.T) {
	fake := streamFake(t, nil)
	r := New()

	var got wire.StreamResponse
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

	serve(t, r, "POST", "/api/stream/watchers", `{"streamId":5,"setId":1,"playing":true,"stocks":[3,3],"characters":["Palutena",""]}`, http.StatusOK, nil)
	serve(t, r, "POST", "/api/stream/watchers/swap", `{"setId":1,"swapped":true}`, http.StatusOK, nil)
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.Watcher == nil || !got.Watcher.Playing || !got.Swapped || got.Watcher.Characters != [2]string{"Palutena", ""} {
		t.Errorf("watcher %+v, swapped %v", got.Watcher, got.Swapped)
	}
	if n := len(fake.Calls("GetSetGames")); n != 1 {
		t.Errorf("read the games %d times in a row, want them kept", n)
	}

	serve(t, r, "GET", "/api/stream", "", http.StatusOK, &got)
	if got.StreamID != 5 {
		t.Errorf("stream %d, want the first", got.StreamID)
	}
	serve(t, r, "GET", "/api/stream?stream=6", "", http.StatusOK, &got)
	if got.StreamID != 6 || got.Current == nil || got.Current.ID != 4 || len(got.Queue) != 0 || len(got.Games) != 0 {
		t.Errorf("stream 6: %+v", got)
	}
}

func TestStreamPageBestOf(t *testing.T) {
	streamFake(t, handlers{"GetReportableSets": perEvent(
		startggtest.JSON(sets(onStream(1, 2, 5), onStream(3, 1, 5))),
		startggtest.JSON(sets(onStream(4, 1, 6), onStream(8, 1, 6))),
	)})
	r := New()

	var got wire.StreamResponse
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.Current == nil || got.Current.ID != 1 || got.Current.BestOf != 5 || len(got.Queue) != 1 || got.Queue[0].BestOf != 5 {
		t.Fatalf("current %+v, queue %+v; want singles sets 1 and 3 as best of 5", got.Current, got.Queue)
	}
	serve(t, r, "GET", "/api/stream?stream=6", "", http.StatusOK, &got)
	if got.Current == nil || got.Current.ID != 4 || got.Current.BestOf != 3 || len(got.Queue) != 1 || got.Queue[0].BestOf != 3 {
		t.Fatalf("current %+v, queue %+v; want redemption sets 4 and 8 as best of 3", got.Current, got.Queue)
	}

	var answer wire.WatcherAnswer
	serve(t, r, "POST", "/api/stream/watchers", `{"streamId":5,"setId":1}`, http.StatusOK, &answer)
	if answer.BestOf != 0 {
		t.Errorf("watcher told best of %d before a TO said, want 0", answer.BestOf)
	}

	var changed struct{ BestOf int }
	serve(t, r, "POST", "/api/stream/watchers/bestof", `{"setId":1,"bestOf":3}`, http.StatusOK, &changed)
	serve(t, r, "POST", "/api/stream/watchers/bestof", `{"setId":8,"bestOf":5}`, http.StatusOK, nil)
	if changed.BestOf != 3 {
		t.Errorf("answered best of %d, want 3", changed.BestOf)
	}
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.Current.BestOf != 3 || got.Queue[0].BestOf != 5 {
		t.Errorf("set 1 best of %d, set 3 best of %d; want a TO's 3, and 5 for the set they left", got.Current.BestOf, got.Queue[0].BestOf)
	}
	serve(t, r, "GET", "/api/stream?stream=6", "", http.StatusOK, &got)
	if got.Current.BestOf != 3 || got.Queue[0].BestOf != 5 {
		t.Errorf("set 4 best of %d, set 8 best of %d; want 3 for the set a TO left, and their 5", got.Current.BestOf, got.Queue[0].BestOf)
	}
	serve(t, r, "POST", "/api/stream/watchers", `{"streamId":5,"setId":1}`, http.StatusOK, &answer)
	if answer.BestOf != 3 {
		t.Errorf("watcher told best of %d, want the TO's 3", answer.BestOf)
	}

	serve(t, r, "POST", "/api/stream/watchers/bestof", `{"setId":1,"bestOf":4}`, http.StatusBadRequest, nil)
	serve(t, r, "POST", "/api/stream/watchers/bestof", `{"setId":0,"bestOf":3}`, http.StatusBadRequest, nil)
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.Current.BestOf != 3 {
		t.Errorf("set 1 best of %d after refused changes, want 3", got.Current.BestOf)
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

func TestStreamShowsTheSetThatEndedForAMinute(t *testing.T) {
	setup(t, handlers{"GetSetGames": gamesSaved(1, 2, 1, 1)})
	h := newStreamHandler(nil, newWatchers())
	now := time.Date(2026, 12, 22, 21, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	ctx := context.Background()
	playing := tournament.Set{ID: 1, Entrant1: 11, Entrant2: 22, State: tournament.StateInProgress, Player1: tournament.Player{Name: "Alice"}, Event: "redemption-bracket"}
	next := tournament.Set{ID: 3, Entrant1: 31, Entrant2: 32, State: tournament.StateReady}

	if got := h.ended(ctx, 5, &playing, true, []tournament.Set{playing, next}); got != nil {
		t.Fatalf("ended = %+v while set 1 is played", got)
	}
	// Set 1 is reported: it shows, with its games and sides, for a minute.
	now = now.Add(time.Second)
	got := h.ended(ctx, 5, &next, false, []tournament.Set{next})
	if got == nil || got.Set.ID != 1 || !got.Swapped || len(got.Games) != 4 || got.Set.BestOf != 3 || !got.Until.Equal(now.Add(streamBreak)) {
		t.Fatalf("ended = %+v, want set 1, swapped, its 4 games, a best of 3, until a minute from now", got)
	}
	now = now.Add(streamBreak - time.Second)
	if got := h.ended(ctx, 5, &next, false, []tournament.Set{next}); got == nil || got.Set.ID != 1 {
		t.Errorf("ended = %+v before the minute is up, want set 1", got)
	}
	now = now.Add(time.Second)
	if got := h.ended(ctx, 5, &next, false, []tournament.Set{next}); got != nil {
		t.Errorf("ended = %+v after the minute, want none", got)
	}
}

func TestStreamSetTakenOffDidntEnd(t *testing.T) {
	setup(t, nil)
	h := newStreamHandler(nil, newWatchers())
	ctx := context.Background()
	playing := tournament.Set{ID: 1, State: tournament.StateInProgress}
	next := tournament.Set{ID: 3, State: tournament.StateReady}
	h.ended(ctx, 5, &playing, false, []tournament.Set{playing, next})
	// Still not finished, so taken off the stream rather than reported.
	if got := h.ended(ctx, 5, &next, false, []tournament.Set{playing, next}); got != nil {
		t.Errorf("ended = %+v for a set taken off stream", got)
	}
	if got := h.ended(ctx, 5, nil, false, nil); got != nil {
		t.Errorf("ended = %+v for a set not played", got)
	}
}
