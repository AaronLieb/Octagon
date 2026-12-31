package results

import (
	"cmp"
	"slices"
)

// bigBracket is the most entrants a bracket can have and still count only its top 8 as a deep run.
const bigBracket = 24

// DeepRun is the placement a player must finish below to be offered redemption: 8 in a
// bracket of up to 24 entrants, 12 in a bigger one.
func DeepRun(entrants int) int {
	if entrants <= bigBracket {
		return 8
	}
	return 12
}

// OfferRedemption returns the players knocked out of the main bracket, below its deep
// run, who aren't in redemption (by player ID), best placement first.
func OfferRedemption(main []Standing, inRedemption map[string]bool) []Standing {
	cutoff := DeepRun(len(main))
	var out []Standing
	for _, s := range main {
		if s.Status == Out && s.Placement > cutoff && !inRedemption[s.PlayerID] {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b Standing) int {
		return cmp.Or(cmp.Compare(a.Placement, b.Placement), cmp.Compare(a.Tag, b.Tag))
	})
	return out
}
