package brackets

import "testing"

func TestPlacementGroups(t *testing.T) {
	starts := []int{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97}
	for g, start := range starts {
		if got, _ := PlacementGroup(g); got != start {
			t.Errorf("PlacementGroup(%d) starts at %d, want %d", g, got, start)
		}
		if got := PlacementTier(start); got != g {
			t.Errorf("PlacementTier(%d) = %d, want %d", start, got, g)
		}
		if g+1 < len(starts) {
			if got := PlacementTier(starts[g+1] - 1); got != g {
				t.Errorf("PlacementTier(%d) = %d, want %d", starts[g+1]-1, got, g)
			}
		}
	}
}
