package tournament

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

const (
	alice = `{"entrant":{"id":11,"participants":[{"player":{"id":1,"gamerTag":"Alice"}}]}}`
	bob   = `{"entrant":{"id":22,"participants":[{"player":{"id":2,"gamerTag":"Bob"}}]}}`
	carl  = `{"entrant":{"id":33,"participants":[{"player":{"id":3,"gamerTag":"Carl"}}]}}`
	empty = `{"entrant":null}`
)

func node(id any, round, state int, slots ...string) string {
	idJSON := fmt.Sprint(id)
	if s, ok := id.(string); ok {
		idJSON = `"` + s + `"`
	}
	return fmt.Sprintf(`{"id":%s,"round":%d,"state":%d,"slots":[%s]}`, idJSON, round, state, strings.Join(slots, ","))
}

func from(set int, slot string) string {
	return fmt.Sprintf(`{"prereqType":"set","prereqId":"%d",%s`, set, slot[1:])
}

func TestFetchEventSetsFutureSets(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"GetReportableSets": startggtest.JSON(setsPage(1,
		node(1, 1, StateInProgress, alice, bob),
		node(2, 1, StateCompleted, carl, `{"entrant":{"id":44,"participants":[{"player":{"id":4,"gamerTag":"Dan"}}]}}`),
		node(3, 2, StateNotStarted, from(1, empty), from(2, carl)),
		node(4, -1, StateNotStarted, from(1, empty), `{"prereqType":"seed","prereqId":"9","entrant":null}`),
		node(5, 3, StateNotStarted, from(3, empty), from(6, empty)),
		node(6, 2, StateNotStarted, from(7, empty), carl),
		node(7, 1, StateNotStarted, from(98, empty), carl),
		node("preview_1_3_1", 3, StateNotStarted, from(3, empty), from(6, empty)),
	))})

	sets, err := FetchEventSets(context.Background(), "tournament/octagon-1/event/ultimate-singles", false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int][2]FutureSlot{}
	for _, f := range sets.Future {
		if f.Event != "ultimate-singles" || f.IsRedemption {
			t.Errorf("set %d: event %q, redemption %v", f.ID, f.Event, f.IsRedemption)
		}
		got[f.ID] = f.Slots
	}
	want := map[int][2]FutureSlot{
		3: {{Source: "Winner of Alice vs Bob"}, {Player: Player{"Carl", 3}}},
		4: {{Source: "Loser of Alice vs Bob"}, {Source: "To be decided"}},
		5: {{Source: "Winner of WR2 (Carl)"}, {Source: "Winner of WR2 (Carl)"}},
		6: {{Source: "Winner of WR1 (Carl)"}, {Player: Player{"Carl", 3}}},
		7: {{Source: "To be decided"}, {Player: Player{"Carl", 3}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("future sets\n got %+v\nwant %+v", got, want)
	}
}

const tourney = "tournament/octagon-1"

var mainStream = Stream{ID: 7, Name: "main"}

func plans(t *testing.T) []StreamPlan {
	t.Helper()
	p, err := StreamPlans(tourney)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlanStream(t *testing.T) {
	future := node(3, 2, StateNotStarted, from(1, empty), carl)
	onStream := `{"id":3,"round":2,"state":1,"stream":{"id":7,"streamName":"main"},"slots":[` + empty + `,` + carl + `]}`
	refused := errors.New("set has no entrants")
	tests := []struct {
		name, set   string
		assign      startggtest.Handler
		stream      Stream
		before      []StreamPlan
		wantPlanned bool
		wantErr     error
		wantAssign  []any // streamIds sent
		wantPlans   []StreamPlan
	}{
		{name: "start.gg takes it", set: future, assign: startggtest.JSON(`{}`), stream: mainStream, wantAssign: []any{float64(7)}},
		{name: "start.gg refuses: planned", set: future, assign: startggtest.Error(refused), stream: mainStream,
			wantPlanned: true, wantAssign: []any{float64(7)}, wantPlans: []StreamPlan{{3, mainStream}}},
		{name: "moved to another stream", set: future, assign: startggtest.Error(refused), stream: Stream{ID: 8, Name: "side"},
			before: []StreamPlan{{3, mainStream}, {4, mainStream}}, wantPlanned: true, wantAssign: []any{float64(8)},
			wantPlans: []StreamPlan{{4, mainStream}, {3, Stream{ID: 8, Name: "side"}}}},
		{name: "taken off while planned", set: future, before: []StreamPlan{{3, mainStream}}},
		{name: "taken off start.gg's stream", set: onStream, assign: startggtest.JSON(`{}`), wantAssign: []any{float64(0)}},
		{name: "reported", set: node(3, 2, StateCompleted, alice, carl), stream: mainStream, wantErr: ErrSetFinished,
			before: []StreamPlan{{3, mainStream}}, wantPlans: []StreamPlan{{3, mainStream}}},
		{name: "gone", set: `null`, stream: mainStream, wantErr: ErrSetNotFound},
		{name: "both players in and refused", set: node(3, 2, StateNotStarted, alice, carl), assign: startggtest.Error(refused), stream: mainStream,
			wantErr: refused, wantAssign: []any{float64(7)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			if tt.before != nil {
				if err := config.WriteJSON(streamPlansFile, map[string][]StreamPlan{tourney: tt.before}); err != nil {
					t.Fatal(err)
				}
			}
			h := map[string]startggtest.Handler{"GetReportableSet": startggtest.JSON(`{"set":` + tt.set + `}`)}
			if tt.assign != nil {
				h["AssignStream"] = tt.assign
			}
			fake := startggtest.Install(t, h)

			planned, err := PlanStream(context.Background(), tourney, 3, tt.stream)
			if planned != tt.wantPlanned || !errors.Is(err, tt.wantErr) {
				t.Errorf("planned %v, err %v; want %v, %v", planned, err, tt.wantPlanned, tt.wantErr)
			}
			var sent []any
			for _, c := range fake.Calls("AssignStream") {
				if c.Vars["setId"] != float64(3) {
					t.Errorf("assigned set %v", c.Vars["setId"])
				}
				sent = append(sent, c.Vars["streamId"])
			}
			if !reflect.DeepEqual(sent, tt.wantAssign) {
				t.Errorf("assigned streams %v, want %v", sent, tt.wantAssign)
			}
			if got := plans(t); !reflect.DeepEqual(got, tt.wantPlans) {
				t.Errorf("plans %+v, want %+v", got, tt.wantPlans)
			}
		})
	}
}

func TestPlanStreamKeepsAnUnreadableFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := config.GetConfigPath() + streamPlansFile
	if err := os.MkdirAll(config.GetConfigPath(), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetReportableSet": startggtest.JSON(`{"set":` + node(3, 2, StateNotStarted, from(1, empty), carl) + `}`),
		"AssignStream":     startggtest.Error(errors.New("no")),
	})
	if _, err := PlanStream(context.Background(), tourney, 3, mainStream); err == nil {
		t.Error("planned over an unreadable file")
	}
	if data, _ := os.ReadFile(path); string(data) != "{oops" {
		t.Errorf("file is now %s", data)
	}
}

