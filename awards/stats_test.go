package awards

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestParseScore(t *testing.T) {
	tests := []struct {
		score string
		a, b  int
		ok    bool
	}{
		{"Alice 3 - TS | Bob 2", 3, 2, true},
		{"A - B 2 - C 1", 2, 1, true},    // a tag with " - " in it
		{"Team 7 2 - Bob 0", 2, 0, true}, // a tag ending in a number
		{"DQ", 0, 0, false},
		{"Alice -1 - Bob 0", 0, 0, false},
		{"A 1 - B 2 - C 3", 0, 0, false}, // could be read two ways
		{"", 0, 0, false},
	}
	for _, tt := range tests {
		a, b, ok := parseScore(tt.score)
		if a != tt.a || b != tt.b || ok != tt.ok {
			t.Errorf("parseScore(%q) = %d, %d, %v; want %d, %d, %v", tt.score, a, b, ok, tt.a, tt.b, tt.ok)
		}
	}
}

// play makes a finished set between players p and q (IDs like "1"), where p
// won a games and q won b. Each game's characters are given as [p's, q's].
func play(p, q string, a, b, bestOf int, chars ...[2]int) Set {
	s := Set{
		ID: fmt.Sprintf("%s-%s-%d-%d", p, q, a, b), State: 3, BestOf: bestOf,
		Score:    fmt.Sprintf("P%s %d - P%s %d", p, a, q, b),
		Entrants: []Entrant{{ID: "e" + p, PlayerID: p, Tag: "P" + p}, {ID: "e" + q, PlayerID: q, Tag: "P" + q}},
		Winner:   "e" + p,
	}
	if b > a {
		s.Winner = "e" + q
	}
	for i, c := range chars {
		s.Games = append(s.Games, Game{Order: i + 1, Characters: map[string]int{"e" + p: c[0], "e" + q: c[1]}})
	}
	return s
}

func octagon(n int, singles []Set, redemption ...Set) Tournament {
	t := Tournament{Number: n, Events: []Event{{Kind: Singles, Sets: singles}}}
	if len(redemption) > 0 {
		t.Events = append(t.Events, Event{Kind: Redemption, Sets: redemption})
	}
	return t
}

func tags(players []*Player) string {
	var out []string
	for _, p := range players {
		out = append(out, p.Tag)
	}
	return strings.Join(out, " ")
}

func TestAttendance(t *testing.T) {
	dq := play("1", "4", 0, 0, 3)
	dq.Score = "DQ"
	ts := []Tournament{
		// P1 plays singles and redemption: one Octagon.
		octagon(1, []Set{play("1", "2", 2, 0, 3), dq}, play("1", "3", 2, 1, 3)),
		octagon(2, []Set{play("2", "3", 2, 0, 3)}),
		// P5 is P1's alternate account.
		octagon(3, []Set{play("5", "2", 2, 0, 3)}),
	}
	opts := DefaultOptions
	opts.Resolve = func(id string) string {
		if id == "5" {
			return "1"
		}
		return id
	}
	st := Compute(ts, opts)
	// Ties are alphabetical, and P1 last played as P5.
	if got := tags(st.MostAttended()); got != "P2 P3 P5" {
		t.Errorf("attendance = %s, want P2 (3), then P3 and P1 as P5 (2); P4 only had a DQ", got)
	}
	if st.Players["1"].Attended != 2 || st.Players["2"].Attended != 3 {
		t.Errorf("P1 %d, P2 %d", st.Players["1"].Attended, st.Players["2"].Attended)
	}
	if _, ok := st.Players["4"]; ok {
		t.Error("a player who only had a DQ counts as attending")
	}
}

// regulars makes Octagons 1 to n, where players 1 to 6 play each other in
// best-of-3s, so they all attend every one.
func regulars(n int, extra func(i int) []Set) []Tournament {
	var ts []Tournament
	for i := 1; i <= n; i++ {
		sets := []Set{play("1", "2", 2, 0, 3), play("3", "4", 2, 0, 3), play("5", "6", 2, 0, 3)}
		if extra != nil {
			sets = append(sets, extra(i)...)
		}
		ts = append(ts, octagon(i, sets))
	}
	return ts
}

