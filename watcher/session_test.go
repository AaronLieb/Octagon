package watcher

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/api/wire"
)

type save struct {
	winners []int
	final   bool
}

type fakeOctagon struct {
	set      Set
	onStage  bool
	saved    []Game // games saved on start.gg: before the watcher started, then its own
	swapped  bool
	saveErr  error
	replayed int
	play     []int // clips a TO picked, sent with the next status only
	clear    int   // a set whose clips a TO deleted, sent with the next status only
	bestOf   int   // what a TO said the set is, 0 for nothing

	saves    []save
	last     []Game
	statuses []Status
}

// OnStream answers as the API does, with a TO's best of over the event's.
func (f *fakeOctagon) OnStream(context.Context) (Set, bool, error) {
	set := f.set
	if f.bestOf != 0 {
		set.BestOf = f.bestOf
	}
	return set, f.onStage, nil
}

func (f *fakeOctagon) Progress(context.Context, Set) ([]Game, error) {
	return slices.Clone(f.saved), nil
}

func (f *fakeOctagon) Save(_ context.Context, _ Set, games []Game, final bool) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	var winners []int
	for _, g := range games {
		winners = append(winners, g.Winner)
	}
	f.saves = append(f.saves, save{winners, final})
	f.last = slices.Clone(games)
	f.saved = slices.Clone(games)
	return nil
}

func (f *fakeOctagon) Status(_ context.Context, s Status) (Settings, error) {
	f.statuses = append(f.statuses, s)
	play, clear := f.play, f.clear
	f.play, f.clear = nil, 0
	return Settings{Swapped: f.swapped, Replayed: f.replayed, Play: play, Clear: clear, BestOf: f.bestOf}, nil
}

type fakeClipper struct {
	mu      sync.Mutex
	n       int
	played  chan []Clip
	deleted []string
}

func (c *fakeClipper) Delete(file string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deleted = append(c.deleted, file)
	return nil
}

func (c *fakeClipper) Save() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return fmt.Sprintf("clip%d.mkv", c.n), nil
}

func (c *fakeClipper) Play(clips []Clip) error {
	c.played <- clips
	return nil
}

var t0 = time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)

// game plays a game won by side, with a stock lost by the other at the start.
func game(s *Session, at time.Time, side int) time.Time {
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at, Stocks: 3}})
	s.Handle(ctx, []Event{{Kind: StockLost, At: at.Add(time.Minute), Side: 1 - side, Stocks: 2}})
	s.Tick(ctx, at.Add(time.Minute+clipDelay))
	end := at.Add(4 * time.Minute)
	s.Handle(ctx, []Event{{Kind: GameWon, At: end, Side: side, Stocks: 1}})
	return end.Add(time.Minute)
}

func newFake() *fakeOctagon {
	return &fakeOctagon{set: Set{ID: 100, Entrant1: 11, Entrant2: 22, Player1: "Alice", Player2: "Bob"}, onStage: true}
}

// newPlayingSession is a session that plays its clips once a set is
// reported, as the tests of playing them expect: the watcher has it off.
func newPlayingSession(api Octagon, clipper Clipper, streamID int) *Session {
	s := NewSession(api, clipper, streamID)
	s.autoPlay = true
	return s
}

func TestSessionDoesntPlayClipsWithoutAutoPlay(t *testing.T) {
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := NewSession(newFake(), clips, 5)
	at := game(s, t0, 0)
	at = game(s, at, 0)
	game(s, at, 0)
	select {
	case got := <-clips.played:
		t.Errorf("played %v at the end of the set, with auto-play off", got)
	case <-time.After(200 * time.Millisecond):
	}
	if len(s.savedClips()) != 3 {
		t.Errorf("saved %d clips, want 3 for a TO to play", len(s.savedClips()))
	}
}

