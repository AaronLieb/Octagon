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
	Round     int // negative in losers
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
	Losers   bool // lost in the losers bracket
	round    int
}

// Compute works out every player's standing. Players in no set and with no seed
// are left out. started is whether the bracket has started.
func Compute(sets []Set, seeds []Seed, started bool) []Standing {
	b := newBracket(sets)
	players := map[string]*Standing{}
	entrantOf := map[string]string{} // player ID → entrant ID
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
	for _, s := range sets {
		for _, slot := range s.Slots {
			if e := slot.Entrant; e != nil {
				add(e.PlayerID, e.Tag)
				entrantOf[e.PlayerID] = e.ID
			}
		}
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
			p.LostTo = append(p.LostTo, Loss{Opponent: opponent.Tag, Round: s.RoundText, Score: loserScore(s, side), DQ: dq, Losers: s.Round < 0, round: s.Round})
		}
	}
	for _, p := range players {
		// Winners side first, then losers; grand finals is the highest winners round.
		slices.SortStableFunc(p.LostTo, func(a, b Loss) int {
			return cmp.Or(cmp.Compare(losersFirst(b.round), losersFirst(a.round)), cmp.Compare(abs(a.round), abs(b.round)))
		})
	}

	var alive []*Standing
	for _, p := range players {
		if !started {
			continue
		}
		if len(p.LostTo) >= 2 {
			// A losers round loss is the one that knocked them out; with none,
			// they lost grand finals.
			p.Status, p.Placement = Out, b.eliminatedIn(p.LostTo[len(p.LostTo)-1].round)
			continue
		}
		alive = append(alive, p)
		next, ok := b.pending(entrantOf[p.PlayerID])
		switch {
		case len(p.LostTo) > 0:
			p.Status = Losers
		default:
			p.Status = Winners
		}
		switch {
		case !ok:
			p.Placement = b.eliminatedIn(-b.after(p))
		case next.Round < 0:
			p.Placement = b.eliminatedIn(next.Round)
		case len(p.LostTo) > 0:
			p.Placement = 2 // in grand finals from losers
		default:
			p.Placement = b.eliminatedIn(b.dropsTo(next.ID))
		}
	}
	if len(alive) == 1 && started && !b.unfinished() {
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

// losersFirst is 1 for a losers round, which sorts after the winners side
// when compared in reverse.
func losersFirst(round int) int {
	if round < 0 {
		return 0
	}
	return 1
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
