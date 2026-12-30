package conflicts

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

// These pin what mutation testing (scripts/mutation.sh) found no test
// noticing a change to.

// The cost of moving seeds, which the resolver weighs conflicts against: a
// move of d seeds costs (d × importance)^1.5, halved, for each player moved,
// and importance falls from 1 for the top 9 seeds to 0.25.
func TestSeedDiffCostsByImportance(t *testing.T) {
	players := makePlayers(40)
	cache := newConflictCache(players, &brackets.Bracket{})
	swap := func(i, j int) []brackets.Player {
		p := append([]brackets.Player{}, players...)
		p[i], p[j] = p[j], p[i]
		return p
	}
	for _, tt := range []struct {
		name string
		i, j int
		want float64
	}{
		{"seeds 3 and 4", 2, 3, 1},                // 2 × 1^1.5 / 2
		{"seeds 3 and 6", 2, 5, math.Pow(3, 1.5)}, // 2 × 3^1.5 / 2
		{"seeds 16 and 17", 15, 16, math.Pow(0.5, 1.5)/2 + math.Pow(32/math.Pow(math.Log2(17), 3), 1.5)/2},
		{"seeds 39 and 40", 38, 39, math.Pow(0.25, 1.5)},
	} {
		if got := calculateSeedDiffScoreCached(cache, swap(tt.i, tt.j)); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: cost %.4f, want %.4f", tt.name, got, tt.want)
		}
	}
	for _, tt := range []struct {
		index int
		want  float64
	}{{0, 1}, {8, 1}, {15, 0.5}, {63, 0.25}, {200, 0.25}} {
		if got := calculateImportance(tt.index); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("calculateImportance(%d) = %.4f, want %.4f", tt.index, got, tt.want)
		}
	}
}

// A priority-3 conflict between seeds who meet in WR1 is broken; a
// priority-1 one (cost 3) is broken only for less than that in moved seeds.
func TestResolverWeighsAConflictAgainstMovingSeeds(t *testing.T) {
	quiet(t)
	// 8 players: WR1 is 1v8, 4v5, 2v7, 3v6.
	players := makePlayers(8)
	bracket := brackets.CreateBracket(8)
	con := func(priority int, a, b int64) []Conflict {
		return []Conflict{{Priority: priority, Players: []Player{{ID: a}, {ID: b}}}}
	}
	if got := ResolveConflicts(bracket, con(3, 4, 5), players); len(ListUnresolved(bracket, con(3, 4, 5), got)) != 0 {
		t.Errorf("a priority-3 conflict between 4 and 5 left: %v", got)
	}
	got := ResolveConflicts(bracket, con(1, 3, 6), players)
	if score := calculateConflictScoreCached(newConflictCache(players, bracket), con(1, 3, 6), got); score > 3 {
		t.Errorf("seeded %v, scoring %.2f: worse than leaving the conflict (3)", got, score)
	}
}

// Rounds a bracket plays in order: WR1, LR1, WR2, LR2...
func TestEarliest(t *testing.T) {
	order := []brackets.Round{{Number: 1}, {Losers: true, Number: 1}, {Number: 2}, {Losers: true, Number: 2}, {Number: 3}}
	for i := range order {
		for j := range order {
			got := earliest(order[i], order[j])
			if (i < j) != (got < 0) || (i == j) != (got == 0) {
				t.Errorf("earliest(%v, %v) = %d", order[i], order[j], got)
			}
		}
	}
}

// A conflict for one round names only the players who meet in that round.
func TestListUnresolvedForARoundNamesThoseWhoMeetInIt(t *testing.T) {
	players := makePlayers(8)
	bracket := brackets.CreateBracket(8)
	wr2 := brackets.Round{Number: 2}
	// Seeds 1, 4 and 8: 1 meets 8 in WR1 and 4 in WR2.
	cons := []Conflict{{Priority: 2, Round: &wr2, Players: []Player{{Name: "P1", ID: int64(1)}, {Name: "P4", ID: int64(4)}, {Name: "P8", ID: int64(8)}}}}
	got := ListUnresolved(bracket, cons, players)
	if len(got) != 1 || got[0].Names() != "P1 vs P4" {
		t.Fatalf("got %+v, want P1 and P4 meeting in WR2", got)
	}
}

// A set someone has no player in (a bye, or an empty slot) is no matchup.
func TestMatchupConflictsSkipsSetsWithoutTwoPlayers(t *testing.T) {
	for _, empty := range []int{0, 1} {
		s := played(1, 2)
		s.Slots[empty].Entrant.Participants = nil
		if got := MatchupConflicts([]PastBracket{{Name: "Octagon #1", Sets: []startgg.EventSet{s}}}); len(got) != 0 {
			t.Errorf("slot %d empty: %v", empty, got)
		}
	}
	s := played(1, 2)
	s.Slots = s.Slots[:1]
	if got := MatchupConflicts([]PastBracket{{Sets: []startgg.EventSet{s}}}); len(got) != 0 {
		t.Errorf("one slot: %v", got)
	}
}

// Saving a conflict dates it, unless it already has a date.
func TestSaveConflictDatesIt(t *testing.T) {
	useTempConfig(t)
	then := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dated := conflictWith("dated", 0)
	dated.Created = &then
	if err := SaveConflict(dated); err != nil {
		t.Fatal(err)
	}
	if err := SaveConflict(conflictWith("new", 0)); err != nil {
		t.Fatal(err)
	}
	got := mustRead(t, ConflictFile)
	if len(got) != 2 || got[0].Created == nil || !got[0].Created.Equal(then) || got[1].Created == nil || time.Since(*got[1].Created) > time.Minute {
		t.Errorf("saved %+v", got)
	}
}

// Reading conflicts leaves the file alone when none have expired, and says
// when it can't read it.
func TestGetConflictsWritesOnlyToPrune(t *testing.T) {
	useTempConfig(t)
	mustWrite(t, ConflictFile, conflictWith("forever", 0))
	path := config.GetConfigPath() + ConflictFile
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	GetConflicts(nil)
	if info, err := os.Stat(path); err != nil || info.ModTime().After(old.Add(time.Second)) {
		t.Errorf("rewrote the file with nothing expired: %v, %v", info.ModTime(), err)
	}

	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	if err := os.WriteFile(path, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := GetConflicts(nil); len(got) != 0 {
		t.Errorf("got %v from a broken file", got)
	}
	if !strings.Contains(logs.String(), "Ignoring saved conflicts") {
		t.Errorf("logged %q, want the error", logs.String())
	}
}
