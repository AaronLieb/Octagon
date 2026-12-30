package watcher

import (
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/hud"
)

// frame is the HUD for a stretch of seconds: each side's percent and stocks,
// -1 for hidden.
type frame struct {
	seconds        float64
	p0, s0, p1, s1 int
}

var hidden = frame{p0: -1, s0: -1, p1: -1, s1: -1}

func run(frames []frame, timer time.Duration) []Event {
	tr := Tracker{Timer: timer}
	var events []Event
	at := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	for _, f := range frames {
		for range int(f.seconds * 5) { // 5 frames a second
			r := hud.Reading{
				{Percent: f.p0, Stocks: f.s0, PercentSure: 1, StocksSure: 1},
				{Percent: f.p1, Stocks: f.s1, PercentSure: 1, StocksSure: 1},
			}
			events = append(events, tr.Add(at, r)...)
			at = at.Add(200 * time.Millisecond)
		}
	}
	return events
}

func with(f frame, seconds float64) frame {
	f.seconds = seconds
	return f
}

// kinds lists the events' kinds, leaving out spikes unless asked: the
// made-up games here jump many percent at once.
func kinds(events []Event, spikes bool) []EventKind {
	var out []EventKind
	for _, e := range events {
		if e.Kind != Spike || spikes {
			out = append(out, e.Kind)
		}
	}
	return out
}

