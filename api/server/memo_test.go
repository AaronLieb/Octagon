package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/gin-gonic/gin"
)

func TestMemoSharesConcurrentCalls(t *testing.T) {
	m := newMemo[int](time.Minute)
	calls := 0
	release := make(chan struct{})
	fetch := func(context.Context) (int, error) {
		calls++
		<-release
		return 7, nil
	}

	// The first caller leaves before the answer arrives; the others still get it.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.get(ctx, "k", fetch); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want canceled", err)
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, err := m.get(context.Background(), "k", fetch); got != 7 || err != nil {
				t.Errorf("got %v, %v", got, err)
			}
		}()
	}
	close(release)
	wg.Wait()
	if calls != 1 {
		t.Errorf("fetched %d times, want 1", calls)
	}
}

func TestMemoRefetches(t *testing.T) {
	ctx := context.Background()
	calls := 0
	ok := func(context.Context) (int, error) { calls++; return calls, nil }

	expired := newMemo[int](-time.Second)
	_, _ = expired.get(ctx, "k", ok)
	if got, _ := expired.get(ctx, "k", ok); got != 2 {
		t.Errorf("after expiry got %d, want a second fetch", got)
	}

	m := newMemo[int](time.Minute)
	if _, err := m.get(ctx, "k", func(context.Context) (int, error) { return 0, errors.New("boom") }); err == nil {
		t.Error("expected an error")
	}
	calls = 0
	if got, err := m.get(ctx, "k", ok); got != 1 || err != nil {
		t.Errorf("after an error got %d, %v; want a fresh fetch", got, err)
	}
	if got, _ := m.get(ctx, "k", ok); got != 1 {
		t.Errorf("got %d, want the remembered 1", got)
	}
	m.clear()
	if got, _ := m.get(ctx, "k", ok); got != 2 {
		t.Errorf("after clear got %d, want a fresh fetch", got)
	}
}

func TestMemoClearDiscardsCallsInFlight(t *testing.T) {
	m := newMemo[string](time.Minute)
	started, release := make(chan struct{}), make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = m.get(context.Background(), "k", func(context.Context) (string, error) {
			close(started)
			<-release
			return "old", nil
		})
	}()
	<-started
	m.clear()
	close(release)
	<-finished
	if got, _ := m.get(context.Background(), "k", func(context.Context) (string, error) { return "new", nil }); got != "new" {
		t.Errorf("got %q from before the clear", got)
	}
}

func TestMemoForgetsOnlyOldValues(t *testing.T) {
	m := newMemo[int](time.Minute)
	calls := 0
	fetch := func(context.Context) (int, error) { calls++; return calls, nil }
	if _, err := m.get(context.Background(), "k", fetch); err != nil {
		t.Fatal(err)
	}
	if m.forget("k", 10*time.Second) {
		t.Error("forgot a value fetched just now")
	}
	if m.forget("other", 0) {
		t.Error("forgot a key it never had")
	}
	if !m.forget("k", 0) {
		t.Fatal("didn't forget")
	}
	if v, _ := m.get(context.Background(), "k", fetch); v != 2 {
		t.Errorf("got %d after forgetting, want a new fetch", v)
	}
}

// When start.gg fails, the last good value stands in, even after a clear.
func TestMemoFallsBackToTheLastValue(t *testing.T) {
	ctx := context.Background()
	m := newMemo[int](time.Minute)
	if _, err := m.get(ctx, "k", func(context.Context) (int, error) { return 7, nil }); err != nil {
		t.Fatal(err)
	}
	m.clear()
	got, at, err := m.getAt(ctx, "k", func(context.Context) (int, error) { return 0, errors.New("429") })
	if got != 7 || err != nil || time.Since(at) > time.Second {
		t.Errorf("got %v, %v, %v; want the last value, 7", got, at, err)
	}
	if _, err := m.get(ctx, "other", func(context.Context) (int, error) { return 0, errors.New("429") }); err == nil {
		t.Error("no error for a key never fetched")
	}
}

// A fetch held up (start.gg's limit) doesn't hold up a page with something to show.
func TestMemoDoesntWaitLongWithALastValue(t *testing.T) {
	ctx := context.Background()
	m := newMemo[int](-time.Second) // always refetches
	if _, err := m.get(ctx, "k", func(context.Context) (int, error) { return 7, nil }); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	got, err := m.get(ctx, "k", func(context.Context) (int, error) { <-release; return 8, nil })
	if got != 7 || err != nil {
		t.Errorf("got %v, %v; want the last value, 7", got, err)
	}
}

// start.gg's limit is a 503 the page can explain, not a raw error.
func TestServerErrorExplainsStartggsLimit(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/sets/start", nil)
	serverError(c, "start set", fmt.Errorf("failed to fetch set: %w", startgg.ErrBusy))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"busy":true`) {
		t.Errorf("got %d %s, want a 503 that says start.gg is busy", w.Code, w.Body)
	}
}

// A request reading several memos waits patience in all, not for each.
func TestMemoPatienceIsShared(t *testing.T) {
	ctx := context.Background()
	a, b := newMemo[int](-time.Second), newMemo[int](-time.Second)
	for _, m := range []*memo[int]{a, b} {
		if _, err := m.get(ctx, "k", func(context.Context) (int, error) { return 7, nil }); err != nil {
			t.Fatal(err)
		}
	}
	release := make(chan struct{})
	defer close(release)
	slow := func(context.Context) (int, error) { <-release; return 8, nil }
	ctx = context.WithValue(ctx, patienceKey{}, time.Now().Add(100*time.Millisecond))
	start := time.Now()
	_, _ = a.get(ctx, "k", slow)
	_, _ = b.get(ctx, "k", slow)
	if waited := time.Since(start); waited > 300*time.Millisecond {
		t.Errorf("waited %v for two slow memos, want one patience", waited)
	}
}
