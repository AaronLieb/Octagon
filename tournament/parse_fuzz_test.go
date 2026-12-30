package tournament

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg"
)

// FuzzParseScores checks that a score start.gg writes for two tags, in
// either order and with sponsor prefixes, is read back to the right players.
// Tags are anything start.gg allows that makes the score unambiguous: no
// " - " and not ending in a space and a number.
func FuzzParseScores(f *testing.F) {
	for _, tt := range []struct {
		a, b, sponsor string
		x, y          int
		swapped       bool
	}{
		{"JDV", "Cid", "TS", 3, 0, false},
		{"JDV", "Cid", "TS", 3, 0, true},
		{"1", "2", "", 3, 2, false},
		{"Bob", "TBob", "", 2, 1, true},
		{"TBob", "Bob", "", 1, 2, true},
		{"A | B", "C", "EC | TRC", 0, 2, true},
	} {
		f.Add(tt.a, tt.b, tt.sponsor, tt.x, tt.y, tt.swapped)
	}
	ambiguous := regexp.MustCompile(` -|- | -?\d+$|^\s|\s$|^$`)
	f.Fuzz(func(t *testing.T, a, b, sponsor string, x, y int, swapped bool) {
		if ambiguous.MatchString(a) || ambiguous.MatchString(b) || strings.ContainsAny(a+b+sponsor, "\n\r") || a == b {
			return
		}
		if sponsor != "" && (ambiguous.MatchString(sponsor) || strings.Contains(sponsor, " - ")) {
			return
		}
		name := a
		if sponsor != "" {
			name = sponsor + " | " + a
		}
		first, second := name+" "+strconv.Itoa(x), b+" "+strconv.Itoa(y)
		if swapped {
			first, second = second, first
		}
		display := first + " - " + second
		want := [2]string{strconv.Itoa(x), strconv.Itoa(y)}
		if got := parseScores(display, [2]string{a, b}); got != want {
			t.Fatalf("parseScores(%q, %q, %q) = %q, want %q", display, a, b, got, want)
		}
	})
}

// FuzzRoundLabels checks the bracket's round labels never panic on sets
// however start.gg links them, and are always a short label: a losers round
// numbered from 1.
func FuzzRoundLabels(f *testing.F) {
	f.Add([]byte{1, 0, 0, 0, 1, 0, 0, 0, 0xff, 1, 2, 0xfe, 0, 2, 1, 1})
	f.Add([]byte{0xfd, 1, 9, 9, 0xfd, 1, 8, 8, 0xfc, 0, 0, 1})
	f.Add([]byte{})
	texts := []string{"Winners Round 1", "Losers Round 1", "Grand Final", "Grand Final Reset", "Winners Quarter-Final", "Losers Final", "", "Round 2", "Final"}
	label := regexp.MustCompile(`^(GFR|GF|WF|WSF|WQF|LF|LSF|LQF|F|SF|QF|R\d+|WR-?\d+|LR[1-9]\d*)$`)
	f.Fuzz(func(t *testing.T, data []byte) {
		var nodes []startgg.ReportableSet
		// Each set is 4 bytes: its round (signed), its name and pool, and the
		// sets its two slots come from (an unlisted one if past the end).
		for i := 0; i+4 <= len(data) && len(nodes) < 40; i += 4 {
			round := int(int8(data[i])) % 8
			node := startgg.ReportableSet{
				Id: strconv.Itoa(len(nodes)), Round: round, FullRoundText: texts[int(data[i+1])%len(texts)],
			}
			node.PhaseGroup.Phase.Name = []string{"Bracket", "Pools"}[data[i+1]>>7]
			node.PhaseGroup.DisplayIdentifier = strconv.Itoa(int(data[i+1]>>6) & 1)
			for _, from := range data[i+2 : i+4] {
				slot := startgg.ReportableSetSlotsSetSlot{PrereqType: "set", PrereqId: strconv.Itoa(int(from) % 48)}
				if from&0x80 != 0 {
					slot.PrereqType = "seed"
				}
				node.Slots = append(node.Slots, slot)
			}
			nodes = append(nodes, node)
		}
		round := roundLabels(nodes)
		for _, n := range nodes {
			got := round(n)
			if !label.MatchString(got) {
				t.Fatalf("round %d %q labelled %q", n.Round, n.FullRoundText, got)
			}
		}
	})
}