func TestTracker(t *testing.T) {
	start := frame{2, 0, 3, 0, 3}
	long := frame{80, 5, 3, 5, 3} // real games last minutes
	tests := []struct {
		name   string
		frames []frame
		want   []EventKind
		spikes bool          // compare spikes too
		timer  time.Duration // the game clock
		check  func(t *testing.T, events []Event)
	}{
		{
			name: "a game won without losing a stock",
			frames: []frame{
				with(hidden, 3), start, long,
				{5, 30, 3, 20, 3}, {3, 0, 3, 0, 2}, {5, 50, 3, 80, 2},
				{3, 50, 3, 0, 1}, {5, 90, 3, 60, 1}, {2, 95, 3, -1, 0},
				with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, GameWon},
			check: func(t *testing.T, events []Event) {
				won := events[len(events)-1]
				if won.Side != 0 || won.Stocks != 3 {
					t.Errorf("won by side %d with %d stocks, want side 0 with 3", won.Side, won.Stocks)
				}
			},
		},
		{
			name: "a last KO with the icon still read is won by who stayed",
			frames: []frame{
				start, long, {3, 40, 3, 0, 2}, {3, 60, 3, 0, 1}, {3, 90, 3, 120, 1},
				{2, 95, 3, -1, 1}, with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, GameWon},
			check: func(t *testing.T, events []Event) {
				if won := events[len(events)-1]; won.Side != 0 {
					t.Errorf("won by side %d, want 0", won.Side)
				}
			},
		},
		{
			name: "a last KO with the empty percent misread is won by who stayed",
			frames: []frame{
				start, long, {3, 40, 3, 0, 3}, {1, -1, 3, 0, 3}, {3, 0, 2, 0, 3},
				{3, 60, 2, 30, 3}, {1, -1, 2, 30, 3}, {3, 0, 1, 30, 3}, {3, 90, 1, 120, 3},
				{2, 2, -1, 120, 3}, with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, GameWon},
			check: func(t *testing.T, events []Event) {
				if won := events[len(events)-1]; won.Side != 1 {
					t.Errorf("won by side %d, want 1", won.Side)
				}
			},
		},
		{
			// SS203 1:33:02: Captain Falcon's stocks read 1 for a second
			// at a steady 38%.
			name: "a stock icon misread while the percent stays shown isn't a stock lost",
			frames: []frame{
				start, long, {3, 38, 3, 20, 3}, {1.2, 38, 2, 20, 3}, {3, 38, 3, 20, 3},
				{1, 38, 3, -1, 3}, {3, 38, 3, 0, 2}, {1, 38, 3, -1, 2}, {3, 38, 3, 0, 1},
				{3, 50, 3, 90, 1}, {2, 55, 3, -1, 1}, with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, GameWon},
			check: func(t *testing.T, events []Event) {
				for _, e := range events[1:4] {
					if e.Side != 1 {
						t.Errorf("side %d lost a stock at %s, want only side 1", e.Side, e.At.Format("15:04:05.0"))
					}
				}
				if won := events[len(events)-1]; won.Side != 0 || won.Stocks != 3 {
					t.Errorf("won by side %d with %d stocks, want side 0 with 3", won.Side, won.Stocks)
				}
			},
		},
		{
			name: "both on a last stock when time runs out is unclear",
			frames: []frame{
				start, {3, 0, 2, 0, 2}, {3, 0, 1, 0, 1}, {3, 90, 1, 120, 1}, with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, StockLost, Unclear},
		},
		{
			name: "a game reset by taking stocks is unclear",
			frames: []frame{
				start, {10, 0, 2, 0, 2}, {10, 0, 1, 0, 1}, {10, 0, 1, -1, 0}, with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, StockLost, StockLost, Unclear},
		},
		{
			name: "a timeout is unclear",
			frames: []frame{
				start, {5, 30, 3, 20, 3}, {3, 0, 2, 40, 3}, {5, 80, 2, 120, 3},
				with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, Unclear},
		},
		{
			// The game starts 1 s in, so its clock runs out 7:02.3 later, at 423.3 s.
			name: "on time, more stocks wins",
			frames: []frame{
				start, {100, 50, 3, 40, 3}, {2, 0, 2, 40, 3}, {319.6, 80, 2, 120, 3}, with(hidden, 5),
			},
			timer: 7 * time.Minute,
			want:  []EventKind{GameStarted, StockLost, GameWon},
			check: wonOnTime(1, 3, 2),
		},
		{
			name:   "on time with as many stocks, the lower percent wins",
			frames: []frame{start, {421.6, 80, 3, 120, 3}, with(hidden, 5)},
			timer:  7 * time.Minute,
			want:   []EventKind{GameStarted, GameWon},
			check:  wonOnTime(0, 3, 3),
		},
		{
			name: "sudden death doesn't count",
			frames: []frame{
				start, {421.6, 120, 3, 80, 3}, with(hidden, 2), {5, 300, 1, 300, 1}, {2, 300, 1, -1, 0}, with(hidden, 5),
			},
			timer: 7 * time.Minute,
			want:  []EventKind{GameStarted, GameWon},
			check: wonOnTime(1, 3, 3),
		},
		{
			name:   "on time with the same stocks and percent is unclear",
			frames: []frame{start, {421.6, 80, 3, 80, 3}, with(hidden, 5)},
			timer:  7 * time.Minute,
			want:   []EventKind{GameStarted, Unclear},
		},
		{
			name:   "a quit before the clock runs out is unclear",
			frames: []frame{start, {300, 80, 3, 120, 3}, with(hidden, 5)},
			timer:  7 * time.Minute,
			want:   []EventKind{GameStarted, Unclear},
		},
		{
			name:   "ending long after the clock, as after a pause, is unclear",
			frames: []frame{start, {460, 80, 3, 120, 3}, with(hidden, 5)},
			timer:  7 * time.Minute,
			want:   []EventKind{GameStarted, Unclear},
		},
		{
			// Their stock icon only goes when they respawn.
			name:   "on time just after a KO is unclear",
			frames: []frame{start, {419.6, 80, 2, 120, 2}, {2, 80, 2, -1, 2}, with(hidden, 5)},
			timer:  7 * time.Minute,
			want:   []EventKind{GameStarted, StockLost, StockLost, Unclear},
			check: func(t *testing.T, events []Event) {
				if r := events[len(events)-1].Reason; !strings.Contains(r, "knocked out") {
					t.Errorf("reason %q", r)
				}
			},
		},
		{
			name:   "joining a game halfway starts nothing",
			frames: []frame{{5, 50, 2, 80, 1}, {3, 0, 2, 80, 0}, with(hidden, 5)},
			want:   nil,
		},
		{
			name:   "sudden death at 300% is not a game",
			frames: []frame{{5, 300, 1, 300, 1}, {2, 300, 1, -1, 0}, with(hidden, 5)},
			want:   nil,
		},
		{
			name: "one misread frame takes no stock",
			frames: []frame{
				start, long, {2, 30, 3, 20, 3}, {0.2, 30, 1, 20, 3}, {2, 30, 3, 20, 3},
				{2, 0, 2, 40, 3}, {2, 0, 1, 40, 3}, {2, -1, 0, 40, 3}, with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, GameWon},
		},
		{
			name: "the HUD going for a moment doesn't end the game",
			frames: []frame{
				start, long, {2, 30, 3, 20, 3}, with(hidden, 1.5), {2, 30, 3, 20, 3},
				{2, 0, 2, 40, 3}, {2, 0, 1, 40, 3}, {2, -1, 0, 40, 3}, with(hidden, 5),
			},
			want: []EventKind{GameStarted, StockLost, StockLost, StockLost, GameWon},
		},
		{
			name: "a fast rise is a spike",
			frames: []frame{
				start, {2, 10, 3, 0, 3}, {0.4, 30, 3, 0, 3}, {0.4, 55, 3, 0, 3}, {2, 60, 3, 0, 3},
			},
			want:   []EventKind{GameStarted, Spike},
			spikes: true,
			check: func(t *testing.T, events []Event) {
				if s := events[1]; s.Side != 0 || s.From != 10 || s.To < 50 {
					t.Errorf("spike = side %d, %d to %d; want side 0 from 10", s.Side, s.From, s.To)
				}
			},
		},
		{
			name: "a KO and respawn is no spike",
			frames: []frame{
				start, {3, 30, 3, 0, 3}, {3, 60, 3, 0, 3}, {3, 90, 3, 0, 3}, {3, 120, 3, 0, 3},
				{1, 0, 2, 0, 3}, {2, 10, 2, 0, 3},
			},
			want:   []EventKind{GameStarted, StockLost},
			spikes: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := run(tt.frames, tt.timer)
			if got := kinds(events, tt.spikes); !equal(got, tt.want) {
				t.Fatalf("events = %v, want %v (%+v)", got, tt.want, events)
			}
			if tt.check != nil {
				tt.check(t, events)
			}
		})
	}
}

