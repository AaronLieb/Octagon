package results

import "testing"

func TestTier(t *testing.T) {
	// The tied placements of a double-elimination bracket.
	starts := []int{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97}
	for i, start := range starts {
		if got := tier(start); got != i {
			t.Errorf("tier(%d) = %d, want %d", start, got, i)
		}
		if i+1 < len(starts) {
			if got := tier(starts[i+1] - 1); got != i {
				t.Errorf("tier(%d) = %d, want %d", starts[i+1]-1, got, i)
			}
		}
	}
}
