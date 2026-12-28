// Package watcher follows Super Smash Bros. Ultimate games on a stream from
// what the HUD shows (package hud), and reports their results to start.gg.
package watcher

import (
	"fmt"
	"github.com/charmbracelet/log"
	"time"

	"github.com/AaronLieb/octagon/characters"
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
	// buttonCheck is how short a game must be to be a button check: players
	// trying their controllers before a set, then taking their own stocks
	// at 0%.
	buttonCheck = 90 * time.Second
	// spikeRise and spikeWithin define a cool moment: a player's percent rising
	// by spikeRise within spikeWithin.
	spikeRise   = 40
	spikeWithin = 2 * time.Second
	// maxRise is more than any real rise within spikeWithin: a bigger one is a misread.
	maxRise = 150
	// stringGap ends a string of hits: the damage before a stock was taken
	// counts from when the player last went this long without being hit,
	// or from their respawn.
	stringGap = 2500 * time.Millisecond
	// maxHeal is the most a player heals at once: a bigger drop is a
	// misread, or a respawn, which the stocks say.
	maxHeal = 15
	// A rise of more than maxHit, plus maxRate a second since the last read
	// taken, is a misread: the reader has read 18.2% as 182.
	maxHit  = 70
	maxRate = 30
	// altRises is how many times the reads a string rejects must rise, as a
	// track of their own, for the string to take them: then it was the
	// string that was wrong. A misread holds still: the reader has read a
	// clear 133% as "1" for 7 s, and 69% as 690 for 6 s.
	altRises = 2
	// koWithin is the most a stock is counted after its KO, when its
	// percent was last read hidden.
	koWithin = 8 * time.Second
	// clockDelay is how long after a game starts (when the watcher sees both
	// players at 0% for startAfter) its clock starts: after 3, 2, 1, GO!
	// Measured at 2 to 2.5 s on eight games of Scrims Showdown 203.
	clockDelay = 2300 * time.Millisecond
	// clockSlack is how far the clock's end may be from where clockDelay puts it.
	clockSlack = 1500 * time.Millisecond
	// afterTime is how long after the clock runs out the HUD can still be up,
	// for TIME! and the start of sudden death. Ending later, the game was
	// paused, so the clock's end isn't known.
	afterTime = 10 * time.Second
	// suddenDeath is the percent both players are at in sudden death.
	suddenDeath = 300
	// The VS screen names the fighters for about 2 s, ending 3 to 5 s before
	// the game starts. They count if read namesSeen times within namesFor.
	namesFor  = 20 * time.Second
	namesSeen = 3
	// nameSure is how sure of each letter a name's read must be. The match
	// to a fighter's name and the vote over frames make up for a low bar:
	// over the VOD, no frame passing it named the wrong fighter.
	nameSure = 0.5
)

// EventKind says what happened.
type EventKind int

const (
	// GameStarted: both players are in, at 0%, with Stocks each, playing
	// Characters if the VS screen named them.
	GameStarted EventKind = iota
	// StockLost: Side lost a stock and has Stocks left.
	StockLost
	// Spike: Side's percent rose quickly, From to To. A cool moment.
	Spike
	// GameWon: Side won the game, with Stocks left. OnTime means it was won
	// when the clock ran out, and the loser had LoserStocks left.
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
	// OnTime and LoserStocks are for a GameWon when the clock ran out.
	OnTime      bool
	LoserStocks int
	// Characters are the fighters of a GameStarted, left then right: their
	// start.gg IDs, 0 if unknown.
	Characters [2]int
	// String is the damage Side took in the string that ended in a
	// StockLost: unknown (On false) when no percent was read.
	String String
	// ButtonCheck marks the end (GameWon or Unclear) of a game under
	// buttonCheck long in which more than half of the stocks lost were lost
	// at 0%. Before a set's first game, it was players checking their
	// controllers, not a game of the set.
	ButtonCheck bool
}

// String is a run of hits on a player, none more than stringGap after the
// last: what led up to a stock being taken.
type String struct {
	On bool
	// From is the percent before its first hit, To after its last.
	From, To int
	// Start is when its first hit landed, Last its last shown. KO is when
	// the percent vanished, at the hit that took the stock: its damage never
	// shows.
	Start, Last, KO time.Time
}

// Dealt is the damage the string dealt before the hit that took the stock.
func (s String) Dealt() int { return s.To - s.From }

type read struct {
	at time.Time
	hud.Reading
}