// wonOnTime checks the last event is a game won on time by side, with
// stocks left, against the loser's loserStocks.
func wonOnTime(side, stocks, loserStocks int) func(*testing.T, []Event) {
	return func(t *testing.T, events []Event) {
		t.Helper()
		e := events[len(events)-1]
		if !e.OnTime || e.Side != side || e.Stocks != stocks || e.LoserStocks != loserStocks {
			t.Errorf("won %+v; want on time by side %d, %d stocks to %d", e, side, stocks, loserStocks)
		}
	}
}

func equal(a, b []EventKind) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// vs is the VS screen naming two fighters, then the game starting.
func vs(tr *Tracker, at time.Time, left, right string, frames int) []Event {
	var events []Event
	off := hud.Side{Percent: -1, Stocks: -1, PercentSure: 1, StocksSure: 1}
	for range frames {
		l, r := off, off
		l.Name, l.NameSure = left, 1
		r.Name, r.NameSure = right, 1
		events = append(events, tr.Add(at, hud.Reading{l, r})...)
		at = at.Add(200 * time.Millisecond)
	}
	for range 25 { // the stage loads
		events = append(events, tr.Add(at, hud.Reading{off, off})...)
		at = at.Add(200 * time.Millisecond)
	}
	in := hud.Side{Percent: 0, Stocks: 3, PercentSure: 1, StocksSure: 1}
	for range 10 {
		events = append(events, tr.Add(at, hud.Reading{in, in})...)
		at = at.Add(200 * time.Millisecond)
	}
	return events
}

func TestTrackerNamesFighters(t *testing.T) {
	at := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		left, right string
		frames      int
		want        [2]int
	}{
		{"both named", "PALUTENA", "GRENINJA", 10, [2]int{1316, 1289}},
		{"a costume's own name", "LARRY", "ENDERMAN", 10, [2]int{1272, 1766}},
		{"too briefly to count", "PALUTENA", "GRENINJA", 2, [2]int{}},
		{"a Mii, taken to be a Brawler", "1332", "GRENINJA", 10, [2]int{1311, 1289}},
		{"Roy, taken to be Fire Emblem's", "ROY", "GRENINJA", 10, [2]int{1326, 1289}},
		{"a name that's no fighter's", "PALUTENA", "BOB", 10, [2]int{}},
		{"no VS screen", "", "", 10, [2]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tr Tracker
			events := vs(&tr, at, tt.left, tt.right, tt.frames)
			if len(events) != 1 || events[0].Kind != GameStarted {
				t.Fatalf("events = %+v, want a game started", events)
			}
			if got := events[0].Characters; got != tt.want {
				t.Errorf("characters = %v, want %v", got, tt.want)
			}
		})
	}
}

