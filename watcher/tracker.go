// Package watcher follows Super Smash Bros. Ultimate games on a stream from
// what the HUD shows (package hud), and reports their results to start.gg.
package watcher

import (
	"fmt"
	"time"

	"github.com/AaronLieb/octagon/hud"
)

// Tunables. Frames come a few times a second.
const (
	// window is how far back reads are smoothed over.
	window = time.Second
	// sure is how sure the reader must be of a read for it to count.
	sure = 0.9
	// startAfter is how long both players must be shown at 0% for a game to start.
	startAfter = time.Second
	// goneAfter is how long the HUD must be away for a game to be over.
	goneAfter = 3 * time.Second
	// lastKO is how much sooner than the winner's the loser's percent must
	// vanish for the game to have ended on a KO. At GAME! the winner's stays
	// up for a few seconds; at a timeout, both go together.
	lastKO = time.Second
	// minGame is shorter than any real game. Shorter ones are players
	// resetting a game, by taking their own stocks.
	minGame = 75 * time.Second
	// spikeRise and spikeWithin define a cool moment: a player's percent rising
	// by spikeRise within spikeWithin.
	spikeRise   = 40
	spikeWithin = 2 * time.Second
	// maxRise is more than any real rise within spikeWithin: a bigger one is a misread.
	maxRise = 150
)

// EventKind says what happened.
type EventKind int

const (
	// GameStarted: both players are in, at 0%, with Stocks each.
	GameStarted EventKind = iota
	// StockLost: Side lost a stock and has Stocks left.
	StockLost
	// Spike: Side's percent rose quickly, From to To. A cool moment.
	Spike
	// GameWon: Side won the game, with Stocks left.
	GameWon
	// Unclear: a game ended in a way the watcher can't call, such as a
	// timeout, a quit or a disconnect. Reason says what was seen.
	Unclear
)

// Event is something that happened in a game. Side is 0 for the player on
// the left of the HUD, 1 for the right.
type Event struct {
	Kind     EventKind
	At       time.Time
	Side     int
	Stocks   int
	From, To int
	Reason   string
}

type read struct {
	at time.Time
	hud.Reading
}

// Tracker turns HUD reads into game events. The zero value is ready to use.
type Tracker struct {
	reads    []read
	playing  bool
	stocks   [2]int       // stocks left in the game being played
	lastSeen time.Time    // when the HUD was last shown
	shownAt  [2]time.Time // when each player's percent and stocks were last both shown
	started  time.Time    // when the game started
	since    time.Time    // when both players were first seen at 0% before a game
	percents [2][]sample  // recent sure percents, for spikes
	spiked   [2]time.Time // when each player's last spike was
}

type sample struct {
	at time.Time
	n  int
}

// Add takes the HUD read from a frame shown at a time, and returns what
// happened. Frames must come in order.
func (t *Tracker) Add(at time.Time, r hud.Reading) []Event {
	t.reads = append(t.reads, read{at, r})
	for len(t.reads) > 0 && at.Sub(t.reads[0].at) > window {
		t.reads = t.reads[1:]
	}
	if t.playing {
		return t.play(at)
	}
	return t.wait(at)
}

// wait looks for the start of a game: both players shown at 0% with the
// same number of stocks, for startAfter.
func (t *Tracker) wait(at time.Time) []Event {
	p0, ok0 := t.percent(0)
	p1, ok1 := t.percent(1)
	s0, sok0 := t.stockCount(0)
	s1, sok1 := t.stockCount(1)
	if !(ok0 && ok1 && sok0 && sok1 && p0 == 0 && p1 == 0 && s0 == s1 && s0 > 0) {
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
	return []Event{{Kind: GameStarted, At: at, Stocks: s0}}
}

func (t *Tracker) play(at time.Time) []Event {
	var events []Event
	shown := false
	for side := range 2 {
		n, ok := t.stockCount(side)
		if !ok {
			continue
		}
		shown = true
		if n < t.stocks[side] {
			t.stocks[side] = n
			events = append(events, Event{Kind: StockLost, At: at, Side: side, Stocks: n})
		}
	}
	for side := range 2 {
		p, ok := t.percent(side)
		if !ok {
			continue
		}
		shown = true
		// A player is still in while both their percent and their stocks
		// show: at a last KO either can go first.
		if _, ok := t.stockCount(side); ok {
			t.shownAt[side] = at
		}
		events = append(events, t.spike(at, side, p)...)
	}
	if shown {
		t.lastSeen = at
		return events
	}
	if at.Sub(t.lastSeen) < goneAfter {
		return events
	}

	// The HUD has gone: the game is over.
	t.playing = false
	t.reads = nil
	result := t.result(at)
	if loser := 1 - result.Side; result.Kind == GameWon && t.stocks[loser] > 0 {
		// The last KO, which no read of the stocks showed.
		events = append(events, Event{Kind: StockLost, At: t.shownAt[loser], Side: loser, Stocks: 0})
	}
	return append(events, result)
}

// result says who won a game that has just ended, if it ended on a last KO.
// The loser has had their stocks read as 0, or was on their last stock and
// their percent or stocks vanished at least lastKO before the winner's. The winner
// must have stocks left.
func (t *Tracker) result(at time.Time) Event {
	losers := 0
	loser := 0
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
	switch {
	case at.Sub(t.started) < minGame:
		return Event{Kind: Unclear, At: at, Reason: fmt.Sprintf("the game took only %d seconds: did the players reset it?", int(at.Sub(t.started).Seconds()))}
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

// spike reports a cool moment when a player's percent has risen by
// spikeRise within spikeWithin, at most once per spikeWithin.
func (t *Tracker) spike(at time.Time, side, p int) []Event {
	s := append(t.percents[side], sample{at, p})
	for len(s) > 0 && at.Sub(s[0].at) > spikeWithin {
		s = s[1:]
	}
	// A KO takes the percent back to 0: only rises since the last drop count.
	for i := len(s) - 1; i > 0; i-- {
		if s[i].n < s[i-1].n {
			s = s[i:]
			break
		}
	}
	t.percents[side] = s
	if rise := p - s[0].n; rise > maxRise {
		t.percents[side] = s[:len(s)-1] // a misread: forget it
	} else if rise >= spikeRise && at.Sub(t.spiked[side]) > spikeWithin {
		t.spiked[side] = at
		return []Event{{Kind: Spike, At: at, Side: side, From: s[0].n, To: p}}
	}
	return nil
}

// percent is a player's percent over the window: the value most sure reads
// agree on, if more than half of all reads do. A hidden percent is not ok.
func (t *Tracker) percent(side int) (int, bool) {
	return t.vote(func(r hud.Reading) (int, bool) {
		s := r[side]
		return s.Percent, s.PercentSure >= sure && s.Percent >= 0
	})
}

// stockCount is a player's stocks over the window, as percent is. While the
// stocks are hidden it is not ok.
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
