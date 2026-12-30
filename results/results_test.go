package results

import (
	"fmt"
	"strings"
	"testing"
)

// A 4-player double-elimination bracket: A, B, C and D, seeded in that order.
var (
	entrantA = &Entrant{ID: "1", Name: "A", PlayerID: "10", Tag: "A"}
	entrantB = &Entrant{ID: "2", Name: "Team | B", PlayerID: "20", Tag: "B"}
	entrantC = &Entrant{ID: "3", Name: "C", PlayerID: "30", Tag: "C"}
	entrantD = &Entrant{ID: "4", Name: "D", PlayerID: "40", Tag: "D"}
	seeds    = []Seed{{"10", "A", 1}, {"20", "B", 2}, {"30", "C", 3}, {"40", "D", 4}}
)

// result is how a set went: the winner and the score, or nothing if unplayed.
type result struct {
	winner *Entrant
	score  string
}

// fourPlayers is the bracket with the given sets finished, by ID. Players are
// in a set once the set they come from is finished, as on start.gg.
func fourPlayers(done map[string]result) []Set {
	type link struct {
		from   string
		winner bool
	}
	layout := []struct {
		id, text string
		round    int
		slots    [2]any // a seed's entrant, or a link to a set
	}{
		{"w1", "Winners Semi-Final", 1, [2]any{entrantA, entrantD}},
		{"w2", "Winners Semi-Final", 1, [2]any{entrantB, entrantC}},
		{"wf", "Winners Final", 2, [2]any{link{"w1", true}, link{"w2", true}}},
		{"l1", "Losers Semi-Final", -1, [2]any{link{"w1", false}, link{"w2", false}}},
		{"lf", "Losers Final", -2, [2]any{link{"wf", false}, link{"l1", true}}},
		{"gf", "Grand Final", 3, [2]any{link{"wf", true}, link{"lf", true}}},
		{"gfr", "Grand Final Reset", 3, [2]any{link{"gf", true}, link{"gf", false}}},
	}
	byID := map[string]*Set{}
	var sets []*Set
	for _, l := range layout {
		s := &Set{ID: l.id, RoundText: l.text, Round: l.round, State: 1}
		for i, slot := range l.slots {
			switch slot := slot.(type) {
			case *Entrant:
				s.Slots[i] = Slot{PrereqType: "seed", Entrant: slot}
			case link:
				s.Slots[i] = Slot{PrereqType: "set", PrereqID: slot.from}
				from := byID[slot.from]
				if r, ok := done[slot.from]; ok {
					for _, other := range from.Slots {
						if (other.Entrant.ID == r.winner.ID) == slot.winner {
							s.Slots[i].Entrant = other.Entrant
						}
					}
				}
			}
		}
		if r, ok := done[l.id]; ok {
			s.State, s.Winner, s.Score = stateCompleted, r.winner.ID, r.score
		}
		byID[l.id] = s
		sets = append(sets, s)
	}
	// start.gg lists sets in call order, not the order they were played.
	out := make([]Set, len(sets))
	for i, s := range sets {
		out[len(sets)-1-i] = *s
	}
	return out
}

// summary is a standing in brief, like "A winners 3 0-0 spr-2 lost:".
func summary(s Standing) string {
	var lost []string
	for _, l := range s.LostTo {
		lost = append(lost, fmt.Sprintf("%s(%s,%s)", l.Opponent, l.Score, l.Round))
	}
	final := ""
	if s.SPRFinal {
		final = "!"
	}
	return fmt.Sprintf("%s %s %d %d-%d spr%d%s lost:%s", s.Tag, s.Status, s.Placement, s.Wins, s.Losses, s.SPR, final, strings.Join(lost, ","))
}

func TestCompute(t *testing.T) {
	stage1 := map[string]result{"w1": {entrantA, "A 2 - D 0"}}
	stage2 := map[string]result{
		"w1": {entrantA, "A 2 - D 0"}, "w2": {entrantB, "Team | B 2 - C 1"}, "l1": {entrantC, "D 0 - C 2"},
	}
	final := map[string]result{
		"w1": {entrantA, "A 2 - D 0"}, "w2": {entrantB, "Team | B 2 - C 1"}, "l1": {entrantC, "D 0 - C 2"},
		"wf": {entrantA, "A 3 - Team | B 2"}, "lf": {entrantB, "Team | B 3 - C 0"},
		"gf": {entrantB, "A 1 - Team | B 3"}, "gfr": {entrantA, "Team | B 2 - A 3"},
	}
	for _, tt := range []struct {
		name    string
		done    map[string]result
		started bool
		want    []string
	}{
		{"not started", nil, false, []string{
			"A waiting 0 0-0 spr0 lost:", "B waiting 0 0-0 spr0 lost:", "C waiting 0 0-0 spr0 lost:", "D waiting 0 0-0 spr0 lost:",
		}},
		{"one set in", stage1, true, []string{
			// A can't finish below 3rd: losing winners finals drops them to losers finals.
			"A winners 3 1-0 spr-2 lost:",
			"B winners 4 0-0 spr-2 lost:",
			"C winners 4 0-0 spr-1 lost:",
			"D losers 4 0-1 spr0 lost:A(0-2,Winners Semi-Final)",
		}},
		{"losers semis done", stage2, true, []string{
			"A winners 3 1-0 spr-2 lost:",
			"B winners 3 1-0 spr-1 lost:",
			"C losers 3 1-1 spr0 lost:B(1-2,Winners Semi-Final)",
			"D out 4 0-2 spr0! lost:A(0-2,Winners Semi-Final),C(0-2,Losers Semi-Final)",
		}},
		{"finished after a reset", final, true, []string{
			"A champion 1 3-1 spr0! lost:B(1-3,Grand Final)",
			"B out 2 3-2 spr0! lost:A(2-3,Winners Final),A(2-3,Grand Final Reset)",
			"C out 3 1-2 spr0! lost:B(1-2,Winners Semi-Final),B(0-3,Losers Final)",
			"D out 4 0-2 spr0! lost:A(0-2,Winners Semi-Final),C(0-2,Losers Semi-Final)",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Compute(fourPlayers(tt.done), seeds, tt.started)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d standings, want %d", len(got), len(tt.want))
			}
			for i, s := range got {
				if summary(s) != tt.want[i] {
					t.Errorf("%d: got  %s\n   want %s", i+1, summary(s), tt.want[i])
				}
			}
		})
	}
}