func TestGame5Rate(t *testing.T) {
	ts := regulars(10, func(i int) []Set {
		sets := []Set{
			play("1", "2", 3, 2, 5), // game 5 for both
			play("3", "4", 2, 1, 5), // a best-of-3 that went the distance, though start.gg says 5: doesn't count
			play("3", "5", 3, 0, 5), // 3 wins means best-of-5
		}
		if i%2 == 0 {
			sets = append(sets, play("3", "4", 3, 2, 5))
		}
		return sets
	})
	// P7 went to game 5 every time but came only once.
	ts[0].Events[0].Sets = append(ts[0].Events[0].Sets, play("7", "1", 3, 2, 5))
	st := Compute(ts, DefaultOptions)
	got := st.HighestGame5Rate()
	// P1, P2 and P4 always went to game 5; P1 and P2 had more best-of-5s.
	if tags(got) != "P1 P2 P4 P3 P5" {
		t.Fatalf("game 5 = %s, want P1, P2, P4, P3, P5", tags(got))
	}
	if p := st.Players["1"]; p.Bo5Sets != 11 || p.Game5s != 11 {
		t.Errorf("P1: %d of %d", p.Game5s, p.Bo5Sets)
	}
	if p := st.Players["4"]; p.Bo5Sets != 5 || p.Game5s != 5 {
		t.Errorf("P4: %d of %d, want the best-of-3s left out", p.Game5s, p.Bo5Sets)
	}
}

func TestMostCharacters(t *testing.T) {
	ts := regulars(10, func(i int) []Set {
		switch i {
		case 1, 2:
			// P1 plays Mario and Fox in two sets each; Pikachu twice in one set.
			return []Set{play("1", "3", 2, 1, 3, [2]int{1293, 1}, [2]int{1286, 1}, [2]int{1286, 1})}
		case 3:
			return []Set{play("1", "3", 2, 0, 3, [2]int{1302, 1}, [2]int{1302, 1})}
		case 4, 5:
			return []Set{play("1", "3", 2, 0, 3, [2]int{random, 1}, [2]int{random, 1})} // Random isn't a character
		}
		return nil
	})
	st := Compute(ts, DefaultOptions)
	p := st.Players["1"]
	if got := p.Characters(2); len(got) != 2 || p.CharacterSets[1302] != 1 {
		t.Errorf("P1 characters = %v (%v), want two: one set of a character isn't enough", got, p.CharacterSets)
	}
	if got := tags(st.MostCharacters()); got != "P1 P3" {
		t.Errorf("most characters = %s", got)
	}
}

func TestHeatedRivalries(t *testing.T) {
	ts := regulars(10, func(i int) []Set {
		return []Set{
			play("2", "3", 3, 2, 5), // P2 vs P3: 10 sets, 50 games, but P2 wins all
			map[bool]Set{true: play("4", "5", 2, 1, 3), false: play("5", "4", 2, 1, 3)}[i%2 == 0], // even: 30 games
			map[bool]Set{true: play("1", "6", 2, 0, 3), false: play("6", "1", 2, 1, 3)}[i <= 7],   // 7 of 10: just allowed
		}
	})
	// P7 and P1 are even, with many games, but P7 came once.
	for range 5 {
		ts[0].Events[0].Sets = append(ts[0].Events[0].Sets, play("7", "1", 3, 2, 5), play("1", "7", 3, 2, 5))
	}
	st := Compute(ts, DefaultOptions)
	got := st.HeatedRivalries()
	var names []string
	for _, r := range got {
		names = append(names, fmt.Sprintf("%s-%s:%d", r.Players[0].Tag, r.Players[1].Tag, r.Games))
	}
	// P1 vs P2 (10 sets, 2-0 every time) is lopsided, like P2 vs P3.
	if want := "P4-P5:30 P1-P6:23"; strings.Join(names, " ") != want {
		t.Errorf("rivalries = %v, want %s", names, want)
	}
}

func TestWriteRanksTies(t *testing.T) {
	ts := regulars(10, nil)
	ts = append(ts, octagon(11, []Set{play("1", "2", 2, 0, 3)}))
	var out bytes.Buffer
	Compute(ts, DefaultOptions).Write(&out, Report{Top: 3, Rivalries: 3, First: 1, Last: 11})
	text := out.String()
	// P1 and P2 tie for first; the rest tie for third, and all are listed.
	if !strings.Contains(text, "1. P1: 11\n1. P2: 11\n3. P3: 10\n3. P4: 10\n3. P5: 10\n3. P6: 10\n\n") {
		t.Errorf("attendance:\n%s", text)
	}
	if !strings.Contains(text, "## Highest game 5 rate") || !strings.Contains(text, "Nobody qualifies.") {
		t.Errorf("no best-of-5 sets, so nobody qualifies:\n%s", text)
	}
}
