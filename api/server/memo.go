package server

import (
	"context"
	"sync"
	"time"
)

// memo briefly remembers the results of slow calls. Requests for the same key
// share one call, so any number of open report pages costs start.gg the same.
// Errors are not remembered.
type memo[T any] struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[string]*memoEntry[T]
}

type memoEntry[T any] struct {
	done    chan struct{} // closed once the fields below are set
	value   T
	err     error
	expires time.Time
}

func newMemo[T any](ttl time.Duration) *memo[T] {
	return &memo[T]{ttl: ttl, entries: map[string]*memoEntry[T]{}}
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
			entry.value, entry.err = fetch(context.WithoutCancel(ctx))
			entry.expires = time.Now().Add(m.ttl)
		}()
	}
	m.mu.Unlock()

	select {
	case <-entry.done:
		return entry.value, entry.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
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