func TestSessionReportsASet(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	at := game(s, t0, 0)
	at = game(s, at, 0)
	game(s, at, 0)

	// The set's length isn't known, so it is a best of 5.
	want := []save{{[]int{1}, false}, {[]int{1, 1}, false}, {[]int{1, 1, 1}, true}}
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want %v", api.saves, want)
	}
	select {
	case files := <-clips.played:
		if len(files) != 3 {
			t.Errorf("played %v, want a clip of each game's lost stock", files)
		}
	case <-time.After(time.Second):
		t.Error("no replays played at the end of the set")
	}
}

func TestSessionReportsABestOf3AtTwoWins(t *testing.T) {
	tests := []struct {
		name  string
		sides []int // each game's winner's side
		want  []save
	}{
		{"2-0", []int{0, 0}, []save{{[]int{1}, false}, {[]int{1, 1}, true}}},
		{"2-1", []int{0, 1, 1}, []save{{[]int{1}, false}, {[]int{1, 2}, false}, {[]int{1, 2, 2}, true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newFake()
			api.set.BestOf = 3
			s := NewSession(api, nil, 5)
			at := t0
			for _, side := range tt.sides {
				at = game(s, at, side)
			}
			if fmt.Sprint(api.saves) != fmt.Sprint(tt.want) {
				t.Errorf("saves = %v, want %v", api.saves, tt.want)
			}
		})
	}
}

func TestSessionDoesntReportABestOf5AtTwoWins(t *testing.T) {
	api := newFake()
	api.set.BestOf = 5
	s := NewSession(api, nil, 5)
	at := t0
	for _, side := range []int{0, 1, 0} {
		at = game(s, at, side)
	}
	want := []save{{[]int{1}, false}, {[]int{1, 2}, false}, {[]int{1, 2, 1}, false}}
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Fatalf("saves at 2-1 = %v, want %v", api.saves, want)
	}
	game(s, at, 0)
	want = append(want, save{[]int{1, 2, 1, 1}, true})
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves at 3-1 = %v, want %v", api.saves, want)
	}
}

func TestSessionReportsOnceATOSaysBestOf3(t *testing.T) {
	api := newFake()
	api.set.BestOf = 5
	s := NewSession(api, nil, 5)
	at := game(s, t0, 0)
	at = game(s, at, 0)
	s.Tick(context.Background(), at)
	want := []save{{[]int{1}, false}, {[]int{1, 1}, false}}
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Fatalf("saves = %v, want %v", api.saves, want)
	}

	api.bestOf = 3
	s.Tick(context.Background(), at.Add(statusEvery))
	want = append(want, save{[]int{1, 1}, true})
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves after a TO said best of 3 = %v, want %v", api.saves, want)
	}
	s.Tick(context.Background(), at.Add(2*statusEvery))
	if len(api.saves) != len(want) {
		t.Errorf("saves = %v, want the set reported once", api.saves)
	}
}

func TestSessionTakesATOsBestOf5OverTheEvents(t *testing.T) {
	api := newFake()
	api.set.BestOf = 3
	api.bestOf = 5
	s := NewSession(api, nil, 5)
	at := game(s, t0, 0)
	at = game(s, at, 0)
	game(s, at, 0)
	want := []save{{[]int{1}, false}, {[]int{1, 1}, false}, {[]int{1, 1, 1}, true}}
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want %v", api.saves, want)
	}
}

