package awards

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// games makes a set between p and q from who won each game, like "qpp": q won
// game 1, then p won two.
func games(p, q, winners string, round int) Set {
	a, b := strings.Count(winners, "p"), strings.Count(winners, "q")
	s := play(p, q, a, b, 0)
	s.Round = round
	// Listed last game first, since start.gg doesn't promise an order.
	for i := len(winners) - 1; i >= 0; i-- {
		winner := "e" + p
		if winners[i] == 'q' {
			winner = "e" + q
		}
		s.Games = append(s.Games, Game{Order: i + 1, Winner: winner})
	}
	return s
}

func TestComebacksAndDeciders(t *testing.T) {
	ts := regulars(10, func(i int) []Set {
		return []Set{
			games("1", "2", "qpp", 1),   // best-of-3 LWW: P1 came back, in a deciding game 3
			games("3", "4", "pp", 1),    // P4 was behind, and lost
			games("5", "6", "qqppp", 1), // best-of-5 LLWWW: P5 reverse swept, in a deciding game 5
			games("3", "5", "pqpp", 1),  // best-of-5 1-1 after two: nobody was behind
			games("6", "3", "qppp", 1),  // best-of-5 LWWW: losing only game 1 isn't behind
			games("2", "6", "qqq", 1),   // best-of-5 LLL: P2 was behind, and lost
		}
	})
	st := Compute(ts, DefaultOptions)
	for id, want := range map[string][4]int{
		"1": {10, 10, 10, 10}, "2": {0, 10, 10, 0}, "3": {0, 0, 0, 0}, "4": {0, 10, 0, 0}, "5": {10, 10, 10, 10}, "6": {0, 0, 10, 0},
	} {
		p := st.Players[id]
		if got := [4]int{p.Comebacks, p.Behind, p.Deciders, p.DecidersWon}; got != want {
			t.Errorf("P%s comebacks, behind, deciders, won = %v, want %v", id, got, want)
		}
	}
	if got := tags(st.ComebackKids()); got != "P1 P5 P2 P4" {
		t.Errorf("comeback kids = %s, want P1 and P5 (every time), then P2 and P4 (never)", got)
	}
	opts := DefaultOptions
	opts.MinComebackSets = 11
	if got := st.Players["1"].ComebackRate(); got != 1 {
		t.Errorf("P1's comeback rate = %v", got)
	}
	if got := Compute(ts, opts).ComebackKids(); len(got) != 0 {
		t.Errorf("with 11 sets needed, comeback kids = %s, want nobody", tags(got))
	}
	if got := tags(st.ClutchPlayers()); got != "P1 P5 P2 P6" {
		t.Errorf("clutch = %s", got)
	}
}

func TestLosersRuns(t *testing.T) {
	ts := regulars(10, nil)
	// At Octagon 3, P1 wins three losers sets in singles, and two in redemption:
	// that is a run of 3, not 5. Winners and grand finals sets don't count.
	ts[2].Events = []Event{
		{Kind: Singles, Sets: []Set{games("1", "2", "pp", -1), games("1", "3", "pp", -2), games("1", "4", "pp", -3), games("1", "5", "pp", 4), games("6", "1", "pp", -4)}},
		{Kind: Redemption, Sets: []Set{games("1", "2", "pp", -1), games("1", "3", "pp", -2)}},
	}
	// At Octagon 5, P2 wins four in redemption.
	ts[4].Events = append(ts[4].Events, Event{Kind: Redemption, Sets: []Set{
		games("2", "3", "pp", -1), games("2", "4", "pp", -2), games("2", "5", "pp", -3), games("2", "6", "pp", -4)}})
	st := Compute(ts, DefaultOptions)
	if got := st.Players["1"].BestLosersRun; got != (LosersRun{Wins: 3, Octagon: 3, Kind: Singles}) {
		t.Errorf("P1's run = %+v", got)
	}
	if got := tags(st.LosersRuns()); got != "P2 P1 P6" {
		t.Errorf("losers runs = %s", got)
	}
}

