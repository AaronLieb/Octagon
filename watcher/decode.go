package watcher

import (
	"math"
	"time"

	"github.com/AaronLieb/octagon/hud"
)

// A decoder finds a player's percents through a stock from every frame's
// guesses: the likeliest run that keeps the game's rules (a percent only
// rises, and at most by what hits can deal). The reader
// misreads a percent for seconds, sure of it, with its digits in the wrong
// places, so no one read decides: the run that agrees with the most reads,
// and the likeliest of them, does (Viterbi decoding).
type decoder struct {
	cost  []float64 // the least cost of a run ending at each percent, now
	back  [][]int16 // for each frame, the percent before each percent
	times []time.Time
	sure  [][]int // for each frame, the percents read surely
	// kept is the decoder as the percent began to read hidden, as at a KO:
	// the reads after (a respawn's 0) aren't the stock's.
	kept *decoderState
}

type decoderState struct {
	cost   []float64
	frames int
	at     time.Time
	top    int // the likeliest percent then
	// low and read: a frame since was read surely, and one under half the
	// percent then (a respawn's 0, or a misread of it).
	low, read bool
}

const (
	// topPercent is the highest percent the HUD shows.
	topPercent = 999
	// flicker is how soon a percent hidden again is the same going.
	flicker = 2 * time.Second
	// misread is the likelihood of a read that matches no guess, and
	// misplaced that of a read that is the percent with its digits in the
	// wrong places (133 read as 1 or 13, 69.0 as 690): how the reader goes
	// wrong.
	misread   = 0.02
	misplaced = 0.3
	// doubt is how much of what the reader isn't sure of may be any
	// percent: an unsure read just before a KO (64%, then 125% at 0.58,
	// SS203 3:15:59) mustn't be enough for a rise.
	doubt = 0.1
	// hitCost and risePer, a percent risen, make a run rise only when reads
	// say so, and not far for few: a whole stock rises about 150%. It never
	// drops: heals are rare and small, and steps of one add up to a fall.
	hitCost = 1.0
	risePer = 0.03
)

// add takes a frame's guesses at the percent.
func (d *decoder) add(at time.Time, guesses []hud.Guess) {
	emit := emission(guesses)
	if k := d.kept; k != nil {
		for _, p := range sureOf(guesses) {
			k.low = k.low || 2*p < k.top
			k.read = true
		}
	}
	if d.cost == nil {
		d.cost = emit
		d.back = append(d.back, nil)
		d.times = append(d.times, at)
		d.sure = append(d.sure, sureOf(guesses))
		return
	}
	since := at.Sub(d.times[len(d.times)-1]).Seconds()
	reach := min(topPercent, int(maxHit+maxRate*since))
	next := make([]float64, topPercent+1)
	back := make([]int16, topPercent+1)
	// A rise from u to v costs hitCost + risePer*(v-u): window holds the
	// percents below v within reach, by cost[u] - risePer*u, cheapest first.
	key := func(u int) float64 { return d.cost[u] - risePer*float64(u) }
	window := make([]int, 0, topPercent+1)
	for v := range next {
		best, from := d.cost[v], v // the same percent
		for len(window) > 0 && window[0] < v-reach {
			window = window[1:]
		}
		if len(window) > 0 {
			if c := key(window[0]) + risePer*float64(v) + hitCost; c < best {
				best, from = c, window[0]
			}
		}
		for len(window) > 0 && key(window[len(window)-1]) >= key(v) {
			window = window[:len(window)-1]
		}
		window = append(window, v)
		next[v], back[v] = best+emit[v], int16(from)
	}
	d.cost = next
	d.back = append(d.back, back)
	d.times = append(d.times, at)
	d.sure = append(d.sure, sureOf(guesses))
}

// hidden notes that the percent began to read hidden, as at a KO. It
// flickers back as it goes: reads between don't count, unless one is sure
// and none surely far lower. Those are the stock's: the KO hit flashes the
// percent hidden for a frame, then rolls its damage up, blurred, before it
// vanishes (SS203 8:09: 105, hidden, 120, 128, 122). A respawn's 0 is far
// lower, and the KO's explosion misread (22:34: 120, hidden, 152 at 0.78)
// isn't sure.
func (d *decoder) hidden(at time.Time) {
	if k := d.kept; k != nil && at.Sub(k.at) < flicker && (k.low || !k.read) {
		return
	}
	if d.cost != nil {
		d.kept = &decoderState{cost: d.cost, frames: len(d.times), at: at, top: argmin(d.cost)}
	}
}