// The fighters named before one game aren't the next game's.
func TestTrackerForgetsFighters(t *testing.T) {
	var tr Tracker
	at := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	vs(&tr, at, "PALUTENA", "GRENINJA", 10)
	off := hud.Side{Percent: -1, Stocks: -1, PercentSure: 1, StocksSure: 1}
	at = at.Add(2 * time.Minute)
	for range 30 { // the game ends
		tr.Add(at, hud.Reading{off, off})
		at = at.Add(200 * time.Millisecond)
	}
	events := vs(&tr, at, "", "", 10)
	if len(events) == 0 || events[len(events)-1].Kind != GameStarted || events[len(events)-1].Characters != [2]int{} {
		t.Errorf("events = %+v, want a game started without characters", events)
	}
}

func TestTrackerButtonCheck(t *testing.T) {
	start := frame{2, 0, 3, 0, 3}
	// The left player takes their own stocks, at 0%, and the right wins.
	lastKO := []frame{{2, -1, -1, 0, 3}, with(hidden, 5)}
	tests := []struct {
		name   string
		frames []frame
		kind   EventKind
		want   bool
	}{
		{"stocks taken at 0% in a short game", []frame{start, {10, 0, 2, 0, 3}, {10, 0, 1, 0, 3}}, Unclear, true},
		{"under 90 s is still a button check", []frame{start, {30, 0, 2, 0, 3}, {30, 0, 1, 0, 3}, {15, 0, 1, 0, 3}}, GameWon, true},
		{"over 90 s is a game", []frame{start, {40, 0, 2, 0, 3}, {40, 0, 1, 0, 3}, {10, 0, 1, 0, 3}}, GameWon, false},
		{"most stocks lost after taking damage", []frame{start, {5, 40, 3, 0, 3}, {10, 0, 2, 0, 3}, {5, 50, 2, 0, 3}, {10, 0, 1, 0, 3}}, Unclear, false},
		{"one of three lost with damage", []frame{start, {5, 40, 3, 0, 3}, {10, 0, 2, 0, 3}, {10, 0, 1, 0, 3}}, Unclear, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := run(append(tt.frames, lastKO...), 0)
			end := events[len(events)-1]
			if end.Kind != tt.kind || end.ButtonCheck != tt.want {
				t.Errorf("ended with %v, button check %v; want %v, %v (%s)", end.Kind, end.ButtonCheck, tt.kind, tt.want, end.Reason)
			}
		})
	}
}

func TestTrackerFollowsTheStringBeforeAStock(t *testing.T) {
	start := frame{2, 0, 3, 0, 3}
	long := frame{80, 5, 3, 5, 3}
	events := run([]frame{
		start, long,
		// Hits 3 s apart from 5%, as a player launched comes back and is
		// hit again, then the KO: the percent goes, and the icon with it at
		// the respawn.
		{3, 5, 3, 30, 3}, {3, 5, 3, 62, 3}, {1, 5, 3, 90, 3}, {6, 5, 3, -1, 3}, {3, 5, 3, 0, 2},
		// Hit to 30%, then they hit back: the string that takes the stock
		// starts from 30%.
		{1, 5, 3, 30, 2}, {1, 20, 3, 30, 2}, {1, 20, 3, 70, 2}, {6, 20, 3, -1, 2}, {3, 20, 3, 0, 1},
		// Hit to 50%, then 9 s later the KO, alone: no string before it.
		{1, 20, 3, 50, 1}, {9, 20, 3, 50, 1}, {6, 20, 3, -1, 1}, {3, 20, 3, 0, 0},
	}, 0)
	var lost []Event
	for _, e := range events {
		if e.Kind == StockLost {
			lost = append(lost, e)
		}
	}
	if len(lost) != 3 {
		t.Fatalf("stocks lost: %+v", lost)
	}
	for i, want := range []struct {
		from, to int
		took     time.Duration
	}{{5, 90, 6 * time.Second}, {30, 70, 0}, {50, 50, 0}} {
		s := lost[i].String
		took := s.Last.Sub(s.Start)
		if !s.On || s.From != want.from || s.To != want.to || took < want.took-500*time.Millisecond || took > want.took+500*time.Millisecond {
			t.Errorf("stock %d: string %+v (%s), want %d%% to %d%% in about %s", i+1, s, took, want.from, want.to, want.took)
		}
		// The KO was when the percent went, 6 s before the respawn.
		if gap := lost[i].At.Sub(s.KO); gap < 5*time.Second || gap > 7*time.Second {
			t.Errorf("stock %d: KO %s before the stock was counted, want about 6 s: when the percent went", i+1, gap)
		}
	}
}