func TestSessionCaptionsClips(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	api.swapped = true // Bob on the left
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	at := t0
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at, Stocks: 3}})
	s.Tick(ctx, at) // hears the swap
	// A combo on Alice, on the right, then Bob takes her stock within the
	// clip's delay: one clip, captioned for the stock, from before the combo.
	s.Handle(ctx, []Event{{Kind: Spike, At: at.Add(30 * time.Second), Side: 1, From: 20, To: 75}})
	s.Handle(ctx, []Event{{Kind: StockLost, At: at.Add(32 * time.Second), Side: 1, Stocks: 2}})
	s.Tick(ctx, at.Add(32*time.Second+clipDelay))
	// A combo alone, by Alice.
	s.Handle(ctx, []Event{{Kind: Spike, At: at.Add(time.Minute), Side: 0, From: 0, To: 48}})
	s.Tick(ctx, at.Add(time.Minute+clipDelay))
	// Alice's last stock.
	// A string from 20% to 140% in 8 s, ending in the KO.
	str := String{On: true, From: 20, To: 140, Start: at.Add(110 * time.Second), Last: at.Add(118 * time.Second), KO: at.Add(118 * time.Second), Estimated: true}
	s.Handle(ctx, []Event{{Kind: StockLost, At: at.Add(2 * time.Minute), Side: 1, Stocks: 0, String: str}})
	s.Handle(ctx, []Event{{Kind: GameWon, At: at.Add(2*time.Minute + 2*time.Second), Side: 0, Stocks: 3}})
	s.Tick(ctx, at.Add(2*time.Minute+clipDelay))
	at = game(s, at.Add(3*time.Minute), 0)
	game(s, at, 0)

	select {
	case got := <-clips.played:
		want := []Clip{
			// To afterMoment past the stock, counted at 32 s.
			{Game: 1, Caption: "GAME 1 · BOB TAKES A STOCK", Last: clipDelay + 2*time.Second + spikeWithin + spikeLead, Cut: clipDelay - afterMoment, From: t0.Add(30*time.Second - spikeWithin - spikeLead),
				Moment: Moment{Kind: "stock", Side: 0, Dealt: -1, KOPercent: -1, In: 32 * time.Second}},
			{Game: 1, Caption: "GAME 1 · ALICE · 48% COMBO", Last: clipDelay + spikeWithin + spikeLead, Cut: clipDelay - afterMoment, From: t0.Add(time.Minute - spikeWithin - spikeLead),
				Moment: Moment{Kind: "combo", Side: 1, Dealt: 48, KOPercent: -1, Took: spikeWithin, In: time.Minute}},
			// From a second before the string, timed at its last hit, to
			// afterGame past the KO, 2 s before the stock was counted.
			{Game: 1, Caption: "GAME 1 · BOB WINS IT", Last: clipDelay + 11*time.Second, Cut: clipDelay + 2*time.Second - afterGame, From: t0.Add(109 * time.Second),
				Moment: Moment{Kind: "game", Side: 0, Dealt: 120, KOPercent: 140, KOEstimated: true, Took: 8 * time.Second, In: 118 * time.Second}},
		}
		for i := range got {
			got[i].File, got[i].ID = "", 0 // saved in the background, numbered in any order
		}
		if len(got) < 3 || fmt.Sprint(got[:3]) != fmt.Sprint(want) {
			t.Errorf("clips = %+v,\nwant %+v first", got, want)
		}
	case <-time.After(time.Second):
		t.Error("no replays played at the end of the set")
	}
}

