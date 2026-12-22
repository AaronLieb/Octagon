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

func streamFake(t *testing.T) {
	t.Helper()
	setup(t, handlers{
		"GetReportableSets": perEvent(startggtest.JSON(sets(
			onStream(2, 1, 5), onStream(3, 1, 5), onStream(1, 2, 5), onStream(4, 1, 6), setNode(6, 1), onStream(7, 3, 5),
		)), startggtest.JSON(sets())),
		"GetTournamentStreams": startggtest.JSON(`{"tournament":{"streams":[
			{"id":5,"streamName":"satellitesmash","streamSource":"TWITCH","enabled":true},
			{"id":6,"streamName":"neturtle","streamSource":"TWITCH","enabled":true}]}}`),
		"GetStreamQueue": startggtest.JSON(`{"tournament":{"streamQueue":[
			{"stream":{"id":5},"sets":[{"id":1},{"id":3},{"id":2}]},
			{"stream":{"id":6},"sets":[{"id":4}]}]}}`),
	})
}

func ids(sets []streamSet) string {
	var out []string
	for _, s := range sets {
		out = append(out, fmt.Sprintf("%d(Bo%d)", s.ID, s.BestOf))
	}
	return strings.Join(out, " ")
}

func TestStreamPage(t *testing.T) {
	streamFake(t)
	r := New()

	var got streamResponse
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.StreamID != 5 || got.Current == nil || got.Current.ID != 1 || got.Watcher != nil {
		t.Fatalf("stream %d, current %+v, watcher %+v; want set 1, in progress on 5, and no watcher", got.StreamID, got.Current, got.Watcher)
	}
	if q := ids(got.Queue); q != "3(Bo5) 2(Bo5)" {
		t.Errorf("queue %s, want start.gg's order, best of 5", q)
	}
	if s := ids(got.Sets); s != "4(Bo5) 6(Bo5)" {
		t.Errorf("other sets %s, want the ones not finished and not on this stream", s)
	}
	if len(got.Streams) != 2 || !got.Streams[0].Twitch {
		t.Errorf("streams %+v", got.Streams)
	}

	// A TO makes set 3 a best of 3: it lasts, and the watcher is told.
	serve(t, r, "POST", "/api/stream/bestof", `{"setId":3,"bestOf":3}`, http.StatusOK, nil)
	serve(t, New(), "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if q := ids(got.Queue); q != "3(Bo3) 2(Bo5)" {
		t.Errorf("queue %s after making set 3 a best of 3", q)
	}
	var answer watcherAnswer
	serve(t, r, "POST", "/api/stream/watchers", `{"streamId":5,"setId":3}`, http.StatusOK, &answer)
	if answer.BestOf != 3 {
		t.Errorf("the watcher was told best of %d", answer.BestOf)
	}
	serve(t, r, "POST", "/api/stream/bestof", `{"setId":3,"bestOf":4}`, http.StatusBadRequest, nil)

	// The watcher shows, and a swap of the set on stream.
	serve(t, r, "POST", "/api/stream/watchers", `{"streamId":5,"setId":1,"playing":true,"stocks":[3,3]}`, http.StatusOK, nil)
	serve(t, r, "POST", "/api/stream/watchers/swap", `{"setId":1,"swapped":true}`, http.StatusOK, nil)
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &got)
	if got.Watcher == nil || !got.Watcher.Playing || !got.Swapped {
		t.Errorf("watcher %+v, swapped %v", got.Watcher, got.Swapped)
	}

	// Without a stream asked for, the first.
	serve(t, r, "GET", "/api/stream", "", http.StatusOK, &got)
	if got.StreamID != 5 {
		t.Errorf("stream %d, want the first", got.StreamID)
	}
	serve(t, r, "GET", "/api/stream?stream=6", "", http.StatusOK, &got)
	if got.StreamID != 6 || got.Current == nil || got.Current.ID != 4 || len(got.Queue) != 0 {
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