// Misreads seen on Scrims Showdown 203 that gave replays a KO at 1% to 5%.
func TestTrackerStringsIgnoreMisreads(t *testing.T) {
	start := frame{2, 0, 3, 0, 3}
	long := frame{80, 5, 3, 5, 3}
	tests := []struct {
		name     string
		frames   []frame
		from, to int // the string of the second stock the right side loses
		first    int // the first stock's KO percent, if checked
	}{
		{
			// 1:01: Greninja's 121% and up read as "1", sure, for 6 s.
			name: "a percent over 100 read as its first digit",
			frames: []frame{
				{1, 5, 3, 100, 3}, {1, 5, 3, 121, 3}, {4, 5, 3, 1, 3}, {1, 5, 3, 5, 3}, {1, 5, 3, 15, 3}, {1, 5, 3, 149, 3}, {6, 5, 3, -1, 3}, {3, 5, 3, 0, 2},
				{1, 5, 3, 40, 2}, {1, 5, 3, 90, 2}, {6, 5, 3, -1, 2}, {3, 5, 3, 0, 1},
			},
			from: 0, to: 90, first: 149,
		},
		{
			// 18:55: a respawn read "2", then "0".
			name: "a respawn read as 2, then 0",
			frames: []frame{
				{1, 5, 3, 115, 3}, {1, 5, 3, -1, 3}, {1, 5, 3, 2, 2}, {2, 5, 3, 0, 2},
				{1, 5, 3, 30, 2}, {1, 5, 3, 80, 2}, {6, 5, 3, -1, 2}, {3, 5, 3, 0, 1},
			},
			from: 0, to: 80,
		},
		{
			// 40:24: an 18% read as "1" with no KO.
			name: "a low percent read lower, with no KO",
			frames: []frame{
				{1, 5, 3, 100, 3}, {6, 5, 3, -1, 3}, {3, 5, 3, 0, 2},
				{1, 5, 3, 18, 2}, {1, 5, 3, 1, 2}, {1, 5, 3, 24, 2}, {1, 5, 3, 60, 2}, {6, 5, 3, -1, 2}, {3, 5, 3, 0, 1},
			},
			from: 0, to: 60,
		},
		{
			// 14:17: Palutena's 69.0% read as 690 for 6 s (9 here, longer than a string's gaps), after a second unread.
			name: "a percent read with its decimal as a digit",
			frames: []frame{
				{1, 5, 3, 100, 3}, {6, 5, 3, -1, 3}, {3, 5, 3, 0, 2},
				{1, 5, 3, 67, 2}, {1, 5, 3, -1, 2}, {9, 5, 3, 690, 2}, {1, 5, 3, 74, 2}, {1, 5, 3, 80, 2}, {6, 5, 3, -1, 2}, {3, 5, 3, 0, 1},
			},
			from: 69, to: 80, // 690 is 69.0
		},
		{
			// 36:02: a fresh stock's first percent read as 182.
			name: "a wrong first read, which later reads correct",
			frames: []frame{
				{1, 5, 3, 100, 3}, {6, 5, 3, -1, 3}, {3, 5, 3, 0, 2},
				{1, 5, 3, 182, 2}, {12, 5, 3, 30, 2}, {1, 5, 3, 60, 2}, {6, 5, 3, -1, 2}, {3, 5, 3, 0, 1},
			},
			from: 30, to: 60,
		},
		{
			name: "a percent read far too high for a frame",
			frames: []frame{
				{1, 5, 3, 100, 3}, {6, 5, 3, -1, 3}, {3, 5, 3, 0, 2},
				{1, 5, 3, 20, 2}, {0.6, 5, 3, 180, 2}, {1, 5, 3, 45, 2}, {6, 5, 3, -1, 2}, {3, 5, 3, 0, 1},
			},
			from: 0, to: 45,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := run(append([]frame{start, long}, tt.frames...), 0)
			var lost []Event
			for _, e := range events {
				if e.Kind == StockLost && e.Side == 1 {
					lost = append(lost, e)
				}
			}
			if len(lost) != 2 {
				t.Fatalf("right lost %d stocks, want 2: %v", len(lost), kinds(events, false))
			}
			if s := lost[0].String; tt.first != 0 && s.To != tt.first {
				t.Errorf("first stock taken at %d%%, want %d%%", s.To, tt.first)
			}
			if s := lost[1].String; !s.On || s.From != tt.from || s.To != tt.to {
				t.Errorf("second stock's string = %d%% to %d%%, want %d%% to %d%%", s.From, s.To, tt.from, tt.to)
			}
		})
	}
}