func TestSessionPlaysAClipATOPicks(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	at := game(s, t0, 0)
	game(s, at, 1)
	now := at.Add(10 * time.Minute)
	s.Tick(ctx, now)
	s.saving.Wait()

	// The stream page is told of the set's clips, in the order they happened.
	s.Tick(ctx, now.Add(statusEvery))
	st := api.statuses[len(api.statuses)-1]
	if len(st.Clips) != 2 || st.Clips[0].Game != 1 || st.Clips[1].Game != 2 || st.Clips[1].Caption != "GAME 2 · BOB TAKES A STOCK" {
		t.Fatalf("clips sent = %+v, want one for each game", st.Clips)
	}
	// Alice took game 1's stock, Bob game 2's, a minute in.
	for i, entrant := range []wire.Entrant{1, 2} {
		if c := st.Clips[i]; c.Entrant != entrant || c.Kind != "stock" || c.InGame != 60 || c.Dealt != -1 {
			t.Errorf("clip %d sent = %+v, want a stock by entrant %d a minute in", i+1, c, entrant)
		}
	}

	// A TO picks game 2's: it plays alone.
	api.play = []int{st.Clips[1].ID}
	s.Tick(ctx, now.Add(2*statusEvery))
	select {
	case got := <-clips.played:
		if len(got) != 1 || got[0].ID != st.Clips[1].ID {
			t.Errorf("played %+v, want game 2's clip", got)
		}
	case <-time.After(time.Second):
		t.Error("the clip picked didn't play")
	}

	// One it doesn't have plays nothing.
	api.play = []int{999}
	s.Tick(ctx, now.Add(3*statusEvery))
	select {
	case got := <-clips.played:
		t.Errorf("played %+v for an unknown clip", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestSessionKeepsClipsUntilTheNextSet(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	at := game(s, t0, 0)
	at = game(s, at, 0)
	at = game(s, at, 0) // Alice wins 3 - 0: the replays play
	<-clips.played
	status := func() Status {
		s.Tick(ctx, at)
		at = at.Add(statusEvery)
		return api.statuses[len(api.statuses)-1]
	}
	if st := status(); len(st.Clips) != 3 || st.ClipsOf != 100 {
		t.Fatalf("after the set: clips %+v of %d, want its 3", st.Clips, st.ClipsOf)
	}

	// Nothing on stream at the next game: the clips stay.
	api.onStage = false
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at, Stocks: 3}})
	if st := status(); st.SetID != 0 || len(st.Clips) != 3 || st.ClipsOf != 100 {
		t.Errorf("with no set: clips %+v of %d, want the last set's", st.Clips, st.ClipsOf)
	}

	// The next set starts: they go.
	api.onStage, api.set, api.saved = true, Set{ID: 101, Entrant1: 33, Entrant2: 44, Player1: "Carol", Player2: "Dan"}, nil
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at, Stocks: 3}})
	if st := status(); len(st.Clips) != 0 || st.ClipsOf != 0 {
		t.Errorf("next set: clips %+v of %d, want none", st.Clips, st.ClipsOf)
	}
}

func TestSessionDeletesClipsATOClears(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	at := game(s, t0, 0)
	at = game(s, at, 1)
	s.saving.Wait()

	// Another set's clear changes nothing.
	api.clear = 99
	s.Tick(ctx, at)
	if len(s.savedClips()) != 2 || len(clips.deleted) != 0 {
		t.Fatalf("another set's clear: clips %d, deleted %v", len(s.savedClips()), clips.deleted)
	}

	api.clear = 100
	s.Tick(ctx, at.Add(statusEvery))
	slices.Sort(clips.deleted)
	if len(s.savedClips()) != 0 || fmt.Sprint(clips.deleted) != "[clip1.mkv clip2.mkv]" {
		t.Errorf("clips %+v left, deleted %v: want both deleted", s.savedClips(), clips.deleted)
	}
	// The page hears there are none.
	s.Tick(ctx, at.Add(2*statusEvery))
	if st := api.statuses[len(api.statuses)-1]; len(st.Clips) != 0 {
		t.Errorf("clips sent after clearing: %+v", st.Clips)
	}

	// The set's later moments are clipped as usual.
	game(s, at.Add(3*time.Minute), 0)
	s.saving.Wait()
	if got := s.savedClips(); len(got) != 1 || got[0].Game != 3 {
		t.Errorf("clips after clearing = %+v, want game 3's", got)
	}
}

func TestSessionSavesAnOverdueClipApart(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
	// No tick saves the first stock's clip before the second stock is lost.
	s.Handle(ctx, []Event{{Kind: StockLost, At: t0.Add(30 * time.Second), Side: 1, Stocks: 2}})
	s.Handle(ctx, []Event{{Kind: StockLost, At: t0.Add(90 * time.Second), Side: 1, Stocks: 1}})
	s.Tick(ctx, t0.Add(90*time.Second+clipDelay))
	s.saving.Wait()
	s.mu.Lock()
	got := slices.Clone(s.clips)
	s.mu.Unlock()
	slices.SortFunc(got, func(a, b Clip) int { return a.From.Compare(b.From) })
	// The first is saved a minute late: the buffer keeps only longestClip.
	if len(got) != 2 || got[0].Last != longestClip || got[1].Last != clipDelay+koLead {
		t.Errorf("clips = %+v, want one for each stock", got)
	}
}