// Tracker turns HUD reads into game events. The zero value is ready to use,
// and leaves every timeout for a TO.
type Tracker struct {
	// Timer is the game clock of the ruleset, such as 7 minutes. When it runs
	// out, the player with more stocks wins, or with as many, the one at the
	// lower percent: sudden death doesn't count. 0 leaves timeouts Unclear.
	Timer time.Duration

	reads    []read
	playing  bool
	stocks   [2]int       // stocks left in the game being played
	lastSeen time.Time    // when the HUD was last shown
	shownAt  [2]time.Time // when each player's percent and stocks were last both shown
	started  time.Time    // when the game started
	since    time.Time    // when both players were first seen at 0% before a game
	percents [2][]sample  // recent sure percents, for spikes
	spiked   [2]time.Time // when each player's last spike was
	last     snapshot     // the last time both players were read in full
	sudden   bool         // the game went to sudden death
	peak     [2]int       // each player's highest percent since they last lost a stock
	lost     int          // stocks lost in the game
	atZero   int          // of them, lost without taking damage
	names    []names      // the fighters the VS screen named, since the last game
	strings  [2]String    // each player's string of hits so far, this stock
	hidden   [2]time.Time // when each player's percent last began to read hidden, as at a KO
	seen     [2]time.Time // when each player's string last took a read
	alts     [2]alt       // the reads each player's string rejected, as a track
}

// alt follows the reads a string rejects, by the same rules.
type alt struct {
	String
	seen  time.Time
	rises int
}

// names are the fighters named on the VS screen in a frame.
type names struct {
	at  time.Time
	ids [2]int
}

// snapshot is both players' stocks and percents at a moment.
type snapshot struct {
	at       time.Time
	stocks   [2]int
	percents [2]int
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
	t.named(at, r)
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
	t.last, t.sudden = snapshot{}, false
	t.peak, t.lost, t.atZero = [2]int{}, 0, 0
	t.strings, t.hidden, t.seen, t.alts = [2]String{}, [2]time.Time{}, [2]time.Time{}, [2]alt{}
	chars := t.fighters(at)
	t.names = nil
	return []Event{{Kind: GameStarted, At: at, Stocks: s0, Characters: chars}}
}

// named notes the fighters the VS screen names, if it is up: both sides
// must read as fighters or Miis, so that other screens with names don't count.
func (t *Tracker) named(at time.Time, r hud.Reading) {
	var ids [2]int
	for side := range ids {
		if r[side].NameSure < nameSure {
			return
		}
		id, ok := characters.FromScreen(r[side].Name)
		if !ok && !characters.IsMii(r[side].Name) {
			return
		}
		ids[side] = id // 0 for a Mii: which kind isn't known
	}
	t.names = append(t.names, names{at, ids})
}

