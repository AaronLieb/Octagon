// Package watcher follows Super Smash Bros. Ultimate games on a stream from
// what the HUD shows (package hud), and reports their results to start.gg.
//
// Accuracy comes first: a wrong report is worse than none, so anything the
// rules can't call is Unclear and left to a TO. Don't loosen a rule without
// running `octagon stream test` over a whole VOD.
package watcher

import (
	"fmt"
	"time"

	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/hud"
)

const (
	window     = time.Second
	sure       = 0.9
	startAfter = time.Second
	goneAfter  = 3 * time.Second
	// lastKO: at GAME! the winner's percent stays up a few seconds after the
	// loser's; at a timeout both go together.
	lastKO = time.Second
	// minGame: shorter games are players resetting by taking their own stocks.
	minGame = 75 * time.Second
	// buttonCheck: players try their controllers before a set, then take
	// their own stocks at 0%.
	buttonCheck = 90 * time.Second
	spikeRise   = 40
	spikeWithin = 2 * time.Second
	maxRise     = 150
	// stringGap is long because a player launched at high percent takes
	// seconds to come back, and is edgeguarded as they do.
	stringGap = 8 * time.Second
	// A rise of more than maxHit plus maxRate a second is a misread, such as
	// 18.2% read as 182.
	maxHit   = 70
	maxRate  = 30
	koWithin = 8 * time.Second
	// clockDelay is from when the watcher sees a game start to GO!, measured
	// on a VOD.
	clockDelay = 2300 * time.Millisecond
	clockSlack = 1500 * time.Millisecond
	// afterTime covers TIME! and the start of sudden death; a HUD up longer
	// means the game was paused, so the clock's end isn't known.
	afterTime   = 10 * time.Second
	suddenDeath = 300
	// The VS screen names the fighters for about 2 s, 3 to 5 s before a game.
	namesFor  = 20 * time.Second
	namesSeen = 3
	// nameSure is low because matching to a fighter's name and the vote over
	// frames make up for it.
	nameSure = 0.5
)

// EventKind says what an Event is.
type EventKind int

const (
	// GameStarted has Stocks each and Characters if the VS screen named them.
	GameStarted EventKind = iota
	// StockLost: Side has Stocks left.
	StockLost
	// Spike: Side's percent rose quickly, From to To.
	Spike
	// GameWon: Side won with Stocks left.
	GameWon
	// Unclear: a game ended in a way the watcher can't call; Reason says why.
	Unclear
)

// Event is something that happened in a game. Side is 0 left, 1 right.
type Event struct {
	Kind        EventKind
	At          time.Time
	Side        int
	Stocks      int
	From, To    int
	Reason      string
	OnTime      bool
	LoserStocks int
	// Characters are start.gg IDs, left then right, 0 if unknown.
	Characters [2]int
	// String led to a StockLost; On is false when no percent was read.
	String String
	// ButtonCheck marks a game that ended under buttonCheck long with more
	// than half its stocks lost at 0%: before game 1, not a game of the set.
	ButtonCheck bool
}

// String is a run of hits on a player that led to a stock: none more than
// stringGap after the last, and none of theirs back between.
type String struct {
	On       bool
	From, To int
	// KO is when the percent vanished: the KO hit's damage never shows.
	Start, Last, KO time.Time
	// Estimated means no read was sure of To.
	Estimated bool
}

// Dealt is the damage before the hit that took the stock.
func (s String) Dealt() int { return s.To - s.From }

type read struct {
	at time.Time
	hud.Reading
}

// Tracker turns HUD reads into game events. Its zero value leaves every
// timeout Unclear.
type Tracker struct {
	// Timer is the ruleset's game clock. When it runs out, more stocks wins,
	// then the lower percent; sudden death doesn't count.
	Timer time.Duration

	reads    []read
	playing  bool
	stocks   [2]int
	lastSeen time.Time
	shownAt  [2]time.Time // when percent and stocks were last both shown
	started  time.Time
	since    time.Time // when both were first seen at 0% before a game
	percents [2][]sample
	spiked   [2]time.Time
	last     snapshot // the last time both players were read in full
	sudden   bool
	peak     [2]int // since the last stock lost
	lost     int
	atZero   int // stocks lost without taking damage
	names    []names
	decoders [2]decoder
	hidden   [2]time.Time // when the percent last began to read hidden, as at a KO
}

type names struct {
	at  time.Time
	ids [2]int
}

type snapshot struct {
	at       time.Time
	stocks   [2]int
	percents [2]int
}