// The game's last stock is counted once the HUD has gone, long after the KO:
// its clip still shows the string before it.
func TestSessionClipsTheLastStockFromItsString(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
	ko := t0.Add(2 * time.Minute)
	str := String{On: true, From: 60, To: 100, Start: ko.Add(-6 * time.Second), Last: ko.Add(-time.Second), KO: ko}
	counted := ko.Add(9 * time.Second)
	s.Handle(ctx, []Event{{Kind: StockLost, At: ko, Side: 1, Stocks: 0, String: str}})
	s.Tick(ctx, counted)
	s.saving.Wait()
	got := s.savedClips()
	if len(got) != 1 {
		t.Fatalf("clips = %+v, want the last stock's", got)
	}
	if c := got[0]; !c.From.Equal(str.Start.Add(-stringLead)) || c.Last != counted.Sub(c.From) {
		t.Errorf("clip from %s for %s, want from a second before the string, %s, to when it was saved", c.From, c.Last, str.Start.Add(-stringLead))
	}
	if c := got[0]; c.Cut != 9*time.Second-afterGame {
		t.Errorf("cut = %s, want the clip to end afterGame past the KO, %s", c.Cut, 9*time.Second-afterGame)
	}
}

func TestSessionSwap(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	at := game(s, t0, 0) // entrant 1 seems to win, from the left

	// A TO says entrant 1 is on the right.
	api.swapped = true
	s.Tick(context.Background(), at)
	at = game(s, at.Add(time.Minute), 0)
	game(s, at, 0)

	want := []save{{[]int{1}, false}, {[]int{2}, false}, {[]int{2, 2}, false}, {[]int{2, 2, 2}, true}}
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want %v", api.saves, want)
	}
}

func TestSessionCarriesOnASetStarted(t *testing.T) {
	api := newFake()
	saved := Game{Winner: 2, Stocks: [2]int{0, 2}, P1Char: "Mario", P2Char: "Fox"}
	api.saved = []Game{saved}
	api.swapped = true // and the swap doesn't change games saved before
	s := NewSession(api, nil, 5)
	s.Tick(context.Background(), t0)
	at := game(s, t0, 1) // entrant 1, on the right
	at = game(s, at, 1)
	game(s, at, 1)

	want := []save{{[]int{2, 1}, false}, {[]int{2, 1, 1}, false}, {[]int{2, 1, 1, 1}, true}}
	if fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want %v", api.saves, want)
	}
	if api.last[0] != saved {
		t.Errorf("game 1 saved again as %+v, want it kept as %+v", api.last[0], saved)
	}
}

func TestSessionSavesStocks(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	game(s, t0, 1) // won from the right, with 1 stock left
	if want := (Game{Winner: 2, Stocks: [2]int{0, 1}}); api.last[0] != want {
		t.Errorf("saved %+v, want %+v", api.last[0], want)
	}

	// The winner was entrant 1 after all: their stocks go with them.
	api.swapped = true
	s.Tick(context.Background(), t0.Add(time.Hour))
	if want := (Game{Winner: 1, Stocks: [2]int{1, 0}}); api.last[0] != want {
		t.Errorf("saved %+v after the swap, want %+v", api.last[0], want)
	}
}

