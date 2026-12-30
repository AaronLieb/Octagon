package watcher

import (
	"math"
	"time"

	"github.com/AaronLieb/octagon/hud"
)

// A decoder finds a player's likeliest percents through a stock from every
// frame's guesses (Viterbi decoding) under the game's rules: a percent only
// rises, and at most by what hits can deal. The reader can misplace digits for
// seconds while sure of them, so no single read decides.
type decoder struct {
	cost  []float64 // the least cost of a run ending at each percent
	back  [][]int16
	times []time.Time
	sure  [][]int
	// kept is the state when the percent began to read hidden, as at a KO:
	// the reads after (a respawn's 0) aren't the stock's.
	kept *decoderState
}

type decoderState struct {
	cost   []float64
	frames int
	at     time.Time
	top    int
	// read: a frame since was read surely; low: one under half of top (a
	// respawn's 0).
	low, read bool
}

const (
	topPercent = 999
	// flicker is how soon a percent hidden again is the same KO.
	flicker = 2 * time.Second
	// misplaced is for a read with the percent's digits in the wrong places
	// (133 as 1 or 13, 69.0 as 690), misread for one matching no guess.
	misread   = 0.02
	misplaced = 0.3
	// doubt spreads an unsure read over every percent, so the KO's misread
	// explosion isn't enough for a rise.
	doubt = 0.1
	// hitCost and risePer make a run rise only when reads say so. It never
	// drops: heals are rare and small, and steps of one would add up to a fall.
	hitCost = 1.0
	risePer = 0.03
)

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
	reach := min(topPercent, int(maxHit+float64(maxRate*since)))
	next := make([]float64, topPercent+1)
	back := make([]int16, topPercent+1)
	// A rise from u to v costs hitCost + risePer*(v-u): window holds the
	// percents below v within reach, by cost[u] - risePer*u, cheapest first.
	// Each product is rounded on its own (float64(…)): fused into a
	// multiply-add, as arm64 does, ties between runs fall the other way.
	key := func(u int) float64 { return d.cost[u] - float64(risePer*float64(u)) }
	window := make([]int, 0, topPercent+1)
	for v := range next {
		best, from := d.cost[v], v
		for len(window) > 0 && window[0] < v-reach {
			window = window[1:]
		}
		if len(window) > 0 {
			if c := key(window[0]) + float64(risePer*float64(v)) + hitCost; c < best {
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

// hidden notes that the percent began to read hidden. The KO hit flashes it
// hidden for a frame, then rolls its damage up before it vanishes, so a
// hidden again within flicker is the same KO if a read between was sure and
// none surely far lower (a respawn's 0).
func (d *decoder) hidden(at time.Time) {
	if k := d.kept; k != nil && at.Sub(k.at) < flicker && (k.low || !k.read) {
		return
	}
	if d.cost != nil {
		d.kept = &decoderState{cost: d.cost, frames: len(d.times), at: at, top: argmin(d.cost)}
	}
}

// koAt is zero if the percent hasn't begun to read hidden.
func (d *decoder) koAt() time.Time {
	if d.kept == nil {
		return time.Time{}
	}
	return d.kept.at
}

func argmin(costs []float64) int {
	v := 0
	for p := range costs {
		if costs[p] < costs[v] {
			v = p
		}
	}
	return v
}

// end is the stock's last string, up to ko (zero if unknown), and whether
// its KO percent was estimated. answered are when the other player was hit.
func (d *decoder) end(ko time.Time, answered []time.Time) (String, bool) {
	if d.cost == nil {
		return String{}, false
	}
	cost, frames := d.cost, len(d.times)
	if k := d.kept; k != nil && !ko.IsZero() && !ko.Before(k.at) {
		cost, frames = k.cost, k.frames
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

// rises are when the likeliest run so far rises: the hits taken.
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

func between(times []time.Time, from, to time.Time) bool {
	for _, t := range times {
		if t.After(from) && t.Before(to) {
			return true
		}
	}
	return false
}

func emission(guesses []hud.Guess) []float64 {
	top := 0.0
	for _, g := range guesses {
		top = max(top, g.P)
	}
	like := make([]float64, topPercent+1)
	for i := range like {
		like[i] = misread + float64(doubt*(1-top))
	}
	for _, g := range guesses {
		if g.Percent > topPercent {
			continue
		}
		like[g.Percent] = max(like[g.Percent], g.P)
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

// misplacedAs says whether p can be v's first digits (133 as 1 or 13) or v
// with its decimal as a digit (69.0 as 690).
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

func sureOf(guesses []hud.Guess) []int {
	var out []int
	for _, g := range guesses {
		if g.P >= sure {
			out = append(out, g.Percent)
		}
	}
	return out
}