type sample struct {
	at time.Time
	n  int
}

// Add takes a frame's HUD read and returns what happened. Frames must come
// in order.
func (t *Tracker) Add(at time.Time, r hud.Reading) []Event {
	t.reads = append(t.reads, read{at, r})
	for len(t.reads) > 0 && at.Sub(t.reads[0].at) > window {
		t.reads = t.reads[1:]
	}
	if t.playing {
		return t.play(at)
	}
	t.named(at, r)
	return t.wait(at)
}

// wait looks for a clean start: both at 0% with equal stocks, for startAfter.
func (t *Tracker) wait(at time.Time) []Event {
	p0, ok0 := t.percent(0)
	p1, ok1 := t.percent(1)
	s0, sok0 := t.stockCount(0)
	s1, sok1 := t.stockCount(1)
	clean := ok0 && ok1 && sok0 && sok1 && p0 == 0 && p1 == 0 && s0 == s1 && s0 > 0
	if !clean {
		t.since = time.Time{}
		return nil
	}
	if t.since.IsZero() {
		t.since = at
	}
	if at.Sub(t.since) < startAfter {
		return nil
	}
	t.playing, t.stocks, t.lastSeen, t.since = true, [2]int{s0, s1}, at, time.Time{}
	t.shownAt = [2]time.Time{at, at}
	t.started = at
	t.percents = [2][]sample{}
	t.last, t.sudden = snapshot{}, false
	t.peak, t.lost, t.atZero = [2]int{}, 0, 0
	t.decoders, t.hidden = [2]decoder{}, [2]time.Time{}
	chars := t.fighters(at)
	t.names = nil
	return []Event{{Kind: GameStarted, At: at, Stocks: s0, Characters: chars}}
}

// named requires both sides to read as fighters or Miis, so that other
// screens with names, like character select, don't count.
func (t *Tracker) named(at time.Time, r hud.Reading) {
	var ids [2]int
	for side := range ids {
		if r[side].NameSure < nameSure {
			return
		}
		id, ok := characters.FromScreen(r[side].Name)
		if !ok {
			return
		}
		ids[side] = id
	}
	t.names = append(t.names, names{at, ids})
}

// fighters needs a fighter read namesSeen times and twice as often as any
// other.
func (t *Tracker) fighters(at time.Time) [2]int {
	var out [2]int
	for side := range out {
		count := map[int]int{}
		for _, n := range t.names {
			if at.Sub(n.at) <= namesFor {
				count[n.ids[side]]++
			}
		}
		best, most, second := 0, 0, 0
		for id, c := range count {
			if c > most {
				best, most, second = id, c, most
			} else {
				second = max(second, c)
			}
		}
		if most >= namesSeen && most >= 2*second {
			out[side] = best
		}
	}
	return out
}

func (t *Tracker) play(at time.Time) []Event {
	var events []Event
	shown := false
	p0, ok0 := t.percent(0)
	p1, ok1 := t.percent(1)
	if t.Timer > 0 && ok0 && ok1 && p0 >= suddenDeath && p1 >= suddenDeath && !t.sudden && t.atClockEnd(at) {
		// Sudden death: what follows doesn't count.
		t.sudden = true
		t.stocks = t.last.stocks
	}
	for side := range 2 {
		n, ok := t.stockCount(side)
		if !ok {
			continue
		}
		shown = true
		if n < t.stocks[side] && !t.sudden && t.respawned(at, side) {
			for range t.stocks[side] - n {
				t.lose(side)
			}
			t.stocks[side] = n
			events = append(events, Event{Kind: StockLost, At: at, Side: side, Stocks: n, String: t.knockedOutBy(at, side)})
		}
	}
	for side := range 2 {
		if !t.sudden {
			t.decode(at, side)
		}
		// At a last KO either the percent or the stocks can go first.
		if t.percentShown(side) {
			shown = true
			if _, ok := t.stockCount(side); ok {
				t.shownAt[side] = at
			}
		}
		p, ok := t.percent(side)
		if !ok {
			continue
		}
		if !t.sudden {
			events = append(events, t.spike(at, side, p)...)
			t.peak[side] = max(t.peak[side], p)
		}
	}
	_, sok0 := t.stockCount(0)
	_, sok1 := t.stockCount(1)
	if ok0 && ok1 && sok0 && sok1 && !t.sudden {
		t.last = snapshot{at: at, stocks: t.stocks, percents: [2]int{p0, p1}}
	}
	if shown {
		t.lastSeen = at
		return events
	}
	if at.Sub(t.lastSeen) < goneAfter {
		return events
	}

	t.playing = false
	t.reads = nil
	result := t.result(at)
	if loser := 1 - result.Side; result.Kind == GameWon && !result.OnTime && t.stocks[loser] > 0 {
		// No read of the stocks showed the last KO.
		t.lose(loser)
		events = append(events, Event{Kind: StockLost, At: t.shownAt[loser], Side: loser, Stocks: 0, String: t.knockedOutBy(t.shownAt[loser], loser)})
	} else if loser, losers := t.knockedOut(); result.Kind == Unclear && losers == 1 && t.stocks[loser] > 0 {
		// Counted so a button check can be recognized.
		t.lose(loser)
	}
	result.ButtonCheck = at.Sub(t.started) < buttonCheck && t.lost > 0 && 2*t.atZero > t.lost
	return append(events, result)
}

