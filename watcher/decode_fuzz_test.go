package watcher

import (
	"testing"
	"time"

	"github.com/AaronLieb/octagon/hud"
)

// fuzzFrame is a frame of reads decoded from fuzz bytes.
type fuzzFrame struct {
	at      time.Time
	guesses []hud.Guess
	hidden  bool // the percent began to read hidden before this frame
}

// fuzzFrames turns bytes into frames: for each, a byte of time since the
// last (in 10 ms, its top bit a hidden start), a byte of how many guesses
// (up to 3), and 3 bytes for each: the percent (up to 1099, past what the
// HUD shows) and how sure.
func fuzzFrames(data []byte) []fuzzFrame {
	var out []fuzzFrame
	at := t0
	for len(data) >= 2 && len(out) < 80 {
		step, n := data[0], int(data[1]%4)
		data = data[2:]
		at = at.Add(time.Duration(step&0x7f) * 10 * time.Millisecond)
		f := fuzzFrame{at: at, hidden: step&0x80 != 0}
		for ; n > 0 && len(data) >= 3; n-- {
			p := (int(data[0])<<8 | int(data[1])) % 1100
			f.guesses = append(f.guesses, hud.Guess{Percent: p, P: float64(data[2]) / 255})
			data = data[3:]
		}
		out = append(out, f)
	}
	return out
}

// guessBytes encodes frames of sure reads 200 ms apart, for seeds.
func guessBytes(percents ...int) []byte {
	var out []byte
	for _, p := range percents {
		out = append(out, 20, 1, byte(p>>8), byte(p), 255)
	}
	return out
}

// FuzzDecoder checks that whatever the reader guesses, the decoder's run of
// percents keeps the game's rules: it stays on the HUD's percents, never
// drops within a stock, and rises between frames by at most what hits can
// deal in the time (maxHit plus maxRate a second). Its string is part of
// that run.
func FuzzDecoder(f *testing.F) {
	f.Add(guessBytes(0, 0, 20, 35, 50))
	f.Add(guessBytes(100, 100, 1, 1, 1, 166))
	f.Add(guessBytes(30, 30, 60, 690, 690, 74))
	f.Add(guessBytes(0, 999, 0, 999))
	f.Add(append(guessBytes(105, 105, 105), 0x80|20, 1, 0, 120, 255, 20, 1, 0, 0, 255))
	f.Add([]byte{0, 3, 0, 64, 255, 3, 255, 128, 4, 76, 10})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		frames := fuzzFrames(data)
		var d decoder
		var ko time.Time
		for _, fr := range frames {
			if fr.hidden {
				d.hidden(fr.at)
				ko = fr.at
			}
			d.add(fr.at, fr.guesses)
		}
		if len(frames) == 0 {
			if s, _ := d.end(ko, nil); s.On {
				t.Fatal("a string without reads")
			}
			return
		}
		checkRun(t, &d, d.pathForTest())
		// At a KO the string is from the run as the percent began to hide.
		run := d.pathForTest()
		if k := d.kept; k != nil && !ko.IsZero() {
			run = d.runOf(k.cost, k.frames)
			checkRun(t, &d, run)
		}
		s, _ := d.end(ko, nil)
		if !s.On || s.To != run[len(run)-1] || s.From > s.To || s.From < run[0] {
			t.Fatalf("string %d%% to %d%%, not along the run %v", s.From, s.To, run)
		}
		if s.Last.Before(s.Start) {
			t.Fatalf("string ends at %v, before it starts at %v", s.Last, s.Start)
		}
		rises := d.rises()
		if len(rises) >= len(frames) {
			t.Fatalf("%d rises in %d frames", len(rises), len(frames))
		}
		for i := 1; i < len(rises); i++ {
			if rises[i].After(rises[i-1]) {
				t.Fatalf("rises out of order: %v", rises)
			}
		}
	})
}

// checkRun fails t if a run of percents breaks the game's rules.
func checkRun(t *testing.T, d *decoder, path []int) {
	t.Helper()
	for i, p := range path {
		if p < 0 || p > topPercent {
			t.Fatalf("frame %d: %d%%, not a percent the HUD shows: %v", i, p, path)
		}
		if i == 0 {
			continue
		}
		if p < path[i-1] {
			t.Fatalf("frame %d: dropped from %d%% to %d%%: %v", i, path[i-1], p, path)
		}
		since := d.times[i].Sub(d.times[i-1]).Seconds()
		if reach := int(maxHit + maxRate*since); p-path[i-1] > reach {
			t.Fatalf("frame %d: rose %d%% in %.2fs, more than %d%%", i, p-path[i-1], since, reach)
		}
	}
}

// runOf is the likeliest run through the first frames, ending at the least
// of costs.
func (d *decoder) runOf(cost []float64, frames int) []int {
	v := argmin(cost)
	path := make([]int, frames)
	for i := frames - 1; i >= 0; i-- {
		path[i] = v
		if i > 0 {
			v = int(d.back[i][v])
		}
	}
	return path
}

// FuzzMisplacedAs checks misplacedAs against the misreads it names: a
// percent's first digits, or the percent with its decimal read as a digit.
// It is never the percent itself.
func FuzzMisplacedAs(f *testing.F) {
	for _, pv := range [][2]int{{1, 133}, {13, 133}, {690, 69}, {69, 690}, {0, 0}, {5, 5}, {12, 1}, {999, 99}} {
		f.Add(pv[0], pv[1])
	}
	f.Fuzz(func(t *testing.T, p, v int) {
		p, v = int(uint(p)%1000), int(uint(v)%1000)
		got := misplacedAs(p, v)
		// v's first digits are p: v is p followed by one or two digits.
		prefix := p > 0 && (v/10 == p && v >= 10 || v/100 == p && v >= 100)
		decimal := p >= 10 && p/10 == v
		if want := p != v && (prefix || decimal); got != want {
			t.Fatalf("misplacedAs(%d, %d) = %v, want %v", p, v, got, want)
		}
	})
}