// fighters are the fighters the VS screen named before a game: on each
// side, the one read most in the namesFor before it, if read at least
// namesSeen times and twice as often as any other.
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
		// The clock ran out on tied stocks. What follows doesn't count.
		t.sudden = true
		t.stocks = t.last.stocks
	}
	for side := range 2 {
		n, ok := t.stockCount(side)
		if !ok {
			continue
		}
		shown = true
		if n < t.stocks[side] && !t.sudden {
			for range t.stocks[side] - n {
				t.lose(side)
			}
			t.stocks[side] = n
			events = append(events, Event{Kind: StockLost, At: at, Side: side, Stocks: n, String: t.knockedOutBy(at, side)})
		}
	}
	for side := range 2 {
		t.noteHidden(at, side)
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
		if !t.sudden {
			events = append(events, t.spike(at, side, p)...)
			t.peak[side] = max(t.peak[side], p)
			t.follow(at, side, p)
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

	// The HUD has gone: the game is over.
	t.playing = false
	t.reads = nil
	result := t.result(at)
	if loser := 1 - result.Side; result.Kind == GameWon && !result.OnTime && t.stocks[loser] > 0 {
		// The last KO, which no read of the stocks showed.
		t.lose(loser)
		events = append(events, Event{Kind: StockLost, At: t.shownAt[loser], Side: loser, Stocks: 0, String: t.knockedOutBy(t.shownAt[loser], loser)})
	} else if loser, losers := t.knockedOut(); result.Kind == Unclear && losers == 1 && t.stocks[loser] > 0 {
		// A game too short to call still ended on a KO, for a button check.
		t.lose(loser)
	}
	result.ButtonCheck = at.Sub(t.started) < buttonCheck && t.lost > 0 && 2*t.atZero > t.lost
	return append(events, result)
}

// noteHidden notes when a player's percent begins to read hidden, from this
// frame's read alone: at a KO it is hidden for under a second.
func (t *Tracker) noteHidden(at time.Time, side int) {
	r := t.reads[len(t.reads)-1].Reading[side]
	if r.PercentSure < sure {
		return
	}
	if r.Percent < 0 {
		if prev := t.reads; len(prev) < 2 || prev[len(prev)-2].Reading[side].Percent >= 0 {
			t.hidden[side] = at
		}
	}
}

// follow follows a player's string of hits from their percent. Within a
// stock a percent only rises, but for small heals: a read that drops further
// is a misread, or the 0 of a respawn, and the string waits for the stocks
// to say which. A rise no hit could deal is a misread too. The reads it
// rejects make a track of their own, which it takes once that rises
// altRises times: a wrong read may have started it.
func (t *Tracker) follow(at time.Time, side, p int) {
	s, a := &t.strings[side], &t.alts[side]
	if !s.On {
		*s = String{On: true, From: p, To: p, Start: at, Last: at}
		t.seen[side], *a = at, alt{}
		return
	}
	if took, _ := take(s, t.seen[side], at, p); took {
		t.seen[side], *a = at, alt{}
		return
	}
	if shifted(p, s.To) {
		return
	}
	if !a.On {
		a.String, a.seen = String{On: true, From: p, To: p, Start: at, Last: at}, at
		return
	}
	took, rose := take(&a.String, a.seen, at, p)
	if took {
		a.seen = at
	}
	if rose {
		a.rises++
	}
	if a.rises >= altRises {
		log.Debug("A string took the reads it rejected", "side", side, "was", s.To, "now", a.To)
		*s, t.seen[side], *a = a.String, at, alt{}
	}
}

// shifted says whether a read is a percent near a string's with its digits
// in the wrong places, as the reader reads them: 133 as 1 or 13, or 69.0
// as 690.
func shifted(p, to int) bool {
	lo, hi := to-maxHeal, to+maxHit
	if p >= 100 && p/10 >= lo && p/10 <= hi {
		return true // a decimal read as a digit
	}
	for scale := 10; scale <= 100 && p > 0; scale *= 10 {
		// Digits dropped: p is the first digits of a percent near the string's.
		if p*scale+scale-1 >= lo && p*scale <= hi {
			return true
		}
	}
	return false
}

// take adds a read to a string, if it can be the string's next: whether it
// took it, and whether the percent rose.
func take(s *String, seen, at time.Time, p int) (took, rose bool) {
	since := at.Sub(seen).Seconds()
	if p < s.To-maxHeal || float64(p-s.To) > maxHit+maxRate*since {
		return false, false
	}
	switch {
	case p < s.To:
		s.To = p // a heal
	case p > s.To:
		if at.Sub(s.Last) > stringGap {
			s.From, s.Start = s.To, at // a new string
		}
		s.To, s.Last, rose = p, at, true
	}
	return true, rose
}

// knockedOutBy is the string that ended in a player's stock being taken,
// counted at a time when its icon goes at the respawn. The next starts from
// there.
func (t *Tracker) knockedOutBy(at time.Time, side int) String {
	ko := t.hidden[side]
	if at.Sub(ko) > koWithin || ko.Before(t.strings[side].Last) {
		ko = time.Time{} // not seen to vanish
	}
	s := t.strings[side].endedAt(ko)
	t.strings[side], t.hidden[side] = String{}, time.Time{}
	return s
}

// endedAt ends a string with the KO at a time, when the percent vanished:
// zero if it wasn't seen to. A KO more than stringGap after the last hit
// came alone.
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

// lose counts a stock a player lost, and whether they had taken damage.
func (t *Tracker) lose(side int) {
	t.lost++
	if t.peak[side] == 0 {
		t.atZero++
	}
	t.peak[side] = 0
}

// result says who won a game that has just ended, if it ended on a last KO.
// The loser has had their stocks read as 0, or was on their last stock and
// their percent or stocks vanished at least lastKO before the winner's. The winner
// must have stocks left.
func (t *Tracker) result(at time.Time) Event {
	loser, losers := t.knockedOut()
	// The HUD was still up when the clock ran out, and both players' panels
	// went together, as at TIME!
	together := t.shownAt[0].Sub(t.shownAt[1]).Abs() < lastKO
	timedOut := t.Timer > 0 && t.atClockEnd(t.lastSeen)
	switch {
	case at.Sub(t.started) < minGame:
		return Event{Kind: Unclear, At: at, Reason: fmt.Sprintf("the game took only %d seconds: did the players reset it?", int(at.Sub(t.started).Seconds()))}
	case t.sudden:
		return t.onTime(at)
	case losers == 0 && timedOut && together:
		// Both players were read in full until the end: nobody was knocked
		// out without their stock icon having gone yet.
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

// knockedOut is who lost the game on a last KO, and how many players look
// like they did. The loser has had their stocks read as 0, or was on their
// last stock and their percent or stocks vanished at least lastKO before the
// winner's, who has stocks left.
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

// atClockEnd reports whether a time is when the game's clock ran out, if it
// wasn't paused, or the few seconds after.
func (t *Tracker) atClockEnd(at time.Time) bool {
	end := t.started.Add(clockDelay + t.Timer)
	return !at.Before(end.Add(-clockSlack)) && !at.After(end.Add(afterTime))
}

// onTime says who won when the clock ran out: who had more stocks, or with
// as many, the lower percent.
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

// Percents are each side's percent in the game being played, left then
// right: -1 while it isn't shown, as after a KO, and between games.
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