func (t *Tracker) decode(at time.Time, side int) {
	r := t.reads[len(t.reads)-1].Reading[side]
	if r.Percent < 0 {
		if r.PercentSure < sure {
			return
		}
		// The frame before may be hidden, unsurely.
		if prev := t.reads; len(prev) < 2 || !surelyHidden(prev[len(prev)-2].Reading[side]) {
			d := &t.decoders[side]
			d.hidden(at)
			if ko := d.koAt(); !ko.IsZero() {
				t.hidden[side] = ko
			} else if at.Sub(t.hidden[side]) >= flicker {
				t.hidden[side] = at
			}
		}
		return
	}
	guesses := r.Guesses
	if len(guesses) == 0 {
		guesses = []hud.Guess{{Percent: r.Percent, P: r.PercentSure}}
	}
	t.decoders[side].add(at, guesses)
}

// respawned says whether a player can have just lost a stock. The stock icon
// goes at the respawn, not the KO, and is sometimes misread for a second
// while the percent stays shown.
func (t *Tracker) respawned(at time.Time, side int) bool {
	if p, ok := t.percent(side); !ok || p == 0 {
		return true
	}
	return !t.hidden[side].IsZero() && at.Sub(t.hidden[side]) <= koWithin
}

func surelyHidden(s hud.Side) bool { return s.Percent < 0 && s.PercentSure >= sure }

func (t *Tracker) knockedOutBy(at time.Time, side int) String {
	d := &t.decoders[side]
	ko := t.hidden[side]
	answered := t.decoders[1-side].rises()
	s, estimated := d.end(ko, answered)
	if at.Sub(ko) > koWithin || ko.Before(s.Last) {
		ko = time.Time{}
		s, estimated = d.end(ko, answered)
	}
	s = s.endedAt(ko)
	s.Estimated = estimated && s.On
	*d, t.hidden[side] = decoder{}, time.Time{}
	return s
}

// endedAt takes a zero ko if the percent wasn't seen to vanish. A KO over
// stringGap after the last hit came alone.
func (s String) endedAt(ko time.Time) String {
	if !s.On {
		return s
	}
	if ko.IsZero() {
		ko = s.Last
	}
	s.KO = ko
	if ko.Sub(s.Last) > stringGap {
		s.From, s.Start, s.Last = s.To, ko, ko
	}
	return s
}

func (t *Tracker) lose(side int) {
	t.lost++
	if t.peak[side] == 0 {
		t.atZero++
	}
	t.peak[side] = 0
}

func (t *Tracker) result(at time.Time) Event {
	loser, losers := t.knockedOut()
	together := t.shownAt[0].Sub(t.shownAt[1]).Abs() < lastKO
	timedOut := t.Timer > 0 && t.atClockEnd(t.lastSeen)
	switch {
	case at.Sub(t.started) < minGame:
		return Event{Kind: Unclear, At: at, Reason: fmt.Sprintf("the game took only %d seconds: did the players reset it?", int(at.Sub(t.started).Seconds()))}
	case t.sudden:
		return t.onTime(at)
	case losers == 0 && timedOut && together:
		// Otherwise a KO whose stock icon hadn't gone yet could be missed.
		if t.last.at.Before(t.lastSeen.Add(-window)) {
			return Event{Kind: Unclear, At: at, Reason: "the clock ran out, but the stocks and percents at the end couldn't be read"}
		}
		return t.onTime(at)
	case losers == 0 && timedOut:
		return Event{Kind: Unclear, At: at, Reason: "the clock ran out just as a player was knocked out, before their stock icon went"}
	case t.stocks[0] == 0 && t.stocks[1] == 0:
		return Event{Kind: Unclear, At: at, Reason: "both players were seen with no stocks left"}
	case losers == 0:
		return Event{Kind: Unclear, At: at, Reason: "the game ended with both players still in: a timeout, a quit or a disconnect"}
	case losers > 1:
		return Event{Kind: Unclear, At: at, Reason: "both players looked knocked out at the end"}
	}
	winner := 1 - loser
	return Event{Kind: GameWon, At: at, Side: winner, Stocks: t.stocks[winner]}
}