func TestMostImproved(t *testing.T) {
	// P1 and P2 come to 20 Octagons. P1 loses every set at the first ten and
	// wins every one at the last ten; P2 always wins. P3 comes to 14.
	var ts []Tournament
	for i := 1; i <= 20; i++ {
		first := play("2", "1", 2, 0, 3)
		if i > 10 {
			first = play("1", "2", 2, 0, 3)
		}
		sets := []Set{first, play("2", "4", 2, 0, 3)}
		if i <= 14 {
			sets = append(sets, play("3", "4", 2, 0, 3))
		}
		ts = append(ts, octagon(i, sets))
	}
	st := Compute(ts, DefaultOptions)
	got := st.MostImproved()
	var out []string
	for _, imp := range got {
		out = append(out, fmt.Sprintf("%s %.0f>%.0f", imp.Player.Tag, 100*imp.First, 100*imp.Last))
	}
	if want := "P1 0>100 P4 0>0 P2 100>50"; strings.Join(out, " ") != want {
		t.Errorf("most improved = %v, want %s", out, want)
	}
}

func TestCharacterPopularity(t *testing.T) {
	const mario, fox, pikachu = 1293, 1286, 1302
	var sets []Set
	twice := func(p, q string, pc, qc int) {
		sets = append(sets, play(p, q, 2, 0, 3, [2]int{pc, qc}), play(p, q, 2, 0, 3, [2]int{pc, qc}))
	}
	twice("1", "2", mario, mario)
	twice("3", "4", mario, fox)
	twice("3", "4", mario, fox)
	twice("5", "6", pikachu, random)
	sets = append(sets, play("6", "1", 2, 0, 3, [2]int{pikachu, fox})) // one set each: doesn't count
	st := Compute([]Tournament{octagon(1, sets)}, DefaultOptions)

	chars := st.Characters()
	if len(chars) != 3 || chars[0].Character != mario || len(chars[0].Players) != 3 || chars[0].Players[0].Tag != "P3" {
		t.Fatalf("characters = %+v, want Mario first with 3 players, P3 the most", chars)
	}
	rare := st.RarestCharacters()
	if len(rare) != 2 || rare[0].Character != fox || rare[1].Character != pikachu || rare[0].Players[0].Tag != "P4" {
		t.Errorf("rarest = %+v, want Fox (P4, 4 sets) then Pikachu (P5)", rare)
	}
}

func TestLongestSets(t *testing.T) {
	start := time.Date(2026, 1, 6, 19, 0, 0, 0, time.UTC)
	timed := func(s Set, d time.Duration) Set {
		s.StartedAt, s.CompletedAt = start, start.Add(d)
		return s
	}
	ts := regulars(10, func(i int) []Set {
		return []Set{
			timed(play("1", "2", 3, 2, 5), 30*time.Minute),
			timed(play("3", "4", 3, 0, 5), 10*time.Minute),
			timed(play("1", "3", 2, 1, 3), 50*time.Minute), // best-of-3: doesn't count
			timed(play("4", "5", 3, 1, 5), 0),              // reported without being started
			timed(play("5", "6", 3, 1, 5), 12*time.Hour),   // left open
			play("6", "1", 3, 0, 5),                        // no times
		}
	})
	st := Compute(ts, DefaultOptions)
	if p := st.Players["1"]; p.TimedBo5s != 10 || p.AverageBo5() != 30*time.Minute {
		t.Errorf("P1: %d sets, %v on average", p.TimedBo5s, p.AverageBo5())
	}
	if got := tags(st.LongestSets()); got != "P1 P2 P3 P4" {
		t.Errorf("longest sets = %s, want P1 and P2 (30 min), then P3 and P4 (10 min); P5 and P6 have no believable times", got)
	}
}
