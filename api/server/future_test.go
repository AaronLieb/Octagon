package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg/startggtest"
	"github.com/AaronLieb/octagon/tournament"
)

// waitingSet is set id, Alice against the winner of set 1, which is Carl vs Dan.
func waitingSet(id int) string {
	return fmt.Sprintf(`{"id":%d,"round":2,"state":1,"slots":[
		{"entrant":{"id":11,"participants":[{"player":{"id":1,"gamerTag":"Alice"}}]}},
		{"prereqType":"set","prereqId":"1","entrant":null}]}`, id)
}

const carlVsDan = `{"id":1,"round":1,"state":2,"slots":[
	{"entrant":{"id":33,"participants":[{"player":{"id":3,"gamerTag":"Carl"}}]}},
	{"entrant":{"id":44,"participants":[{"player":{"id":4,"gamerTag":"Dan"}}]}}]}`

func TestPlanStreamThenApply(t *testing.T) {
	streams := startggtest.JSON(`{"tournament":{"streams":[{"id":5,"streamName":"satellitesmash","enabled":true}]}}`)
	fake := setup(t, handlers{
		"GetReportableSet":     startggtest.JSON(`{"set":` + waitingSet(9) + `}`),
		"GetTournamentStreams": streams,
		"AssignStream":         startggtest.Error(errors.New("set has no entrants")),
	})
	// setup gives each step a new HOME: keep the first, where the plan is saved.
	home := os.Getenv("HOME")
	var planned futureStreamResponse
	request(t, "POST", "/api/sets/stream/future", `{"setId":9,"streamId":5}`, http.StatusOK, &planned)
	if !planned.Planned || planned.Message != "It goes on satellitesmash once both players are in" {
		t.Errorf("answered %+v", planned)
	}
	if calls := fake.Calls("AssignStream"); len(calls) != 1 || calls[0].Vars["setId"] != float64(9) || calls[0].Vars["streamId"] != float64(5) {
		t.Errorf("assigned %+v", calls)
	}

	// The stream page shows it as planned while it waits, and asks start.gg nothing more.
	setup(t, handlers{
		"GetReportableSets":    perEvent(startggtest.JSON(sets(carlVsDan, waitingSet(9))), startggtest.JSON(sets())),
		"GetTournamentStreams": streams,
		"GetStreamQueue":       startggtest.JSON(`{"tournament":{"streamQueue":[]}}`),
		"GetSetGames":          gamesSaved(),
	})
	t.Setenv("HOME", home)
	var page wire.StreamResponse
	request(t, "GET", "/api/stream?stream=5", "", http.StatusOK, &page)
	want := `[{ID:9 Round:WR2 IsRedemption:false Event:ultimate-singles SideBracket: Pool: Slots:[{Player:{Name:Alice ID:1} Source:} {Player:<nil> Source:Winner of Carl vs Dan}] Stream:{ID:5 Name:satellitesmash Twitch:false} Planned:true}]`
	if got := futureString(page.Future); got != want {
		t.Errorf("future\n got %s\nwant %s", got, want)
	}

	// Once Carl wins, the next poll puts it on the stream.
	carlIn := strings.Replace(waitingSet(9), `{"prereqType":"set","prereqId":"1","entrant":null}`, `{"entrant":{"id":33,"participants":[{"player":{"id":3,"gamerTag":"Carl"}}]}}`, 1)
	fake = setup(t, handlers{
		"GetReportableSets":    perEvent(startggtest.JSON(sets(carlIn)), startggtest.JSON(sets())),
		"GetTournamentStreams": streams,
		"GetStreamQueue":       startggtest.JSON(`{"tournament":{"streamQueue":[]}}`),
		"AssignStream":         startggtest.JSON(`{}`),
		"GetSetGames":          gamesSaved(),
	})
	t.Setenv("HOME", home)
	page = wire.StreamResponse{}
	request(t, "GET", "/api/stream?stream=5", "", http.StatusOK, &page)
	if calls := fake.Calls("AssignStream"); len(calls) != 1 || calls[0].Vars["setId"] != float64(9) || calls[0].Vars["streamId"] != float64(5) {
		t.Errorf("assigned %+v", calls)
	}
	if page.Current == nil || page.Current.ID != 9 || len(page.Future) != 0 {
		t.Errorf("current %+v, future %+v: want set 9 on stream", page.Current, page.Future)
	}

	// And it is done: no plan is left to apply.
	fake = setup(t, handlers{
		"GetReportableSets":    perEvent(startggtest.JSON(sets(carlIn)), startggtest.JSON(sets())),
		"GetTournamentStreams": streams,
		"AssignStream":         startggtest.JSON(`{}`),
	})
	t.Setenv("HOME", home)
	request(t, "GET", "/api/sets", "", http.StatusOK, nil)
	if n := len(fake.Calls("AssignStream")); n != 0 {
		t.Errorf("assigned %d more times", n)
	}
}