// knockedOut is who lost on a last KO, and how many look like they did: their
// stocks read 0, or on their last stock their panel vanished lastKO before
// the winner's.
func (t *Tracker) knockedOut() (loser, losers int) {
	for side := range 2 {
		other := 1 - side
		if t.stocks[other] == 0 {
			continue
		}
		ko := t.stocks[side] == 1 && t.shownAt[other].Sub(t.shownAt[side]) >= lastKO
		if t.stocks[side] == 0 || ko {
			losers++
			loser = side
		}
	}
	return loser, losers
}

func (t *Tracker) atClockEnd(at time.Time) bool {
	end := t.started.Add(clockDelay + t.Timer)
	return !at.Before(end.Add(-clockSlack)) && !at.After(end.Add(afterTime))
}

func (t *Tracker) onTime(at time.Time) Event {
	s, p := t.last.stocks, t.last.percents
	winner := 0
	switch {
	case s[1] > s[0], s[1] == s[0] && p[1] < p[0]:
		winner = 1
	case s[0] == s[1] && p[0] == p[1]:
		return Event{Kind: Unclear, At: at, Reason: fmt.Sprintf("the clock ran out with both players on %d stocks at %d%%", s[0], p[0])}
	}
	loser := 1 - winner
	return Event{Kind: GameWon, At: at, Side: winner, Stocks: s[winner], OnTime: true, LoserStocks: s[loser],
		Reason: fmt.Sprintf("on time: %d stocks at %d%% to %d at %d%%", s[winner], p[winner], s[loser], p[loser])}
}

func (t *Tracker) spike(at time.Time, side, p int) []Event {
	s := append(t.percents[side], sample{at, p})
	for len(s) > 0 && at.Sub(s[0].at) > spikeWithin {
		s = s[1:]
	}
	for i := len(s) - 1; i > 0; i-- {
		if s[i].n < s[i-1].n {
			s = s[i:]
			break
		}
	}
	t.percents[side] = s
	if rise := p - s[0].n; rise > maxRise {
		t.percents[side] = s[:len(s)-1] // a misread
	} else if rise >= spikeRise && at.Sub(t.spiked[side]) > spikeWithin {
		t.spiked[side] = at
		return []Event{{Kind: Spike, At: at, Side: side, From: s[0].n, To: p}}
	}
	return nil
}

// Percents are left then right, -1 while not shown.
func (t *Tracker) Percents() [2]int {
	out := [2]int{-1, -1}
	if !t.playing {
		return out
	}
	for side := range out {
		if p, ok := t.percent(side); ok {
			out[side] = p
		}
	}
	return out
}

// percent is what most sure reads in the window agree on, if over half do.
func (t *Tracker) percent(side int) (int, bool) {
	return t.vote(func(r hud.Reading) (int, bool) {
		s := r[side]
		return s.Percent, s.PercentSure >= sure && s.Percent >= 0
	})
}

// percentShown is whether a percent is up, however sure its digits are: a
// clear percent over a busy background is up for sure, its digits not.
func (t *Tracker) percentShown(side int) bool {
	up, ok := t.vote(func(r hud.Reading) (int, bool) {
		s := r[side]
		if s.Percent < 0 {
			return 0, max(s.ShownSure, s.PercentSure) >= sure
		}
		return 1, max(s.ShownSure, s.PercentSure) >= sure
	})
	return ok && up == 1
}

func (t *Tracker) stockCount(side int) (int, bool) {
	return t.vote(func(r hud.Reading) (int, bool) {
		s := r[side]
		return s.Stocks, s.StocksSure >= sure && s.Stocks >= 0
	})
}

func (t *Tracker) vote(get func(hud.Reading) (int, bool)) (int, bool) {
	counts := map[int]int{}
	for _, r := range t.reads {
		if v, ok := get(r.Reading); ok {
			counts[v]++
		}
	}
	for v, n := range counts {
		if 2*n > len(t.reads) {
			return v, true
		}
	}
	return 0, false
}