func TestSessionSavesCharacters(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	ctx := context.Background()
	// Palutena on the left, Captain Falcon on the right; the right wins.
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3, Characters: [2]int{1316, 1274}}})
	s.Tick(ctx, t0.Add(time.Minute))
	if got := api.statuses[len(api.statuses)-1].Characters; got != [2]string{"Palutena", "Captain Falcon"} {
		t.Errorf("status characters = %v", got)
	}
	s.Handle(ctx, []Event{{Kind: GameWon, At: t0.Add(3 * time.Minute), Side: 1, Stocks: 2}})
	if want := (Game{Winner: 2, Stocks: [2]int{0, 2}, P1Char: "Palutena", P2Char: "Captain Falcon"}); api.last[0] != want {
		t.Errorf("saved %+v, want %+v", api.last[0], want)
	}

	// Entrant 1 was on the right: Captain Falcon is theirs.
	api.swapped = true
	s.Tick(ctx, t0.Add(time.Hour))
	if want := (Game{Winner: 1, Stocks: [2]int{2, 0}, P1Char: "Captain Falcon", P2Char: "Palutena"}); api.last[0] != want {
		t.Errorf("saved %+v after the swap, want %+v", api.last[0], want)
	}

	// A game whose VS screen wasn't read has no characters.
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0.Add(2 * time.Hour), Stocks: 3}})
	s.Handle(ctx, []Event{{Kind: GameWon, At: t0.Add(2*time.Hour + 3*time.Minute), Side: 0, Stocks: 1}})
	if want := (Game{Winner: 2, Stocks: [2]int{0, 1}}); api.last[1] != want { // the left is entrant 2 now
		t.Errorf("saved %+v, want %+v", api.last[1], want)
	}
}

func TestSessionStopsWhenUnclear(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	at := game(s, t0, 0)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at, Stocks: 3}, {Kind: Unclear, At: at.Add(7 * time.Minute), Reason: "a timeout"}})
	game(s, at.Add(8*time.Minute), 0) // a game after it isn't reported either

	if len(api.saves) != 1 {
		t.Errorf("saves = %v, want only game 1's", api.saves)
	}
	s.Tick(ctx, at.Add(time.Hour))
	if got := api.statuses[len(api.statuses)-1].Problem; got == "" {
		t.Error("no problem shown on the stream page")
	}
}

func TestSessionWithoutASetOnStream(t *testing.T) {
	api := newFake()
	api.onStage = false
	s := NewSession(api, nil, 5)
	game(s, t0, 0)
	if len(api.saves) != 0 {
		t.Errorf("saved %v with no set on stream", api.saves)
	}
}

func TestSessionSavesStocksOnTime(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
	s.Handle(ctx, []Event{{Kind: GameWon, At: t0.Add(7 * time.Minute), Side: 0, Stocks: 2, OnTime: true, LoserStocks: 1}})
	if want := (Game{Winner: 1, Stocks: [2]int{2, 1}}); len(api.last) != 1 || api.last[0] != want {
		t.Errorf("saved %+v, want %+v", api.last, want)
	}
}

func TestSessionRetries(t *testing.T) {
	api := newFake()
	api.saveErr = errors.New("start.gg is down")
	s := NewSession(api, nil, 5)
	at := game(s, t0, 0)
	api.saveErr = nil
	s.Tick(context.Background(), at.Add(-time.Minute+retryEvery))
	if want := []save{{[]int{1}, false}}; fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want %v", api.saves, want)
	}
}

func TestSessionStopsWhenATOReported(t *testing.T) {
	api := newFake()
	api.saveErr = ErrReported
	s := NewSession(api, nil, 5)
	game(s, t0, 0)
	if !s.done || s.pending {
		t.Error("kept trying to save a set a TO reported")
	}
}

// unsure plays a game whose end the watcher can't make out, and returns when
// the next can start.
func unsure(s *Session, at time.Time) time.Time {
	s.Handle(context.Background(), []Event{{Kind: GameStarted, At: at, Stocks: 3}, {Kind: Unclear, At: at.Add(2 * time.Minute), Reason: "a quit"}})
	return at.Add(3 * time.Minute)
}

func TestSessionCarriesOnOnceATOReportsTheGame(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	ctx := context.Background()
	at := unsure(s, game(s, t0, 0))
	s.Tick(ctx, at)
	if got := api.statuses[len(api.statuses)-1]; got.Unsure != 2 || got.Problem == "" {
		t.Fatalf("status = %+v, want game 2 unsure", got)
	}

	// A TO reports game 2 from the stream page: the watcher reports game 3.
	api.saved = append(api.saved, Game{Winner: 2})
	game(s, at, 0)
	if want := []save{{[]int{1}, false}, {[]int{1, 2, 1}, false}}; fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want %v", api.saves, want)
	}
	if s.problem != "" || s.unsure != 0 {
		t.Errorf("problem = %q, unsure = %d; want none", s.problem, s.unsure)
	}
}

