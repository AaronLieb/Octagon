package conflicts

import (
	"github.com/AaronLieb/octagon/startgg"
)

// stateInProgress and stateCompleted are start.gg's states for a set being
// played and a finished one.
const (
	stateInProgress = 2
	stateCompleted  = 3
)

// PastBracket is a bracket played before the one being seeded.
type PastBracket struct {
	Name string // like "Octagon #191", for the conflict's reason
	Sets []startgg.EventSet
}

// MatchupConflicts returns a conflict for each pair of players who played each
// other the last time they were both in one of the brackets, given newest first,
// so that seeding avoids an immediate rematch. A pair who met in one bracket,
// then were both in a later one without meeting, gets none.
//
// Being in a bracket means playing a set in it, finished or being played, that
// wasn't a DQ.
func MatchupConflicts(past []PastBracket) []Conflict {
	// Pairs whose last bracket together is settled, by sorted player IDs.
	decided := map[[2]string]bool{}
	var out []Conflict
	for _, b := range past {
		var attended []string
		seen := map[string]bool{}
		for _, s := range b.Sets {
			p1, p2, ok := players(s)
			if !ok {
				continue
			}
			for _, p := range []Player{p1, p2} {
				if id := startgg.ToString(p.ID); !seen[id] {
					seen[id] = true
					attended = append(attended, id)
				}
			}
			key := pair(startgg.ToString(p1.ID), startgg.ToString(p2.ID))
			if !decided[key] {
				decided[key] = true
				out = append(out, Conflict{Priority: 2, Players: []Player{p1, p2}, Reason: "recently played in " + b.Name})
			}
		}
		// Anyone else both here didn't play each other: older meetings don't count.
		for i, a := range attended {
			for _, c := range attended[i+1:] {
				decided[pair(a, c)] = true
			}
		}
	}
	return out
}

// players returns the two players of a set that was played, or is being.
func players(s startgg.EventSet) (p1, p2 Player, ok bool) {
	if s.DisplayScore == "DQ" || (s.State != stateCompleted && s.State != stateInProgress) {
		return Player{}, Player{}, false
	}
	if len(s.Slots) != 2 || len(s.Slots[0].Entrant.Participants) == 0 || len(s.Slots[1].Entrant.Participants) == 0 {
		return Player{}, Player{}, false
	}
	a, b := s.Slots[0].Entrant.Participants[0].Player, s.Slots[1].Entrant.Participants[0].Player
	return Player{Name: a.GamerTag, ID: a.Id}, Player{Name: b.GamerTag, ID: b.Id}, true
}

func pair(a, b string) [2]string {
	if a > b {
		a, b = b, a
	}
	return [2]string{a, b}
}