func TestApplyStreamPlans(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	side := Stream{ID: 8, Name: "side"}
	other := "tournament/octagon-2"
	if err := config.WriteJSON(streamPlansFile, map[string][]StreamPlan{
		tourney: {{1, mainStream}, {2, mainStream}, {3, side}, {4, mainStream}, {5, mainStream}},
		other:   {{1, side}},
	}); err != nil {
		t.Fatal(err)
	}
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"AssignStream": func(vars map[string]any) (string, error) {
			if vars["setId"] == float64(5) {
				return "", errors.New("start.gg is down")
			}
			return `{}`, nil
		},
	})
	sets := []Set{
		{ID: 1, State: StateNotStarted},                     // players in: goes on
		{ID: 2, State: StateCompleted},                      // finished: forgotten
		{ID: 3, State: StateInProgress, Stream: mainStream}, // put on a stream since: forgotten
		{ID: 5, State: StateNotStarted},                     // start.gg fails: kept
		// 4 still waits on a player: kept
	}
	applied, err := ApplyStreamPlans(context.Background(), tourney, sets)
	if err == nil {
		t.Error("no error for set 5")
	}
	if want := []StreamPlan{{1, mainStream}}; !reflect.DeepEqual(applied, want) {
		t.Errorf("applied %+v, want %+v", applied, want)
	}
	var sent []string
	for _, c := range fake.Calls("AssignStream") {
		sent = append(sent, fmt.Sprint(c.Vars["setId"], "→", c.Vars["streamId"]))
	}
	if got := fmt.Sprint(sent); got != "[1→7 5→7]" {
		t.Errorf("assigned %s", got)
	}
	if got, want := plans(t), []StreamPlan{{4, mainStream}, {5, mainStream}}; !reflect.DeepEqual(got, want) {
		t.Errorf("plans left %+v, want %+v", got, want)
	}
	if got, _ := StreamPlans(other); !reflect.DeepEqual(got, []StreamPlan{{1, side}}) {
		t.Errorf("another tournament's plans changed: %+v", got)
	}
}
