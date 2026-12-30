package startgg

import (
	"context"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"
)

// sendTimes runs requests through l from many goroutines at once, and
// returns when each was let through, as l recorded it.
func sendTimes(t *testing.T, l *limiter, urgent []bool) []time.Time {
	t.Helper()
	var mu sync.Mutex
	seen := map[time.Time]bool{}
	var wg sync.WaitGroup
	for _, u := range urgent {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := l.wait(context.Background(), u); err != nil {
				t.Error(err)
				return
			}
			// What l recorded: this request's turn is among the last window's.
			l.mu.Lock()
			sent := slices.Clone(l.sent)
			l.mu.Unlock()
			mu.Lock()
			for _, at := range sent {
				seen[at] = true
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return slices.SortedFunc(func(yield func(time.Time) bool) {
		for at := range seen {
			if !yield(at) {
				return
			}
		}
	}, time.Time.Compare)
}

// mostInWindow is the most of times within any window.
func mostInWindow(times []time.Time, window time.Duration) int {
	most := 0
	for i := range times {
		n := 0
		for j := i; j < len(times) && times[j].Sub(times[i]) < window; j++ {
			n++
		}
		most = max(most, n)
	}
	return most
}

// However requests arrive, no window ever has more than the limit sent, and
// no more than the background share when none are urgent.
func TestLimiterNeverSendsMoreThanItsLimit(t *testing.T) {
	r := rand.New(rand.NewPCG(80, 72))
	for range 2 {
		limit := 2 + r.IntN(3)
		background := 1 + r.IntN(limit)
		const window = 25 * time.Millisecond
		l := testLimiter(limit, background, window)
		l.maxWait = 10 * time.Second
		urgent := make([]bool, 24)
		for i := range urgent {
			urgent[i] = r.IntN(2) == 0
		}
		if most := mostInWindow(sendTimes(t, l, urgent), window); most > limit {
			t.Errorf("limit %d: %d sent in one window", limit, most)
		}
		l = testLimiter(limit, background, window)
		l.maxWait = 10 * time.Second
		if most := mostInWindow(sendTimes(t, l, make([]bool, 12)), window); most > background {
			t.Errorf("background share %d of %d: %d page refreshes sent in one window", background, limit, most)
		}
	}
}

// Requests held together all go once their turn comes, every urgent one
// before any page refresh.
func TestLimiterLetsUrgentRequestsGoFirst(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 3 {
		l := testLimiter(3, 3, 30*time.Millisecond)
		l.maxWait = 10 * time.Second
		// start.gg refused one: everyone queues behind the pause.
		l.pausedUntil = time.Now().Add(50 * time.Millisecond)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var order []bool
		n := 12
		for range n {
			urgent := r.IntN(2) == 0
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := l.wait(context.Background(), urgent); err != nil {
					t.Error(err)
					return
				}
				l.mu.Lock()
				// No urgent request arrives later, so one still waiting
				// was waiting when this one went.
				if !urgent && l.urgentWait > 0 {
					t.Errorf("a page refresh went with %d urgent requests waiting", l.urgentWait)
				}
				l.mu.Unlock()
				mu.Lock()
				order = append(order, urgent)
				mu.Unlock()
			}()
		}
		wg.Wait()
		if len(order) != n {
			t.Fatalf("%d of %d sent", len(order), n)
		}
	}
}
