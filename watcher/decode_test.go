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
				[]hud.Guess{{Percent: 1, P: 0.4}, {Percent: 131, P: 0.3}, {Percent: 31, P: 0.2}},
				[]hud.Guess{{Percent: 31, P: 0.5}, {Percent: 141, P: 0.3}},
				[]hud.Guess{{Percent: 15, P: 0.6}, {Percent: 155, P: 0.3}},
				[]hud.Guess{{Percent: 166, P: 0.6}, {Percent: 66, P: 0.2}},
			),
			from: 100, to: 166, estimated: true, // all one string: 100% at 0:57 to the KO
		},
		{
			// SS203 at 3:15:59: a single unsure read before the KO.
			name:  "an unsure read alone",
			reads: append(repeat(20, sureRead(64)), []hud.Guess{{Percent: 125, P: 0.58}, {Percent: 64, P: 0.1}}),
			from:  64, to: 64, estimated: false,
		},
		{
			// SS203 at 14:17: 69.0% read as 690 for 6 s, after a stock's
			// worth of reads.
			name:  "a decimal read as a digit",
			reads: append(append(append(repeat(100, sureRead(30)), repeat(20, sureRead(60))...), repeat(45, sureRead(690))...), sureRead(74)),
			from:  69, to: 74, // 690 is 69.0
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d decoder
			feed(&d, t0, tt.reads...)
			s, estimated := d.end(time.Time{}, nil)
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
	if s, _ := d.end(ko, nil); s.To != 90 {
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

func TestDecoderFlickers(t *testing.T) {
	tests := []struct {
		name  string
		after [][]hud.Guess // the reads between two hidden starts, under a second apart
		want  int           // the KO's percent
		again bool          // whether the KO is at the second hidden start
	}{
		// SS203 8:09: the KO hit flashes the percent hidden for a frame,
		// then rolls its damage up before it vanishes.
		{"the KO hit's damage after a flash", [][]hud.Guess{sureRead(120), sureRead(128), sureRead(122)}, 122, true},
		{"the respawn's percent misread", [][]hud.Guess{sureRead(26)}, 105, false},
		// 2:30:12: a misread first, unsurely, then the KO hit's damage.
		{"an unsure misread higher, then a sure read", [][]hud.Guess{{{Percent: 147, P: 0.77}}, sureRead(120), sureRead(120)}, 120, true},
		// 22:34: the KO's explosion, read unsurely.
		{"an unsure read higher", [][]hud.Guess{{{Percent: 152, P: 0.78}}}, 105, false},
		{"the respawn's 0", [][]hud.Guess{sureRead(0), sureRead(0)}, 105, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d decoder
			at := feed(&d, t0, repeat(20, sureRead(105))...)
			d.hidden(at)
			first := at
			at = feed(&d, at.Add(200*time.Millisecond), tt.after...)
			d.hidden(at)
			want := first
			if tt.again {
				want = at
			}
			if got := d.koAt(); !got.Equal(want) {
				t.Errorf("KO at %s, want %s", got.Sub(t0), want.Sub(t0))
			}
			if s, _ := d.end(d.koAt(), nil); s.To != tt.want {
				t.Errorf("KO at %d%%, want %d%%", s.To, tt.want)
			}
		})
	}
}
