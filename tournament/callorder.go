package tournament

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/AaronLieb/octagon/startgg"
)

// waitingPlayers finds, for each set, the players already waiting on its result:
// those in a later set whose other player comes from it. The result is keyed by
// set ID.
func waitingPlayers(nodes []startgg.ReportableSet) map[string][]string {
	waiting := map[string][]string{}
	for _, node := range nodes {
		if node.State == StateCompleted || len(node.Slots) != 2 {
			continue
		}
		for i, slot := range node.Slots {
			other := node.Slots[1-i].Entrant
			if slot.PrereqType != "set" || len(slot.Entrant.Participants) > 0 || len(other.Participants) == 0 {
				continue
			}
			name := other.Participants[0].Player.GamerTag
			if !slices.Contains(waiting[slot.PrereqId], name) {
				waiting[slot.PrereqId] = append(waiting[slot.PrereqId], name)
			}
		}
	}
	return waiting
}

// SortForCalling orders sets by how soon they should be called, keeping
// start.gg's call order where nothing else decides:
//
//  1. Main bracket losers sets come before everything else: losers is the long
//     side of the bracket, and Redemption can wait for it.
//  2. Sets that someone is already waiting on.
//  3. Losers sets before winners sets.
//  4. Sets more players are waiting on: a winners set can hold up two.
//  5. Earlier rounds.
func SortForCalling(sets []Set) {
	slices.SortStableFunc(sets, func(a, b Set) int {
		return cmp.Or(
			cmp.Compare(callTier(a), callTier(b)),
			cmp.Compare(boolRank(len(a.Waiting) > 0), boolRank(len(b.Waiting) > 0)),
			cmp.Compare(boolRank(a.round < 0), boolRank(b.round < 0)),
			cmp.Compare(len(b.Waiting), len(a.Waiting)),
			cmp.Compare(abs(a.round), abs(b.round)),
		)
	})
}

func callTier(s Set) int {
	if !s.IsRedemption && s.round < 0 {
		return 0
	}
	return 1
}

// boolRank sorts true first.
func boolRank(b bool) int {
	if b {
		return 0
	}
	return 1
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// setKey is how other sets name a set in their prereqId.
func setKey(id int) string { return strconv.Itoa(id) }
