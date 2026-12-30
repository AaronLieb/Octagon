package watcher

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/hud"
)

// These pin what mutation testing (scripts/mutation.sh) found no test
// noticing a change to.

// On time, the right-hand player winning saves both players' stocks too.
func TestSessionSavesStocksOnTimeForTheRight(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
	s.Handle(ctx, []Event{{Kind: GameWon, At: t0.Add(7 * time.Minute), Side: 1, Stocks: 3, OnTime: true, LoserStocks: 2}})
	if want := (Game{Winner: 2, Stocks: [2]int{2, 3}}); len(api.last) != 1 || api.last[0] != want {
		t.Errorf("saved %+v, want %+v", api.last, want)
	}
}

// A combo on the right-hand player is the left's, for the damage it dealt.
func TestSessionCombosAreTheOtherPlayers(t *testing.T) {
	s := NewSession(newFake(), nil, 5)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
	m := s.combo(Event{Kind: Spike, At: t0.Add(time.Minute), Side: 1, From: 30, To: 95})
	if m.Side != 0 || m.Dealt != 65 || !strings.Contains(m.caption, "ALICE · 65% COMBO") {
		t.Errorf("combo = %+v, want Alice's 65%%", m)
	}
}

// The decoder follows a hit as big as the rules allow in the time: a second
// after a read of 10%, one of 10 + maxHit + maxRate.
func TestDecoderTakesTheBiggestHitAllowed(t *testing.T) {
	var d decoder
	at := feed(&d, t0, repeat(10, sureRead(10))...)
	at = at.Add(800 * time.Millisecond) // a second after the last read
	big := 10 + maxHit + maxRate
	feed(&d, at, repeat(10, sureRead(big))...)
	if path := d.pathForTest(); path[10] != big {
		t.Errorf("rose to %d%% at the hit, want %d%%: %v", path[10], big, path)
	}
}

// What a frame's guesses cost each percent: a guess its own likelihood, the
// percent with its digits misplaced less, any other least, and the HUD's
// top percent counts.
func TestEmission(t *testing.T) {
	cost := emission([]hud.Guess{{Percent: 133, P: 0.8}, {Percent: 999, P: 0.1}})
	for _, tt := range []struct {
		percent int
		like    float64
	}{
		{133, 0.8},
		{13, misplaced * 0.8},
		{999, 0.1},
		{50, misread + doubt*(1-0.8)},
	} {
		if got := math.Exp(-cost[tt.percent]); math.Abs(got-tt.like) > 1e-9 {
			t.Errorf("percent %d: likelihood %.4f, want %.4f", tt.percent, got, tt.like)
		}
	}
	if got := emission([]hud.Guess{{Percent: 1000, P: 1}}); len(got) != topPercent+1 {
		t.Errorf("%d percents", len(got))
	}
}

// Misplaced digits at their edges.
func TestMisplacedAsEdges(t *testing.T) {
	for _, tt := range []struct {
		p, v int
		want bool
	}{
		{10, 1, true}, {9, 0, false}, {0, 5, false}, {1, 19, true}, {1, 20, false},
		{1, 199, true}, {1, 200, false}, {13, 139, true}, {13, 140, false},
	} {
		if got := misplacedAs(tt.p, tt.v); got != tt.want {
			t.Errorf("misplacedAs(%d, %d) = %v, want %v", tt.p, tt.v, got, tt.want)
		}
	}
}

// A guess exactly as sure as sure is sure.
func TestSureOf(t *testing.T) {
	if got := sureOf([]hud.Guess{{Percent: 50, P: sure}, {Percent: 60, P: sure - 0.01}}); !slices.Equal(got, []int{50}) {
		t.Errorf("sureOf = %v, want [50]", got)
	}
}

// A KO time with nothing hidden before it ends the string at the last read;
// a stock read surely only at its first frame isn't estimated.
func TestDecoderEndWithoutAHiddenStart(t *testing.T) {
	var d decoder
	feed(&d, t0, sureRead(40))
	s, estimated := d.end(t0.Add(time.Second), nil)
	if !s.On || s.To != 40 || estimated {
		t.Errorf("end = %+v, estimated %v; want 40%%, read", s, estimated)
	}
}
