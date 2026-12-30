package startgg

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Khan/genqlient/graphql"
)

func testLimiter(limit, background int, window time.Duration) *limiter {
	l := newLimiter()
	l.limit, l.background, l.window = limit, background, window
	l.pauseFor, l.maxPause, l.maxWait = 50*time.Millisecond, 200*time.Millisecond, 2*time.Second
	return l
}

func TestLimiterHoldsRequestsOverTheLimit(t *testing.T) {
	l := testLimiter(3, 3, 200*time.Millisecond)
	start := time.Now()
	for range 3 {
		if err := l.wait(context.Background(), false); err != nil {
			t.Fatal(err)
		}
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Errorf("the first 3 waited %v", time.Since(start))
	}
	if err := l.wait(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < 190*time.Millisecond {
		t.Errorf("the 4th went after %v, before the window ended", waited)
	}
}

func TestLimiterKeepsRoomForUrgentRequests(t *testing.T) {
	l := testLimiter(3, 2, time.Second)
	for range 2 {
		if err := l.wait(context.Background(), false); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := l.wait(ctx, false); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a refresh over its share: err = %v, want it held", err)
	}
	if l.waiting != 0 {
		t.Error("still counted as waiting")
	}
	start := time.Now()
	if err := l.wait(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Errorf("an urgent request waited %v with room kept for it", time.Since(start))
	}
}

func TestLimiterSendsUrgentRequestsFirst(t *testing.T) {
	l := testLimiter(1, 1, 100*time.Millisecond)
	if err := l.wait(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var order []string
	var wg sync.WaitGroup
	for _, urgent := range []bool{false, true} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := l.wait(context.Background(), urgent); err != nil {
				t.Error(err)
			}
			mu.Lock()
			order = append(order, fmt.Sprint(urgent))
			mu.Unlock()
		}()
		time.Sleep(10 * time.Millisecond) // the refresh queues first
	}
	wg.Wait()
	if fmt.Sprint(order) != "[true false]" {
		t.Errorf("sent urgent = %v, want the urgent one first", order)
	}
}

func TestLimiterGivesUpPastMaxWait(t *testing.T) {
	l := testLimiter(1, 1, time.Hour)
	if err := l.wait(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if err := l.wait(context.Background(), true); !errors.Is(err, ErrBusy) {
		t.Errorf("err = %v, want ErrBusy", err)
	}
	if l.busy() {
		t.Error("busy with nothing waiting")
	}
}

func TestLimitedSendsARefusedRequestAgain(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"data":null}`)
			return
		}
		fmt.Fprint(w, `{"data":{"currentUser":{"id":1}}}`)
	}))
	defer srv.Close()
	l := testLimiter(10, 10, time.Second)
	c := limited{Client: graphql.NewClient(srv.URL, srv.Client()), limiter: l}
	start := time.Now()
	var resp graphql.Response
	if err := c.MakeRequest(context.Background(), &graphql.Request{Query: "{currentUser{id}}"}, &resp); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Errorf("start.gg got %d requests, want the refused one again", calls.Load())
	}
	if waited := time.Since(start); waited < 45*time.Millisecond {
		t.Errorf("sent again after %v, before the pause ended", waited)
	}
}

func TestLimitedPausesLongerEachRefusal(t *testing.T) {
	l := testLimiter(10, 10, time.Second)
	refusedAfterPause := func() time.Duration {
		l.pausedUntil = time.Now()
		return l.refused()
	}
	if a, b, c := refusedAfterPause(), refusedAfterPause(), refusedAfterPause(); a != 50*time.Millisecond || b != 100*time.Millisecond || c != 200*time.Millisecond {
		t.Errorf("pauses = %v %v %v, want doubling", a, b, c)
	}
	if !l.busy() {
		t.Error("not busy while paused")
	}
}

// Requests sent together and refused together pause once, not once each.
func TestLimiterPausesOnceForRequestsRefusedTogether(t *testing.T) {
	l := testLimiter(10, 10, time.Second)
	start := time.Now()
	for range 3 {
		if pause := l.refused(); pause > 50*time.Millisecond {
			t.Errorf("paused for %v, want at most the first refusal's 50ms", pause)
		}
	}
	if until := l.pausedUntil.Sub(start); until > 60*time.Millisecond {
		t.Errorf("paused until %v after the refusals, want 50ms", until)
	}
	l.pausedUntil = time.Now()
	if pause := l.refused(); pause != 100*time.Millisecond {
		t.Errorf("refused again after the pause: paused %v, want 100ms", pause)
	}
}
