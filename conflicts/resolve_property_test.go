package conflicts

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

// quiet hides the resolver's logs for the length of a test.
func quiet(t *testing.T) {
	level := log.GetLevel()
	log.SetLevel(log.ErrorLevel)
	t.Cleanup(func() { log.SetLevel(level) })
}

// permutations calls visit with every order of players that keeps seeds 1
// and 2 where they are, as the resolver does.
func permutations(players []brackets.Player, visit func([]brackets.Player)) {
	p := slices.Clone(players)
	var walk func(k int)
	walk = func(k int) {
		if k == len(p) {
			visit(p)
			return
		}
		for i := k; i < len(p); i++ {
			p[k], p[i] = p[i], p[k]
			walk(k + 1)
			p[k], p[i] = p[i], p[k]
		}
	}
	walk(min(2, len(p)))
}

// randomConflicts makes up to three conflicts and set requests among n
// players, some for a round only.
func randomConflicts(r *rand.Rand, n int) []Conflict {
	var cons []Conflict
	for range 1 + r.IntN(3) {
		a, b := 1+r.IntN(n), 1+r.IntN(n)
		if a == b {
			continue
		}
		priority := 1 + r.IntN(3)
		if r.IntN(3) == 0 {
			priority = -priority
		}
		con := Conflict{Priority: priority, Players: []Player{{ID: int64(a)}, {ID: int64(b)}}}
		if r.IntN(4) == 0 {
			con.Round = &brackets.Round{Number: 1 + r.IntN(2)}
		}
		// Sometimes a third player, entered or not.
		if priority > 0 && r.IntN(4) == 0 {
			con.Players = append(con.Players, Player{ID: int64(1 + r.IntN(n+2))})
		}
		cons = append(cons, con)
	}
	return cons
}

// On brackets small enough to try every seeding, the resolver finds one as
// good as the best: no conflict is left that could have been avoided at less
// cost in moved seeds, and every set request that can be met is. Whatever it
// returns is the same players, with seeds 1 and 2 kept.
func TestResolveConflictsFindsTheBestSmallSeeding(t *testing.T) {
	quiet(t)
	r := rand.New(rand.NewPCG(200, 1))
	for c := range 30 {
		n := 4 + r.IntN(5) // 4 to 8 players
		pools := 1
		if n >= 6 && r.IntN(3) == 0 {
			pools = 2
		}
		players := makePlayers(n)
		cons := randomConflicts(r, n)
		t.Run(fmt.Sprintf("%d/%d players/%d pools", c, n, pools), func(t *testing.T) {
			bracket := brackets.CreatePools(n, pools)
			relevant := ForPlayers(cons, players)
			cache := newConflictCache(players, bracket)
			best, canMeetRequests := math.Inf(1), false
			permutations(players, func(p []brackets.Player) {
				best = min(best, calculateConflictScoreCached(cache, relevant, p))
				meets := true
				for i := range relevant {
					if relevant[i].isRequest() && cache.violations(&relevant[i], p) > 0 {
						meets = false
					}
				}
				canMeetRequests = canMeetRequests || meets
			})

			got := ResolveConflicts(bracket, cons, players)

			ids := func(ps []brackets.Player) []string {
				out := make([]string, len(ps))
				for i, p := range ps {
					out[i] = startgg.ToString(p.ID)
				}
				return out
			}
			if want, have := ids(players), ids(got); len(have) != len(want) || !slices.Equal(have[:2], want[:2]) ||
				!slices.Equal(slices.Sorted(slices.Values(have)), slices.Sorted(slices.Values(want))) {
				t.Fatalf("seeded %v from %v: not the same players, or seeds 1 and 2 moved", have, want)
			}
			score := calculateConflictScoreCached(cache, relevant, got)
			if score > calculateConflictScoreCached(cache, relevant, players) {
				t.Errorf("seeding scores %.2f, worse than by rating", score)
			}
			if score > best+1e-9 {
				t.Errorf("seeding %v scores %.2f; the best scores %.2f (conflicts %+v)", ids(got), score, best, cons)
			}
			if canMeetRequests {
				for _, u := range ListUnresolved(bracket, cons, got) {
					if u.isRequest() {
						t.Errorf("set request %s unmet, though a seeding meets every one", u.Names())
					}
				}
			}
		})
	}
}

// Without conflicts, or with none that two entrants share, the seeding is by
// rating alone.
func TestResolveConflictsKeepsRatingOrderWithoutConflicts(t *testing.T) {
	quiet(t)
	for _, n := range []int{2, 3, 5, 8, 13} {
		players := makePlayers(n)
		cons := []Conflict{
			{Priority: 3, Players: []Player{{ID: int64(1)}, {ID: int64(99)}}},
			{Priority: -3, Players: []Player{{ID: int64(2)}, {ID: int64(98)}}},
		}
		got := ResolveConflicts(brackets.CreateBracket(n), cons, players)
		if !slices.Equal(got, players) {
			t.Errorf("%d players: seeded %v, want by rating", n, got)
		}
	}
}

// ListUnresolved names exactly the conflicts and set requests a seeding goes
// against, and only players who meet, on random seedings.
func TestListUnresolvedMatchesViolations(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	for range 200 {
		n := 4 + r.IntN(13)
		players := makePlayers(n)
		r.Shuffle(n, func(i, j int) { players[i], players[j] = players[j], players[i] })
		bracket := brackets.CreatePools(n, 1+r.IntN(2))
		cons := ForPlayers(randomConflicts(r, n), players)
		cache := newConflictCache(players, bracket)
		unresolved := ListUnresolved(bracket, cons, players)
		_, count := checkConflictCached(cache, cons, players)
		broken := 0
		for i := range cons {
			if cache.violations(&cons[i], players) > 0 {
				broken++
			}
		}
		if len(unresolved) != broken {
			t.Fatalf("%d unresolved listed, %d broken (%d meetings)", len(unresolved), broken, count)
		}
		for _, u := range unresolved {
			if !u.isRequest() && len(u.Players) < 2 {
				t.Errorf("conflict %s listed with fewer than two players meeting", u.Names())
			}
			if !slices.IsSortedFunc(u.Meets, earliest) {
				t.Errorf("meets %v not earliest first", u.Meets)
			}
		}
	}
}
