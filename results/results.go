// Package results works out where each player stands in a double-elimination
// bracket, finished or not: their position, how that compares to their seed,
// their set record and who they lost to.
package results

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// stateCompleted is start.gg's state for a finished set.
const stateCompleted = 3

// Status is where a player is in the bracket.
type Status string

// Statuses, from best to worst.
const (
	Champion Status = "champion"
	Winners  Status = "winners" // still in, without a loss
	Losers   Status = "losers"  // still in, with one loss
	Out      Status = "out"
	Waiting  Status = "waiting" // the bracket hasn't started
)

// Set is a set in the bracket, finished or not.
type Set struct {
	ID        string
	Phase     int // the phase's order: pools come before the top bracket
	Round     int // negative in losers, numbered within the phase
	RoundText string
	State     int
	Winner    string // the winning entrant's ID, if finished
	Score     string // start.gg's displayScore, like "Alice 3 - Bob 1", or "DQ"
	Slots     [2]Slot
}

// Slot is one side of a set.
type Slot struct {
	// PrereqID is the set (or seed) the player comes from, as PrereqType says.
	PrereqID   string
	PrereqType string
	Entrant    *Entrant // nil until known
}

// Entrant is a player in the bracket.
type Entrant struct {
	ID       string
	Name     string // as start.gg shows it, with any sponsor prefix
	PlayerID string
	Tag      string
}

// Seed is a player's seed.
type Seed struct {
	PlayerID string
	Tag      string
	Seed     int
}

// Standing is how a player is doing.
type Standing struct {
	PlayerID string
	Tag      string
	Seed     int // 0 if they have none
	Status   Status
	// Placement is their final placement if out or champion, and the worst they
	// can finish if still in. 0 until the bracket starts.
	Placement int
	// SPR is their seed performance rating: how many placements better than their
	// seed they finished, counting tied places as one. While they are still in,
	// it is from the worst they can finish, so it can only go up: see SPRFinal.
	SPR          int
	SPRFinal     bool
	Wins, Losses int // sets, not counting DQs
	LostTo       []Loss
}

// Loss is a set a player lost.
type Loss struct {
	Opponent string
	Round    string
	Score    string // the loser's games first, like "1-3"; "DQ" for a DQ
	DQ       bool
	phase    int
	round    int
	// fromLosers is whether they reached the set from a losers set: lost in a
	// winners round, it was grand finals, which knocks them out.
	fromLosers bool
	// reset is whether it was grand finals' reset, which takes both players
	// from grand finals, in the same round: it comes after.
	reset bool
}

