package results

import (
	"fmt"
	"slices"
	"testing"
)

func TestDeepRun(t *testing.T) {
	for _, tt := range []struct{ entrants, want int }{
		{0, 8}, {8, 8}, {24, 8}, {25, 12}, {64, 12},
	} {
		if got := DeepRun(tt.entrants); got != tt.want {
			t.Errorf("DeepRun(%d) = %d, want %d", tt.entrants, got, tt.want)
		}
	}
}

// field makes n standings: the given players as they are, and the rest still in winners.
func field(n int, players ...Standing) []Standing {
	out := slices.Clone(players)
	for i := len(players); i < n; i++ {
		out = append(out, Standing{PlayerID: fmt.Sprint("filler", i), Tag: fmt.Sprint("Filler", i), Status: Winners, Placement: 1})
	}
	return out
}

func eliminated(id string, placement int) Standing {
	return Standing{PlayerID: id, Tag: id, Status: Out, Placement: placement}
}

func TestOfferRedemption(t *testing.T) {
	tests := []struct {
		name         string
		main         []Standing
		inRedemption map[string]bool
		want         []string
	}{
		{"nobody out yet", field(16), nil, nil},
		{"24 entrants: tied 9th is below the top 8", field(24, eliminated("a", 9), eliminated("b", 9), eliminated("c", 7)), nil, []string{"a", "b"}},
		{"24 entrants: tied 7th is the top 8", field(24, eliminated("a", 7), eliminated("b", 7), eliminated("c", 5)), nil, nil},
		{"25 entrants: tied 9th is the top 12", field(25, eliminated("a", 9), eliminated("b", 9)), nil, nil},
		{"25 entrants: tied 13th is below the top 12", field(25, eliminated("a", 13), eliminated("b", 13), eliminated("c", 9)), nil, []string{"a", "b"}},
		{"in redemption already", field(16, eliminated("a", 9), eliminated("b", 13)), map[string]bool{"a": true}, []string{"b"}},
		{"still in losers, or waiting", field(16,
			Standing{PlayerID: "l", Tag: "l", Status: Losers, Placement: 13},
			Standing{PlayerID: "w", Tag: "w", Status: Waiting}), nil, nil},
		{"best placement first, then by tag", field(32, eliminated("z", 25), eliminated("y", 13), eliminated("x", 17), eliminated("w", 13)), nil,
			[]string{"w", "y", "x", "z"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, s := range OfferRedemption(tt.main, tt.inRedemption) {
				got = append(got, s.PlayerID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
