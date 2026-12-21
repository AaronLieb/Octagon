package results

import "github.com/AaronLieb/octagon/brackets"

// bracket answers questions about the shape of a bracket.
type bracket struct {
	sets []Set
	// losersSets is how many sets each losers round has, by round number (1
	// for start.gg's round -1). Each one knocks a player out.
	losersSets map[int]int
}

func newBracket(sets []Set) bracket {
	b := bracket{sets: sets, losersSets: map[int]int{}}
	for _, s := range sets {
		if s.Round < 0 {
			b.losersSets[-s.Round]++
		}
	}
	return b
}

// eliminatedIn is the placement of a player knocked out in a round. Everyone
// knocked out in the same losers round ties; ahead of them are the players
// knocked out in later losers rounds, the grand finals loser and the winner.
// Losing in grand finals, a positive round, is 2nd. start.gg leaves out sets
// with a bye, so these match its standings.
func (b bracket) eliminatedIn(round int) int {
	if round >= 0 {
		return 2
	}
	place := 3
	for r, n := range b.losersSets {
		if r > -round {
			place += n
		}
	}
	return place
}

// pending is the unfinished set an entrant is in, if any.
func (b bracket) pending(entrant string) (Set, bool) {
	for _, s := range b.sets {
		if s.State == stateCompleted {
			continue
		}
		for _, slot := range s.Slots {
			if slot.Entrant != nil && slot.Entrant.ID == entrant {
				return s, true
			}
		}
	}
	return Set{}, false
}

// dropsTo is the losers round that the loser of a winners set goes to, or 0 if
// it has none, as for grand finals or a pool's player sure to go on.
//
// start.gg leaves out sets with a bye, and in losers those take the first
// winners round's losers: so a first-round loser with nowhere listed to go
// goes through one, to the earliest losers round fed by a set not listed.
func (b bracket) dropsTo(setID string) int {
	listed := map[string]bool{}
	first := 0 // the first winners round
	for _, s := range b.sets {
		listed[s.ID] = true
		if s.Round > 0 && (first == 0 || s.Round < first) {
			first = s.Round
		}
	}
	viaBye := 0
	for _, s := range b.sets {
		if s.Round >= 0 {
			continue
		}
		for _, slot := range s.Slots {
			if slot.PrereqType != "set" {
				continue
			}
			if slot.PrereqID == setID {
				return s.Round
			}
			if slot.PrereqID != "" && !listed[slot.PrereqID] && (viaBye == 0 || s.Round > viaBye) {
				viaBye = s.Round
			}
		}
	}
	for _, s := range b.sets {
		if s.ID == setID && s.Round == first {
			return viaBye
		}
	}
	return 0
}

// after is, for a player still in but in no set yet, the first losers round
// after the last one they played in: the earliest they can now be knocked out.
func (b bracket) after(p *Standing) int {
	deepest := 0
	for _, s := range b.sets {
		if s.State != stateCompleted || s.Round >= 0 {
			continue
		}
		for _, slot := range s.Slots {
			if slot.Entrant != nil && slot.Entrant.PlayerID == p.PlayerID {
				deepest = max(deepest, -s.Round)
			}
		}
	}
	next := 0
	for r := range b.losersSets {
		if r > deepest && (next == 0 || r < next) {
			next = r
		}
	}
	return next
}

// playedInLosers reports whether a player has been in a losers set, as one
// who came into this phase on the losers side has.
func (b bracket) playedInLosers(playerID string) bool {
	for _, s := range b.sets {
		if s.Round >= 0 {
			continue
		}
		for _, slot := range s.Slots {
			if slot.Entrant != nil && slot.Entrant.PlayerID == playerID {
				return true
			}
		}
	}
	return false
}

// unfinished reports whether a set with both players known is still to play.
func (b bracket) unfinished() bool {
	for _, s := range b.sets {
		if s.State != stateCompleted && s.Slots[0].Entrant != nil && s.Slots[1].Entrant != nil {
			return true
		}
	}
	return false
}

// tier is which group of tied placements a placement (or seed) is in.
func tier(place int) int {
	return brackets.PlacementTier(place)
}
