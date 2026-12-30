package server

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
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