func TestMisplacedAs(t *testing.T) {
	tests := []struct {
		read, percent int
		want          bool
	}{
		{1, 133, true},    // 133 read as its first digit
		{13, 133, true},   // and as its first two
		{15, 152, true},   // 15x
		{690, 69, true},   // 69.0 with the decimal as a digit
		{182, 18, true},   // 18.2
		{30, 182, false},  // a real percent below a wrong one
		{5, 121, false},   // 5x isn't 121
		{0, 120, false},   // a respawn
		{125, 121, false}, // a hit
		{40, 30, false},
	}
	for _, tt := range tests {
		if got := misplacedAs(tt.read, tt.percent); got != tt.want {
			t.Errorf("misplacedAs(%d, %d) = %v, want %v", tt.read, tt.percent, got, tt.want)
		}
	}
}

// SS203 3:47: after Palutena's last KO at 101%, Greninja's 123% stayed up
// for 4 s over a busy background, its digits read unsurely: the game is still
// won, not called a quit.
func TestTrackerLastKOWithTheWinnersDigitsUnsure(t *testing.T) {
	tr := Tracker{Timer: 7 * time.Minute}
	at := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	var events []Event
	add := func(seconds float64, left, right hud.Side) {
		for range int(seconds * 5) {
			events = append(events, tr.Add(at, hud.Reading{left, right})...)
			at = at.Add(200 * time.Millisecond)
		}
	}
	side := func(p, s int, sure float64) hud.Side {
		return hud.Side{Percent: p, Stocks: s, PercentSure: sure, ShownSure: 1, StocksSure: 1}
	}
	gone := hud.Side{Percent: -1, Stocks: -1, PercentSure: 1, ShownSure: 1, StocksSure: 1}
	add(2, side(0, 3, 1), side(0, 3, 1))
	add(80, side(40, 3, 1), side(60, 3, 1))
	for _, s := range []int{2, 1} { // left knocks right down to 1 stock, right left
		add(1, side(80, 3, 1), gone)
		add(3, side(80, 3, 1), side(0, s, 1))
		add(1, gone, side(60, s, 1))
		add(3, side(0, s+1, 1), side(60, s, 1))
	}
	add(5, side(101, 1, 1), side(123, 1, 1))
	// The KO: left's panel empties (its stocks read 0, unsurely); right's
	// 123% stays up, read unsurely.
	emptied := hud.Side{Percent: -1, Stocks: 0, PercentSure: 1, ShownSure: 1, StocksSure: 0.8}
	add(4, emptied, side(123, 1, 0.7))
	add(5, gone, gone)
	won := events[len(events)-1]
	if won.Kind != GameWon || won.Side != 1 || won.Stocks != 1 {
		t.Fatalf("game ended %+v, want won by side 1 with 1 stock", won)
	}
}