// koAt is when the percent began to read hidden for the KO, as hidden
// judged it: zero if it hasn't.
func (d *decoder) koAt() time.Time {
	if d.kept == nil {
		return time.Time{}
	}
	return d.kept.at
}

// argmin is the index of the least of costs.
func argmin(costs []float64) int {
	v := 0
	for p := range costs {
		if costs[p] < costs[v] {
			v = p
		}
	}
	return v
}

// end is the stock's last string, up to a KO at a time (zero if unknown),
// and whether the KO's percent was only estimated: no frame read it surely.
// The string ends at a gap of stringGap, or at a hit back: answered are
// when the other player's percent rose.
func (d *decoder) end(ko time.Time, answered []time.Time) (String, bool) {
	if d.cost == nil {
		return String{}, false
	}
	cost, frames := d.cost, len(d.times)
	if k := d.kept; k != nil && !ko.IsZero() && !ko.Before(k.at) {
		cost, frames = k.cost, k.frames // before the reads of the respawn
	}
	v := argmin(cost)
	path := make([]int, frames)
	for i := frames - 1; i >= 0; i-- {
		path[i] = v
		if i > 0 {
			v = int(d.back[i][v])
		}
	}

	ko2 := path[frames-1]
	s := String{On: true, From: path[0], To: ko2, Start: d.times[0], Last: d.times[0]}
	// The string is the last run of rises, each within stringGap of the next
	// and with no hit back between.
	end := -1
	for i := frames - 1; i > 0; i-- {
		if path[i] > path[i-1] {
			if end >= 0 && (d.times[end].Sub(d.times[i]) > stringGap || between(answered, d.times[i], d.times[end])) {
				break
			}
			if end < 0 {
				s.Last = d.times[i]
			}
			end = i
			s.From, s.Start = path[i-1], d.times[i]
		}
	}
	if end < 0 {
		s.From = ko2
	}
	read := false
	for i := frames - 1; i >= 0 && path[i] == ko2 && !read; i-- {
		for _, p := range d.sure[i] {
			read = read || p == ko2
		}
	}
	return s, !read
}

// rises are when the run likeliest so far rises: the player's hits taken.
func (d *decoder) rises() []time.Time {
	if d.cost == nil {
		return nil
	}
	var out []time.Time
	v := argmin(d.cost)
	for i := len(d.times) - 1; i > 0; i-- {
		u := int(d.back[i][v])
		if u < v {
			out = append(out, d.times[i])
		}
		v = u
	}
	return out
}

// between says whether any of times is after from and before to.
func between(times []time.Time, from, to time.Time) bool {
	for _, t := range times {
		if t.After(from) && t.Before(to) {
			return true
		}
	}
	return false
}

// emission is the cost of each percent given a frame's guesses: low for a
// percent guessed, higher for one with its digits misplaced, highest for any
// other.
func emission(guesses []hud.Guess) []float64 {
	top := 0.0
	for _, g := range guesses {
		top = max(top, g.P)
	}
	like := make([]float64, topPercent+1)
	for i := range like {
		like[i] = misread + doubt*(1-top)
	}
	for _, g := range guesses {
		if g.Percent > topPercent {
			continue
		}
		like[g.Percent] = max(like[g.Percent], g.P)
		// The percents this guess may be with its digits misplaced.
		for v := range like {
			if like[v] < misplaced*g.P && misplacedAs(g.Percent, v) {
				like[v] = misplaced * g.P
			}
		}
	}
	out := make([]float64, len(like))
	for i, l := range like {
		out[i] = -math.Log(l)
	}
	return out
}

// misplacedAs says whether a read p can be percent v with its digits in the
// wrong places: v's first digits (133 read as 1 or 13), or v with its
// decimal as a digit (69.0 read as 690).
func misplacedAs(p, v int) bool {
	if p == v {
		return false
	}
	if p >= 10 && p/10 == v {
		return true
	}
	for scale := 10; scale <= 100 && p > 0; scale *= 10 {
		if v >= p*scale && v < (p+1)*scale {
			return true
		}
	}
	return false
}

// sureOf are the percents a frame read surely.
func sureOf(guesses []hud.Guess) []int {
	var out []int
	for _, g := range guesses {
		if g.P >= sure {
			out = append(out, g.Percent)
		}
	}
	return out
}
