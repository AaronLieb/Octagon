package server

import (
	"context"
	"sync"
	"time"

	"github.com/charmbracelet/log"
)

// memo briefly remembers the results of slow calls. Requests for the same key
// share one call, so any number of open report pages costs start.gg the same.
// Errors are not remembered.
//
// It also keeps each key's last good value, even past a clear: when start.gg
// fails or is slow (as when it's holding requests over its limit), that is
// returned instead, for up to maxStale, so that pages keep what they showed
// rather than losing it to an error.
type memo[T any] struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[string]*memoEntry[T]
	last    map[string]memoValue[T]
}

type patienceKey struct{}

// withPatience makes every memo a request reads share one patience: a page
// reading three waits for fresh values at most that long, not three times.
func withPatience(ctx context.Context) context.Context {
	return context.WithValue(ctx, patienceKey{}, time.Now().Add(patience))
}

// memoValue is a value and when it was fetched.
type memoValue[T any] struct {
	value T
	at    time.Time
}

const (
	// patience is how long a call waits for a fresh value when it has an
	// older one to fall back on.
	patience = 5 * time.Second
	// maxStale is the oldest a value can be and still stand in for a fresh one.
	maxStale = 3 * time.Minute
)

type memoEntry[T any] struct {
	done    chan struct{} // closed once the fields below are set
	value   T
	err     error
	expires time.Time
}

func newMemo[T any](ttl time.Duration) *memo[T] {
	return &memo[T]{ttl: ttl, entries: map[string]*memoEntry[T]{}, last: map[string]memoValue[T]{}}
}

func (e *memoEntry[T]) expired() bool {
	select {
	case <-e.done:
		return e.err != nil || time.Now().After(e.expires)
	default:
		return false
	}
}

func (m *memo[T]) get(ctx context.Context, key string, fetch func(context.Context) (T, error)) (T, error) {
	value, _, err := m.getAt(ctx, key, fetch)
	return value, err
}

// getAt is get, also returning when the value was fetched: long ago if it is
// the last good one, standing in for a fresh one that failed or is slow.
func (m *memo[T]) getAt(ctx context.Context, key string, fetch func(context.Context) (T, error)) (T, time.Time, error) {
	m.mu.Lock()
	for k, e := range m.entries {
		if e.expired() {
			delete(m.entries, k)
		}
	}
	entry, ok := m.entries[key]
	if !ok {
		entry = &memoEntry[T]{done: make(chan struct{})}
		m.entries[key] = entry
		// Others may be waiting too, so one client leaving must not cancel it.
		go func() {
			defer close(entry.done)
			// The last good value is dated from when it was asked for: a clear
			// while it was on its way must not make it look newer than the clear.
			asked := time.Now()
			value, err := fetch(context.WithoutCancel(ctx))
			now := time.Now()
			if err == nil {
				m.mu.Lock()
				// One asked for later may have come back first.
				if last, ok := m.last[key]; !ok || asked.After(last.at) {
					m.last[key] = memoValue[T]{value, asked}
				}
				m.mu.Unlock()
			}
			entry.value, entry.err, entry.expires = value, err, now.Add(m.ttl)
		}()
	}
	last, fallback := m.last[key]
	fallback = fallback && time.Since(last.at) < maxStale
	m.mu.Unlock()

	var timeout <-chan time.Time
	if fallback {
		wait := patience
		if until, ok := ctx.Value(patienceKey{}).(time.Time); ok {
			wait = min(wait, time.Until(until))
		}
		timer := time.NewTimer(wait)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-entry.done:
		if entry.err != nil && fallback {
			log.Warn("Showing what start.gg said before, as it failed", "key", key, "from", last.at.Format(time.TimeOnly), "err", entry.err)
			return last.value, last.at, nil
		}
		return entry.value, entry.expires.Add(-m.ttl), entry.err
	case <-timeout:
		return last.value, last.at, nil
	case <-ctx.Done():
		if fallback {
			return last.value, last.at, nil
		}
		var zero T
		return zero, time.Time{}, ctx.Err()
	}
}

// forget forgets key's value if it was fetched at least age ago, and reports
// whether it did.
func (m *memo[T]) forget(key string, age time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	if !ok {
		return false
	}
	select {
	case <-entry.done:
	default:
		return false // still fetching
	}
	if time.Until(entry.expires) > m.ttl-age {
		return false
	}
	delete(m.entries, key)
	return true
}

// clear forgets everything, including calls that haven't finished, which may have
// read data from before whatever prompted the clear.
func (m *memo[T]) clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = map[string]*memoEntry[T]{}
}