func futureString(sets []wire.FutureSet) string {
	var out []string
	for _, s := range sets {
		line := fmt.Sprintf("%+v", s)
		for _, slot := range s.Slots {
			if slot.Player != nil {
				line = strings.Replace(line, fmt.Sprintf("%p", slot.Player), fmt.Sprintf("%+v", *slot.Player), 1)
			}
		}
		if s.Stream != nil {
			line = strings.Replace(line, fmt.Sprintf("%p", s.Stream), fmt.Sprintf("%+v", *s.Stream), 1)
		}
		out = append(out, line)
	}
	return "[" + strings.Join(out, " ") + "]"
}

func TestPlanStreamAssignsWhenStartGGTakesIt(t *testing.T) {
	fake := setup(t, handlers{
		"GetReportableSet":     startggtest.JSON(`{"set":` + waitingSet(9) + `}`),
		"GetTournamentStreams": startggtest.JSON(`{"tournament":{"streams":[{"id":5,"streamName":"satellitesmash","enabled":true}]}}`),
		"AssignStream":         startggtest.JSON(`{}`),
	})
	var got futureStreamResponse
	request(t, "POST", "/api/sets/stream/future", `{"setId":9,"streamId":5}`, http.StatusOK, &got)
	if got.Planned || got.Message != "Stream changed" || len(fake.Calls("AssignStream")) != 1 {
		t.Errorf("answered %+v after %d assignments", got, len(fake.Calls("AssignStream")))
	}
}

func TestPlanStreamRejects(t *testing.T) {
	tests := []struct {
		name, set, body string
		want            int
	}{
		{"an unknown stream", waitingSet(9), `{"setId":9,"streamId":6}`, http.StatusBadRequest},
		{"no set", waitingSet(9), `{"streamId":5}`, http.StatusBadRequest},
		{"a reported set", strings.Replace(carlVsDan, `"state":2`, `"state":3`, 1), `{"setId":1,"streamId":5}`, http.StatusConflict},
		{"a set that's gone", `null`, `{"setId":9,"streamId":5}`, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := setup(t, handlers{
				"GetReportableSet":     startggtest.JSON(`{"set":` + tt.set + `}`),
				"GetTournamentStreams": startggtest.JSON(`{"tournament":{"streams":[{"id":5,"streamName":"satellitesmash","enabled":true}]}}`),
				"AssignStream":         startggtest.JSON(`{}`),
			})
			request(t, "POST", "/api/sets/stream/future", tt.body, tt.want, nil)
			if n := len(fake.Calls("AssignStream")); n != 0 {
				t.Errorf("assigned %d times", n)
			}
		})
	}
}

func TestFailedStreamPlansWaitBeforeRetrying(t *testing.T) {
	carlIn := strings.Replace(waitingSet(9), `{"prereqType":"set","prereqId":"1","entrant":null}`, `{"entrant":{"id":33,"participants":[{"player":{"id":3,"gamerTag":"Carl"}}]}}`, 1)
	fake := setup(t, handlers{
		"GetReportableSets": perEvent(startggtest.JSON(sets(carlIn)), startggtest.JSON(sets())),
		"AssignStream":      startggtest.Error(errors.New("start.gg is down")),
	})
	if err := config.WriteJSON("stream-plans.json", map[string][]tournament.StreamPlan{
		"tournament/octagon-136": {{SetID: 9, Stream: tournament.Stream{ID: 5, Name: "satellitesmash"}}},
	}); err != nil {
		t.Fatal(err)
	}
	r := New()
	serve(t, r, "GET", "/api/sets", "", http.StatusOK, nil)
	serve(t, r, "GET", "/api/sets", "", http.StatusOK, nil)
	if n := len(fake.Calls("AssignStream")); n != 1 {
		t.Errorf("asked start.gg %d times, want once until %s has passed", n, planRetry)
	}
}