func TestSessionCarriesOnAfterAReplay(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	ctx := context.Background()
	at := unsure(s, game(s, t0, 0))

	// A TO says game 2 was replayed: the next game is game 2.
	api.replayed = 2
	s.Tick(ctx, at)
	game(s, at, 1)
	if want := []save{{[]int{1}, false}, {[]int{1, 2}, false}}; fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want %v", api.saves, want)
	}
}

func TestSessionWaitsForTheUnsureGame(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	at := unsure(s, game(s, t0, 0))
	game(s, at, 0) // nobody has reported game 2, so this can't be game 3
	if len(api.saves) != 1 || s.unsure != 2 {
		t.Errorf("saves = %v, unsure = %d; want only game 1's, game 2 unsure", api.saves, s.unsure)
	}
}

func TestSessionStatus(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	ctx := context.Background()
	at := game(s, t0, 0)
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at, Stocks: 3}})
	s.Seen(at, [2]int{87, -1})
	api.saveErr = errors.New("start.gg is down")
	s.Handle(ctx, []Event{{Kind: GameWon, At: at.Add(150 * time.Second), Side: 1, Stocks: 2}})
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at.Add(4 * time.Minute), Stocks: 3}})
	s.Tick(ctx, at.Add(5*time.Minute))

	got := api.statuses[len(api.statuses)-1]
	if fmt.Sprint(got.Lengths) != "[240 150]" || got.Percents != [2]int{87, -1} {
		t.Errorf("lengths = %v, percents = %v; want [240 150], [87 -1]", got.Lengths, got.Percents)
	}
	if got.Started == nil || !got.Started.Equal(at.Add(4*time.Minute)) {
		t.Errorf("started = %v, want game 3's start", got.Started)
	}
	if got.Retrying == nil || got.Retrying.Tries != 2 || !got.Retrying.Since.Equal(at.Add(150*time.Second)) {
		t.Errorf("retrying = %+v, want 2 tries since game 2 ended", got.Retrying)
	}
}

func TestSessionDropsAButtonCheck(t *testing.T) {
	for _, kind := range []EventKind{GameWon, Unclear} {
		api := newFake()
		clips := &fakeClipper{played: make(chan []Clip, 1)}
		s := newPlayingSession(api, clips, 5)
		ctx := context.Background()
		s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
		s.Handle(ctx, []Event{{Kind: StockLost, At: t0.Add(10 * time.Second), Side: 0, Stocks: 2}})
		s.Handle(ctx, []Event{{Kind: kind, At: t0.Add(40 * time.Second), Side: 1, Stocks: 3, ButtonCheck: true}})
		s.Tick(ctx, t0.Add(time.Minute))
		if len(api.saves) != 0 || s.problem != "" || len(s.clips) != 0 {
			t.Errorf("%v: saves = %v, problem = %q, clips = %v; want a button check dropped", kind, api.saves, s.problem, s.clips)
		}
		game(s, t0.Add(2*time.Minute), 0)
		if want := []save{{[]int{1}, false}}; fmt.Sprint(api.saves) != fmt.Sprint(want) {
			t.Errorf("%v: saves = %v, want game 1 after the button check", kind, api.saves)
		}
	}
}

func TestSessionKeepsAButtonCheckAfterGameOne(t *testing.T) {
	api := newFake()
	s := NewSession(api, nil, 5)
	ctx := context.Background()
	at := game(s, t0, 0)
	s.Handle(ctx, []Event{{Kind: GameStarted, At: at, Stocks: 3}, {Kind: GameWon, At: at.Add(80 * time.Second), Side: 1, Stocks: 3, ButtonCheck: true}})
	if want := []save{{[]int{1}, false}, {[]int{1, 2}, false}}; fmt.Sprint(api.saves) != fmt.Sprint(want) {
		t.Errorf("saves = %v, want game 2 counted", api.saves)
	}
}

