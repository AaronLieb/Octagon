package brackets

import (
	"math"
	"regexp"
	"testing"
)

// FuzzParseRound checks ParseRound never panics, and that whatever it
// accepts reads back as itself from its String.
func FuzzParseRound(f *testing.F) {
	for _, s := range []string{"WR1", "LR2", "wr3", " LR10 ", "WR0", "WR-1", "WR+3", "LR", "GF", "", "LR99999999999999999999", "WR٣"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := ParseRound(s)
		if err != nil {
			return
		}
		if r.Number < 0 {
			t.Fatalf("ParseRound(%q) = %+v, a negative round", s, r)
		}
		again, err := ParseRound(r.String())
		if err != nil || again != r {
			t.Fatalf("ParseRound(%q) = %v, which reads back as %v, %v", s, r, again, err)
		}
	})
}

// FuzzRoundFromStartGG checks start.gg's round numbers turn into rounds that
// say the same: winners for positive, losers for negative, and back.
func FuzzRoundFromStartGG(f *testing.F) {
	for _, n := range []int{1, -1, 0, 3, -7, 100} {
		f.Add(n)
	}
	f.Fuzz(func(t *testing.T, n int) {
		if n == math.MinInt {
			return // no positive round for it
		}
		r := RoundFromStartGG(n)
		if r.Losers != (n < 0) || r.Number != max(n, -n) {
			t.Fatalf("RoundFromStartGG(%d) = %+v", n, r)
		}
		if again, err := ParseRound(r.String()); err != nil || again != r {
			t.Fatalf("RoundFromStartGG(%d) = %v, which reads back as %v, %v", n, r, again, err)
		}
	})
}

// labelPattern is every label RoundLabel can give.
var labelPattern = regexp.MustCompile(`^(GFR|GF|WF|WSF|WQF|LF|LSF|LQF|F|SF|QF|(WR|LR|R)[+-]?\d+)$`)

// FuzzRoundLabel checks RoundLabel always gives a short label, from the name
// when it knows it and from the number otherwise.
func FuzzRoundLabel(f *testing.F) {
	for _, tt := range []struct {
		text  string
		round int
	}{
		{"Grand Final Reset", 5}, {"Winners Round 2", 2}, {"Losers Round 1", -3}, {"Round 1", 1},
		{"Quarter-Final", 3}, {"", -4}, {"Losers Round x", -2}, {"Winners Round ", 1}, {"Pools", 0},
	} {
		f.Add(tt.text, tt.round)
	}
	f.Fuzz(func(t *testing.T, text string, round int) {
		if round == math.MinInt {
			return
		}
		label := RoundLabel(text, round)
		if !labelPattern.MatchString(label) {
			t.Fatalf("RoundLabel(%q, %d) = %q, not a short label", text, round, label)
		}
		if _, known := shortRoundNames[text]; !known && !regexp.MustCompile(`^(Winners |Losers )?Round [+-]?\d+$`).MatchString(text) {
			if want := RoundFromStartGG(round).String(); label != want {
				t.Fatalf("RoundLabel(%q, %d) = %q; from its number, want %q", text, round, label, want)
			}
		}
	})
}
