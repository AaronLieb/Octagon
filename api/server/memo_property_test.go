package server

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Many clients reading, clearing and forgetting at once (run it with -race):
// a key's answer is always its own, and once a clear has happened, data
// fetched before it is never passed off as fetched after it.
func TestMemoUnderConcurrentUse(t *testing.T) {
	m := newMemo[string](20 * time.Millisecond)
	keys := []string{"singles", "redemption", "side", "seeds", "stream"}

	var mu sync.Mutex
	gen := 0                   // how many clears so far
	clearedAt := []time.Time{} // clearedAt[g] is when clear g+1 began
	generation := func() int { mu.Lock(); defer mu.Unlock(); return gen }

	var wg sync.WaitGroup
	for w := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := rand.New(rand.NewPCG(uint64(w), 3))
			for range 150 {
				key := keys[r.IntN(len(keys))]
				switch op := r.IntN(20); {
				case op == 0:
					mu.Lock()
					clearedAt = append(clearedAt, time.Now())
					gen++
					m.clear()
					mu.Unlock()
				case op == 1:
					m.forget(key, time.Duration(r.IntN(20))*time.Millisecond)
				default:
					fails := r.IntN(4) == 0
					delay := time.Duration(r.IntN(3000)) * time.Microsecond
					fetch := func(context.Context) (string, error) {
						g := generation()
						time.Sleep(delay)
						if fails {
							return "", errors.New("429")
						}
						return fmt.Sprintf("%s/%d", key, g), nil
					}
					ctx := context.Background()
					if r.IntN(2) == 0 { // a page out of patience soon
						ctx = context.WithValue(ctx, patienceKey{}, time.Now().Add(time.Duration(r.IntN(2000))*time.Microsecond))
					}
					began := generation()
					value, at, err := m.getAt(ctx, key, fetch)
					if err != nil {
						continue
					}
					name, g, ok := strings.Cut(value, "/")
					if !ok || name != key {
						t.Errorf("asked for %s, got %q", key, value)
						continue
					}
					fetchedIn, _ := strconv.Atoi(g)
					if fetchedIn < began {
						mu.Lock()
						cleared := clearedAt[fetchedIn]
						mu.Unlock()
						if at.After(cleared) {
							t.Errorf("%s fetched before clear %d is dated %v after it", key, fetchedIn+1, at.Sub(cleared))
						}
					}
				}
			}
		}()
	}
	wg.Wait()
}

// A call cleared while on its way that comes back after a newer one doesn't
// replace the newer value as the one to fall back on.
func TestMemoFallsBackToTheNewestValue(t *testing.T) {
	ctx := context.Background()
	m := newMemo[string](time.Minute)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = m.get(ctx, "k", func(context.Context) (string, error) {
			close(started)
			<-release
			return "old", nil
		})
	}()
	<-started
	m.clear()
	if got, _ := m.get(ctx, "k", func(context.Context) (string, error) { return "new", nil }); got != "new" {
		t.Fatalf("got %q after the clear", got)
	}
	close(release)
	<-done
	m.clear()
	got, err := m.get(ctx, "k", func(context.Context) (string, error) { return "", errors.New("429") })
	if got != "new" || err != nil {
		t.Errorf("fell back to %q, %v; want the newest, new", got, err)
	}
}
