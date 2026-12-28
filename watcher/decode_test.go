package watcher

import (
	"testing"
	"time"

	"github.com/AaronLieb/octagon/hud"
)

// feed gives a decoder a read every 200 ms: each a list of guesses.
func feed(d *decoder, at time.Time, reads ...[]hud.Guess) time.Time {
	for _, r := range reads {
		d.add(at, r)
		at = at.Add(200 * time.Millisecond)
	}
	return at
}

func sureRead(p int) []hud.Guess { return []hud.Guess{{Percent: p, P: 1}} }

func repeat(n int, r []hud.Guess) [][]hud.Guess {
	out := make([][]hud.Guess, n)
	for i := range out {
		out[i] = r
	}
	return out
}

func TestDecoder(t *testing.T) {
	tests := []struct {
		name      string
		reads     [][]hud.Guess
		from, to  int
		estimated bool
	}{
		{
			name:  "reads it's sure of",
			reads: [][]hud.Guess{sureRead(0), sureRead(0), sureRead(20), sureRead(35), sureRead(50)},
			from:  0, to: 50,
		},
		{
			// SS203 at 1:01: 121% read as "1", sure, for seconds, then unsure
			// reads with the truth among their guesses.
			name: "a misread it's sure of, then the truth among guesses",
			reads: append(append(append(
				repeat(30, sureRead(100)),
				repeat(10, sureRead(121))...),
				repeat(30, sureRead(1))...),
				[]hud.Guess{{1, 0.4}, {131, 0.3}, {31, 0.2}},
				[]hud.Guess{{31, 0.5}, {141, 0.3}},
				[]hud.Guess{{15, 0.6}, {155, 0.3}},
				[]hud.Guess{{166, 0.6}, {66, 0.2}},
			),
			from: 121, to: 166, estimated: true,
		},
		{
			// SS203 at 14:17: 69.0% read as 690 for 6 s, after a stock's
			// worth of reads.
			name:  "a decimal read as a digit",
			reads: append(append(append(repeat(100, sureRead(30)), repeat(20, sureRead(60))...), repeat(30, sureRead(690))...), sureRead(74)),
			from:  69, to: 74, // 690 is 69.0
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d decoder
			feed(&d, t0, tt.reads...)
			s, estimated := d.end(time.Time{})
			if !s.On || s.To != tt.to || estimated != tt.estimated {
				t.Errorf("ended at %d%% (estimated %v), want %d%% (estimated %v)", s.To, estimated, tt.to, tt.estimated)
			}
			if s.From != tt.from {
				t.Errorf("string from %d%%, want %d%%: %v", s.From, tt.from, d.pathForTest())
			}
		})
	}
}

// The reads after the percent goes at a KO are the respawn's.
func TestDecoderEndsAtTheKO(t *testing.T) {
	var d decoder
	at := feed(&d, t0, repeat(20, sureRead(90))...)
	d.hidden(at)
	ko := at
	feed(&d, at.Add(time.Second), sureRead(26), sureRead(0), sureRead(0))
	if s, _ := d.end(ko); s.To != 90 {
		t.Errorf("KO at %d%%, want 90%%", s.To)
	}
}

func (d *decoder) pathForTest() []int {
	v := 0
	for p := range d.cost {
		if d.cost[p] < d.cost[v] {
			v = p
		}
	}
	path := make([]int, len(d.times))
	for i := len(path) - 1; i >= 0; i-- {
		path[i] = v
		if i > 0 {
			v = int(d.back[i][v])
		}
	}
	return path
}
