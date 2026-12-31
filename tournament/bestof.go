package tournament

import "github.com/AaronLieb/octagon/startgg"

// DefaultBestOf is how many games a set is played to unless a TO says: 5 in
// Ultimate Singles, 3 in every other event.
func DefaultBestOf(s Set) int {
	// With no event known, a best of 5 taken for a 3 would be reported after two wins: a best of 3 taken for a 5 only waits for a TO.
	if s.Event == "" || s.Event == startgg.EventUltimateSingles {
		return 5
	}
	return 3
}
