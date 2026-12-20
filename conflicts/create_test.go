package conflicts

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg"
)

// set is a set between two players, by ID, like set(1, 2, 3, "2-0").
func set(a, b, state int, score string) startgg.EventSet {
	slot := `{"entrant":{"participants":[{"player":{"id":%d,"gamerTag":"P%d"}}]}}`
	var s startgg.EventSet
	data := fmt.Sprintf(`{"state":%d,"displayScore":%q,"slots":[`+slot+`,`+slot+`]}`, state, score, a, a, b, b)
	if err := json.Unmarshal([]byte(data), &s); err != nil {
		panic(err)
	}
	return s
}

// played is a finished set.
func played(a, b int) startgg.EventSet { return set(a, b, stateCompleted, "2-0") }

// summary lists the conflicts like "P1-P2 (Octagon #191)".
func summary(cons []Conflict) string {
	var out []string
	for _, c := range cons {
		out = append(out, fmt.Sprintf("%s-%s (%s)", c.Players[0].Name, c.Players[1].Name, strings.TrimPrefix(c.Reason, "recently played in ")))
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func TestMatchupConflicts(t *testing.T) {
	for _, tt := range []struct {
		name string
		past [][]startgg.EventSet // newest first
		want string
	}{
		{"played last time", [][]startgg.EventSet{{played(1, 2)}}, "P1-P2 (#191)"},
		{"played, then both there without playing", [][]startgg.EventSet{
			{played(1, 3), played(2, 4)}, // #191: both there, didn't meet
			{played(1, 2)},               // #190
		}, "P1-P3 (#191), P2-P4 (#191)"},
		{"played, then only one of them there", [][]startgg.EventSet{
			{played(1, 3)}, // #191: P2 wasn't there
			{played(1, 2)}, // #190
		}, "P1-P2 (#190), P1-P3 (#191)"},
		{"played, missed, then three weeks back", [][]startgg.EventSet{
			{played(1, 3)},
			{played(2, 3)},
			{played(1, 2)}, // #189: neither later bracket had both
		}, "P1-P2 (#189), P1-P3 (#191), P2-P3 (#190)"},
		{"played twice: once", [][]startgg.EventSet{{played(1, 2), played(2, 1)}, {played(1, 2)}}, "P1-P2 (#191)"},
		{"a DQ isn't playing, or being there", [][]startgg.EventSet{
			{set(1, 2, stateCompleted, "DQ"), played(1, 3)},
			{played(1, 2)},
		}, "P1-P2 (#190), P1-P3 (#191)"},
		{"a set being played counts", [][]startgg.EventSet{{set(1, 2, stateInProgress, "")}}, "P1-P2 (#191)"},
		{"a set not started doesn't", [][]startgg.EventSet{{set(1, 2, 1, "")}, {played(1, 2)}}, "P1-P2 (#190)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var past []PastBracket
			for i, sets := range tt.past {
				past = append(past, PastBracket{Name: fmt.Sprintf("#%d", 191-i), Sets: sets})
			}
			if got := summary(MatchupConflicts(past)); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}