// A DQ counts towards being knocked out, but not towards the set record.
func TestComputeDQ(t *testing.T) {
	done := map[string]result{
		"w1": {entrantA, "A 2 - D 0"}, "w2": {entrantB, "Team | B 2 - C 1"}, "l1": {entrantC, "DQ"},
	}
	for _, s := range Compute(fourPlayers(done), seeds, true) {
		switch s.Tag {
		case "D":
			if got := summary(s); got != "D out 4 0-1 spr0! lost:A(0-2,Winners Semi-Final),C(DQ,Losers Semi-Final)" || !s.LostTo[1].DQ {
				t.Errorf("D: %s", got)
			}
		case "C":
			if s.Wins != 0 || s.Losses != 1 {
				t.Errorf("C's record = %d-%d; a DQ win doesn't count", s.Wins, s.Losses)
			}
		}
	}
}

// Seed performance is counted in groups of tied placements.
func TestSPR(t *testing.T) {
	// A 9th seed who finishes 5th has done two groups better: 9th → 7th → 5th.
	sets := fourPlayers(nil)
	got := Compute(sets, []Seed{{"10", "A", 9}}, false)
	if got[0].SPR != 0 {
		t.Errorf("SPR before the bracket starts = %d", got[0].SPR)
	}
	if tier(9)-tier(5) != 2 || tier(6)-tier(5) != 0 {
		t.Errorf("9th seed finishing 5th: %d; 6th seed finishing 5th: %d", tier(9)-tier(5), tier(6)-tier(5))
	}
}

func TestLoserScore(t *testing.T) {
	set := Set{Slots: [2]Slot{{Entrant: &Entrant{Name: "A - B"}}, {Entrant: &Entrant{Name: "C 2"}}}}
	for _, tt := range []struct {
		score string
		side  int
		want  string
	}{
		{"A - B 3 - C 2 1", 1, "1-3"}, // tags with " - " and numbers in them
		{"A - B 0 - C 2 2", 0, "0-2"},
		{"DQ", 0, "DQ"},
		{"something else", 0, "something else"},
		{"A - B x - C 2 1", 0, "A - B x - C 2 1"}, // a score that isn't a number
		{"A - B 3 - C 2 y", 0, "A - B 3 - C 2 y"},
		{"Z 3 - C 2 1", 0, "Z 3 - C 2 1"}, // not the first player's name
		{"3 - C 2 1", 0, "3 - C 2 1"},

	} {
		set.Score = tt.score
		if got := loserScore(set, tt.side); got != tt.want {
			t.Errorf("loserScore(%q, %d) = %q, want %q", tt.score, tt.side, got, tt.want)
		}
	}
}

// Regression: losing grand finals and its reset listed them in start.gg's
// order, which puts the reset first.
func TestLossesListGrandFinalsBeforeItsReset(t *testing.T) {
	done := map[string]result{
		"w1": {entrantA, "A 2 - D 0"}, "w2": {entrantB, "Team | B 2 - C 1"}, "l1": {entrantC, "D 0 - C 2"},
		"wf": {entrantA, "A 3 - Team | B 2"}, "lf": {entrantB, "Team | B 3 - C 0"},
		"gf": {entrantB, "A 1 - Team | B 3"}, "gfr": {entrantB, "Team | B 3 - A 2"},
	}
	for _, s := range Compute(fourPlayers(done), seeds, true) {
		if s.Tag == "A" {
			if got, want := summary(s), "A out 2 2-2 spr-1! lost:B(1-3,Grand Final),B(2-3,Grand Final Reset)"; got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		}
	}
}

// A player without a seed has no seed performance to speak of.
func TestSPRWithoutASeed(t *testing.T) {
	done := map[string]result{"w1": {entrantA, "A 2 - D 0"}}
	for _, s := range Compute(fourPlayers(done), seeds[:3], true) {
		if s.Tag == "D" && (s.Seed != 0 || s.SPR != 0 || s.SPRFinal) {
			t.Errorf("D, unseeded: %s", summary(s))
		}
	}
}