// Compute works out every player's standing. Players in no set and with no seed
// are left out. started is whether the bracket has started.
//
// An event can have phases, like pools and then a top bracket, each a bracket of
// its own. A player is placed by the last phase they reached, and only their
// losses in it count: everyone knocked out of an earlier phase is behind
// everyone who made a later one.
func Compute(sets []Set, seeds []Seed, started bool) []Standing {
	players := map[string]*Standing{}
	entrantOf := map[string]string{} // player ID → entrant ID
	lastPhase := map[string]int{}    // player ID → the last phase they're in
	add := func(id, tag string) *Standing {
		if p, ok := players[id]; ok {
			return p
		}
		p := &Standing{PlayerID: id, Tag: tag, Status: Waiting}
		players[id] = p
		return p
	}
	for _, s := range seeds {
		add(s.PlayerID, s.Tag).Seed = s.Seed
	}
	byPhase := map[int][]Set{}
	for _, s := range sets {
		byPhase[s.Phase] = append(byPhase[s.Phase], s)
		for _, slot := range s.Slots {
			if e := slot.Entrant; e != nil {
				add(e.PlayerID, e.Tag)
				entrantOf[e.PlayerID] = e.ID
				if last, ok := lastPhase[e.PlayerID]; !ok || s.Phase > last {
					lastPhase[e.PlayerID] = s.Phase
				}
			}
		}
	}
	phases := map[int]phase{}
	first, final := 0, 0
	for order, sets := range byPhase {
		phases[order] = phase{bracket: newBracket(sets)}
		if len(phases) == 1 {
			first, final = order, order
		}
		first, final = min(first, order), max(final, order)
	}
	known := map[string]bool{}
	for _, s := range sets {
		known[s.ID] = true
	}
	// Each phase's places start after everyone in a later phase.
	for order, ph := range phases {
		if order == final {
			continue
		}
		later := map[string]bool{}
		seedSlots := 0 // the later phases' places, from seeds, or sets start.gg doesn't list
		next := final
		for o, sets := range byPhase {
			if o <= order {
				continue
			}
			next = min(next, o)
			for _, s := range sets {
				for _, slot := range s.Slots {
					if slot.Entrant != nil {
						later[slot.Entrant.PlayerID] = true
					}
					// A Top 16 takes its losers side's players through sets of its
					// own that start.gg doesn't list.
					if slot.PrereqType == "seed" || slot.PrereqType == "set" && slot.PrereqID != "" && !known[slot.PrereqID] {
						seedSlots++
					}
				}
			}
		}
		// Until the earlier phase finishes, a later one's players aren't all known.
		ph.ahead = max(len(later), seedSlots)
		ph.pools = true
		ph.qualified = phases[next].worst(ph.ahead)
		phases[order] = ph
	}

	roundOf := map[string]int{}
	for _, s := range sets {
		roundOf[s.ID] = s.Round
	}
	// Who lost each finished set. start.gg's order isn't the order they were played.
	for _, s := range sets {
		if s.State != stateCompleted || s.Slots[0].Entrant == nil || s.Slots[1].Entrant == nil {
			continue
		}
		dq := s.Score == "DQ"
		for side, slot := range s.Slots {
			p := players[slot.Entrant.PlayerID]
			if slot.Entrant.ID == s.Winner {
				if !dq {
					p.Wins++
				}
				continue
			}
			if !dq {
				p.Losses++
			}
			opponent := s.Slots[1-side].Entrant
			fromLosers := slot.PrereqType == "set" && roundOf[slot.PrereqID] < 0
			reset := s.Slots[0].PrereqType == "set" && s.Slots[0].PrereqID != "" && s.Slots[0].PrereqID == s.Slots[1].PrereqID
			p.LostTo = append(p.LostTo, Loss{
				Opponent: opponent.Tag, Round: s.RoundText, Score: loserScore(s, side), DQ: dq,
				phase: s.Phase, round: s.Round, fromLosers: fromLosers, reset: reset,
			})
		}
	}
	for _, p := range players {
		// By phase; in each, winners side first, then losers; grand finals is the
		// highest winners round, before its reset.
		slices.SortStableFunc(p.LostTo, func(a, b Loss) int {
			return cmp.Or(cmp.Compare(a.phase, b.phase), cmp.Compare(losersFirst(b.round), losersFirst(a.round)), cmp.Compare(abs(a.round), abs(b.round)), cmpBool(a.reset, b.reset))
		})
	}

	var alive []*Standing
	for _, p := range players {
		if !started {
			continue
		}
		order, inSet := lastPhase[p.PlayerID]
		if !inSet {
			order = first // seeded, but in no set yet
		}
		ph := phases[order]
		var losses []Loss
		for _, l := range p.LostTo {
			if l.phase == order {
				losses = append(losses, l)
			}
		}
		// A loss in losers knocks a player out, even their first in this phase:
		// a top bracket can take players into its losers side. With none, two
		// losses are grand finals and its reset.
		if l, ok := knockedOut(losses); ok {
			p.Status, p.Placement = Out, ph.place(l.round)
			continue
		}
		if order == final {
			alive = append(alive, p)
		}
		next, ok := ph.pending(entrantOf[p.PlayerID])
		switch {
		case len(losses) > 0, ok && next.Round < 0, ph.playedInLosers(p.PlayerID):
			p.Status = Losers
		default:
			p.Status = Winners
		}
		switch {
		case !ok:
			p.Placement = ph.place(-ph.after(p))
		case next.Round < 0:
			p.Placement = ph.place(next.Round)
		case len(losses) > 0:
			p.Placement = ph.place(1) // in grand finals from losers
		default:
			p.Placement = ph.place(ph.dropsTo(next.ID))
		}
		// In pools, a player who can't be knocked out of them any more goes on to
		// the next phase, and can do no worse than its last place.
		if ph.pools && (!ok && ph.after(p) == 0 || ok && next.Round >= 0 && ph.dropsTo(next.ID) == 0) {
			p.Placement = ph.qualified
		}
	}
	if len(alive) == 1 && started && !phases[final].unfinished() {
		alive[0].Status, alive[0].Placement = Champion, 1
	}

	standings := make([]Standing, 0, len(players))
	for _, p := range players {
		if p.Placement > 0 && p.Seed > 0 {
			p.SPR = tier(p.Seed) - tier(p.Placement)
			p.SPRFinal = p.Status == Out || p.Status == Champion
		}
		standings = append(standings, *p)
	}
	slices.SortFunc(standings, func(a, b Standing) int {
		return cmp.Or(
			cmp.Compare(rank(a.Placement), rank(b.Placement)),
			cmp.Compare(out(a), out(b)), // still in first
			cmp.Compare(rank(a.Seed), rank(b.Seed)),
			strings.Compare(strings.ToLower(a.Tag), strings.ToLower(b.Tag)),
		)
	})
	return standings
}

