package conflicts

import (
	"math"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

// check returns true if p1 and p2 are the players in the conflict
func (con *Conflict) check(p1, p2 startgg.ID) bool {
	return con.matches(startgg.ToString(p1), startgg.ToString(p2), startgg.ToString)
}

// checkCached is check for the Monte Carlo hot path. It looks up formatted IDs
// instead of building them, and never matches a player outside the cache.
func (con *Conflict) checkCached(p1, p2 startgg.ID, cache *conflictCache) bool {
	return con.matches(cache.stringCache[p1], cache.stringCache[p2], cache.idString)
}

func (con *Conflict) matches(p1, p2 string, toString func(any) string) bool {
	found := false
	for _, p := range con.Players {
		if id := toString(p.ID); id == p1 || id == p2 {
			if found {
				return true
			}
			found = true
		}
	}
	return false
}

// isRequest returns true if the conflict is a set request (negative priority)
func (con *Conflict) isRequest() bool {
	return con.Priority < 0
}

// penalty is the cost of leaving this conflict or request unresolved.
func (con *Conflict) penalty() float64 {
	return 2 + math.Abs(float64(con.Priority))
}

// violations returns how many times a seeding goes against a conflict. For a
// regular conflict that is the number of sets its players would meet in. For a
// request it is 1 if they would never meet. Only sets in the conflict's round
// count, if it has one.
func (c *conflictCache) violations(con *Conflict, players []brackets.Player) int {
	meetings := 0
	for _, s := range c.conflictSets {
		if con.Round != nil {
			if r, ok := c.setRoundMap[s]; !ok || r != *con.Round {
				continue
			}
		}
		if con.checkCached(players[s.Player1-1].ID, players[s.Player2-1].ID, c) {
			if con.isRequest() {
				return 0
			}
			meetings++
		}
	}
	if con.isRequest() {
		return 1
	}
	return meetings
}

// checkConflict returns the conflict sum and count for a bracket
func checkConflict(bracket *brackets.Bracket, conflicts []Conflict, players []brackets.Player) (float64, int) {
	return checkConflictCached(newConflictCache(players, bracket), conflicts, players)
}

// checkConflictCached is checkConflict for callers that already have a cache.
func checkConflictCached(cache *conflictCache, conflicts []Conflict, players []brackets.Player) (score float64, count int) {
	for i := range conflicts {
		n := cache.violations(&conflicts[i], players)
		score += float64(n) * conflicts[i].penalty()
		count += n
	}
	return score, count
}

// listUnresolvedConflicts returns conflicts and unfulfilled requests
func listUnresolvedConflicts(bracket *brackets.Bracket, conflicts []Conflict, players []brackets.Player) []Conflict {
	cache := newConflictCache(players, bracket)
	var unresolved []Conflict
	for i := range conflicts {
		if cache.violations(&conflicts[i], players) > 0 {
			unresolved = append(unresolved, conflicts[i])
		}
	}
	return unresolved
}
