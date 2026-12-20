package seeding

import (
	"fmt"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

// field is n players, P1 to Pn, rated 100 down to 100-(n-1)*5.
func field(n int) []brackets.Player {
	var players []brackets.Player
	for i := range n {
		players = append(players, brackets.Player{Name: fmt.Sprintf("P%d", i+1), ID: i + 1, Rating: float64(100 - 5*i)})
	}
	return players
}

// seedOf is where a player ended up, from 1.
func seedOf(players []brackets.Player, name string) int {
	for i, p := range players {
		if p.Name == name {
			return i + 1
		}
	}
	return 0
}

func TestApplyBiases(t *testing.T) {
	for _, tt := range []struct {
		player string
		spr    float64
		want   int
	}{
		{"P9", 1, 7},    // 9th → 7th, a group better
		{"P9", 2, 5},    // → 5th
		{"P9", 0.5, 8},  // halfway to 7th
		{"P9", -1, 13},  // a group worse
		{"P10", 1, 7},   // 10th, a quarter into 9th-12th → a quarter into 7th-8th, rounded down
		{"P11", 1, 8},   // halfway into 9th-12th → halfway into 7th-8th
		{"P6", 1, 4},    // 6th, halfway into 5th-6th → 4th: the group above is one place wide
		{"P6", 0.5, 5},  // halfway between 6th and 4th
		{"P5", 1, 4},    // 5th → 4th
		{"P2", 3, 1},    // can't go above 1st
		{"P16", -3, 16}, // or below last
		{"P3", -2.5, 6}, // between 2 groups down (5th) and 3 (7th)
	} {
		t.Run(fmt.Sprintf("%s %+v", tt.player, tt.spr), func(t *testing.T) {
			got := applyBiases(field(16), func(id startgg.ID) (float64, bool) {
				return tt.spr, fmt.Sprintf("P%v", id) == tt.player
			})
			if seed := seedOf(got, tt.player); seed != tt.want {
				t.Errorf("seeded %d, want %d", seed, tt.want)
			}
			// Everyone else keeps their order.
			var others []string
			for _, p := range got {
				if p.Name != tt.player {
					others = append(others, p.Name)
				}
			}
			for i := 1; i < len(others); i++ {
				var a, b int
				fmt.Sscanf(others[i-1], "P%d", &a)
				fmt.Sscanf(others[i], "P%d", &b)
				if a > b {
					t.Fatalf("others out of order: %s", strings.Join(others, " "))
				}
			}
		})
	}
}

// The new rating lands between the players they're seeded between.
func TestApplyBiasesRating(t *testing.T) {
	got := applyBiases(field(16), func(id startgg.ID) (float64, bool) { return 1, id == 9 })
	if got[6].Name != "P9" || got[6].Rating != 72.5 {
		t.Errorf("7th = %s rated %v; want P9 halfway between P6 (75) and P7 (70): %+v", got[6].Name, got[6].Rating, got[5:8])
	}
	top := applyBiases(field(4), func(id startgg.ID) (float64, bool) { return 2, id == 3 })
	if top[0].Name != "P3" || top[0].Rating != 101 {
		t.Errorf("top = %+v, want P3 just above P1", top[0])
	}
	// Without biases, nothing changes.
	if got := applyBiases(field(3), func(startgg.ID) (float64, bool) { return 0, false }); got[0].Name != "P1" || got[2].Rating != 90 {
		t.Errorf("unbiased: %+v", got)
	}
}