// knockedOut is the loss that knocked a player out of a phase, if one did: one
// in losers, or in grand finals from losers, or else their second, in grand
// finals' reset.
func knockedOut(losses []Loss) (Loss, bool) {
	for _, l := range losses {
		if l.round < 0 || l.fromLosers {
			return l, true
		}
	}
	if len(losses) >= 2 {
		return losses[len(losses)-1], true
	}
	return Loss{}, false
}

// phase is one phase of an event, like pools or the top bracket.
type phase struct {
	bracket
	// pools is whether a later phase follows, which this one's best players go on to.
	pools bool
	// ahead is how many players are in later phases, so placed ahead of
	// everyone knocked out of this one.
	ahead int
	// qualified is the worst placement of a player sure to go on to the next phase.
	qualified int
}

// worst is the worst placement in a phase: knocked out in its first losers
// round. Without one, it is the given number of players.
func (ph phase) worst(players int) int {
	first := 0
	for r := range ph.losersSets {
		if first == 0 || r < first {
			first = r
		}
	}
	if first == 0 {
		return players
	}
	return ph.place(-first)
}

// place is the placement of a player knocked out of this phase in a round, as
// eliminatedIn has it for the last phase. In an earlier phase there is no grand
// final: the best placement is just behind everyone in later phases.
func (ph phase) place(round int) int {
	if !ph.pools {
		return ph.eliminatedIn(round)
	}
	if round >= 0 {
		return ph.ahead + 1
	}
	return ph.ahead + ph.eliminatedIn(round) - 2
}

// losersFirst is 1 for a losers round, which sorts after the winners side
// when compared in reverse.
func losersFirst(round int) int {
	if round < 0 {
		return 0
	}
	return 1
}

// cmpBool orders false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func abs(n int) int {
	return max(n, -n)
}

// out is 1 for a player who is out, so they sort after those still in.
func out(s Standing) int {
	if s.Status == Out {
		return 1
	}
	return 0
}

// rank orders 0, meaning unknown, after every number.
func rank(n int) int {
	if n == 0 {
		return int(^uint(0) >> 1)
	}
	return n
}

// loserScore is a finished set's score from the loser's side, like "1-3": the
// loser is in slot side. It is "DQ" for a DQ, and start.gg's own text if it
// can't be read.
func loserScore(s Set, side int) string {
	if s.Score == "DQ" {
		return "DQ"
	}
	a, b := s.Slots[0].Entrant.Name, s.Slots[1].Entrant.Name
	first, rest, ok := strings.Cut(strings.TrimPrefix(s.Score, a+" "), " - "+b+" ")
	x, err1 := strconv.Atoi(first)
	y, err2 := strconv.Atoi(rest)
	if !ok || !strings.HasPrefix(s.Score, a+" ") || err1 != nil || err2 != nil {
		return s.Score
	}
	if side == 1 {
		x, y = y, x
	}
	return strconv.Itoa(x) + "-" + strconv.Itoa(y)
}
