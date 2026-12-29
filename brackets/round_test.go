package brackets

import "testing"

func TestParseRound(t *testing.T) {
	tests := []struct {
		input   string
		want    Round
		wantErr bool
	}{
		{"WR0", Round{Number: 0}, false},
		{"WR2", Round{Number: 2}, false},
		{"LR1", Round{Losers: true, Number: 1}, false},
		{"lr3", Round{Losers: true, Number: 3}, false},
		{"wr1", Round{Number: 1}, false},
		{"", Round{}, true},
		{"R1", Round{}, true},
		{"WR", Round{}, true},
		{"WRabc", Round{}, true},
	}

	for _, tt := range tests {
		got, err := ParseRound(tt.input)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseRound(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && got != tt.want {
			t.Errorf("ParseRound(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestRoundString(t *testing.T) {
	if s := (Round{Number: 2}).String(); s != "WR2" {
		t.Errorf("Expected WR2, got %s", s)
	}
	if s := (Round{Losers: true, Number: 1}).String(); s != "LR1" {
		t.Errorf("Expected LR1, got %s", s)
	}
}

func TestRoundFromStartGG(t *testing.T) {
	r := RoundFromStartGG(3)
	if r.Losers || r.Number != 3 {
		t.Errorf("Expected WR3, got %v", r)
	}

	r = RoundFromStartGG(-2)
	if !r.Losers || r.Number != 2 {
		t.Errorf("Expected LR2, got %v", r)
	}
}

func TestRoundLabel(t *testing.T) {
	tests := []struct {
		text  string
		round int
		want  string
	}{
		// What start.gg sent for The Octagon's redemption bracket.
		{"Winners Round 1", 1, "WR1"},
		{"Winners Quarter-Final", 2, "WQF"},
		{"Winners Semi-Final", 3, "WSF"},
		{"Winners Final", 4, "WF"},
		{"Grand Final", 5, "GF"},
		// Regression: the reset had the same number as grand finals, so was "WR5" too.
		{"Grand Final Reset", 5, "GFR"},
		// Regression: start.gg's first losers round is -3, which was shown as "LR3".
		{"Losers Round 1", -3, "LR1"},
		{"Losers Round 3", -5, "LR3"},
		{"Losers Quarter-Final", -6, "LQF"},
		{"Losers Semi-Final", -7, "LSF"},
		{"Losers Final", -8, "LF"},
		// A single elimination side bracket's (#194's Spacies Side Bracket).
		{"Round 1", 1, "R1"},
		{"Quarter-Final", 2, "QF"},
		{"Semi-Final", 3, "SF"},
		{"Final", 4, "F"},
		// Names it doesn't know fall back to the number.
		{"", 2, "WR2"},
		{"", -4, "LR4"},
		{"Winners Round X", 3, "WR3"},
		{"Bracket Final", 9, "WR9"},
	}
	for _, tt := range tests {
		if got := RoundLabel(tt.text, tt.round); got != tt.want {
			t.Errorf("RoundLabel(%q, %d) = %q, want %q", tt.text, tt.round, got, tt.want)
		}
	}
}