func TestCutAfter(t *testing.T) {
	from := t0.Add(-10 * time.Second)
	for _, tc := range []struct {
		name         string
		until, saved time.Time
		want         time.Duration
	}{
		{"ends before the save", t0, t0.Add(4500 * time.Millisecond), 4500 * time.Millisecond},
		{"ends at the save", t0, t0, 0},
		{"ends after the save", t0.Add(time.Second), t0, 0},
		{"over before the replay starts", from.Add(-time.Second), t0, 0},
		{"ends as the replay starts", from, t0, 10 * time.Second},
	} {
		if got := cutAfter(from, tc.until, tc.saved); got != tc.want {
			t.Errorf("%s: cutAfter = %s, want %s", tc.name, got, tc.want)
		}
	}
}

// A combo's clip runs on while its victim's percent keeps rising, and ends
// afterMoment past their last hit.
func TestSessionClipsAComboToItsLastHit(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
	spike := t0.Add(time.Minute)
	s.Seen(spike.Add(-time.Second), [2]int{10, 20})
	s.Handle(ctx, []Event{{Kind: Spike, At: spike, Side: 1, From: 20, To: 65}})
	s.Seen(spike, [2]int{10, 65})
	s.Seen(spike.Add(time.Second), [2]int{10, 80})
	// The attacker taking damage, or the victim's percent holding, doesn't.
	s.Seen(spike.Add(1500*time.Millisecond), [2]int{25, 80})
	s.Seen(spike.Add(2*time.Second), [2]int{25, 80})
	s.Tick(ctx, spike.Add(clipDelay))
	s.saving.Wait()
	got := s.savedClips()
	if len(got) != 1 || got[0].Cut != clipDelay-time.Second-afterMoment {
		t.Errorf("clips = %+v, want one cut %s from its end", got, clipDelay-time.Second-afterMoment)
	}
}

// A stock taken ends the combo before it: hits after the respawn don't
// stretch the clip.
func TestSessionEndsAComboClipAtTheStock(t *testing.T) {
	api := newFake()
	clips := &fakeClipper{played: make(chan []Clip, 1)}
	s := newPlayingSession(api, clips, 5)
	ctx := context.Background()
	s.Handle(ctx, []Event{{Kind: GameStarted, At: t0, Stocks: 3}})
	spike := t0.Add(time.Minute)
	s.Seen(spike.Add(-time.Second), [2]int{10, 20})
	s.Handle(ctx, []Event{{Kind: Spike, At: spike, Side: 1, From: 20, To: 65}})
	ko := spike.Add(time.Second)
	s.Handle(ctx, []Event{{Kind: StockLost, At: ko.Add(time.Second), Side: 1, Stocks: 2,
		String: String{On: true, From: 20, To: 90, Start: spike.Add(-time.Second), Last: spike, KO: ko}}})
	s.Seen(ko.Add(1500*time.Millisecond), [2]int{10, 0})
	s.Seen(ko.Add(3*time.Second), [2]int{10, 12})
	saved := ko.Add(time.Second + clipDelay)
	s.Tick(ctx, saved)
	s.saving.Wait()
	got := s.savedClips()
	if want := saved.Sub(ko.Add(afterMoment)); len(got) != 1 || got[0].Cut != want {
		t.Errorf("clips = %+v, want one cut %s from its end", got, want)
	}
	s.Tick(ctx, saved.Add(statusEvery))
	// It plays from koLead before the stock was counted to afterMoment past the KO: 6.5 s.
	if st := api.statuses; len(st[len(st)-1].Clips) != 1 || st[len(st)-1].Clips[0].Seconds != 7 {
		t.Errorf("statuses = %+v, want the clip shown as the 7 s it plays", st)
	}
}
