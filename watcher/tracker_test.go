package watcher

import (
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

func run(frames []frame) []Event {
	var tr Tracker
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
		spikes bool // compare spikes too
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
				start, long, {3, 40, 2, 0, 3}, {3, 60, 1, 30, 3}, {3, 90, 1, 120, 3},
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
			events := run(tt.frames)
			if got := kinds(events, tt.spikes); !equal(got, tt.want) {
				t.Fatalf("events = %v, want %v (%+v)", got, tt.want, events)
			}
			if tt.check != nil {
				tt.check(t, events)
			}
		})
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
