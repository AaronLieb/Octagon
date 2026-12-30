package startgg

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/Khan/genqlient/graphql"
	"github.com/charmbracelet/log"
)

// start.gg allows 80 requests a minute per API key and answers more with a 429,
// so every request through the shared client queues here instead.
const (
	window = time.Minute
	// limit leaves start.gg's 80 some room for the CLI, run on the same key.
	limit = 72
	// background is page refreshes' share: the rest is kept for Urgent requests.
	background = 56
	// pauseFor holds everything after a 429 anyway, doubling up to maxPause.
	pauseFor = 15 * time.Second
	maxPause = time.Minute
	maxWait  = 90 * time.Second
)

// ErrBusy means a request couldn't get a turn under start.gg's limit within maxWait.
var ErrBusy = errors.New("start.gg is limiting how many requests Octagon can send a minute, and this one couldn't go through in time: try again in a minute")

type urgentKey struct{}

// Urgent marks requests a TO is waiting on, which go ahead of page refreshes.
func Urgent(ctx context.Context) context.Context {
	return context.WithValue(ctx, urgentKey{}, true)
}

func isUrgent(ctx context.Context) bool {
	urgent, _ := ctx.Value(urgentKey{}).(bool)
	return urgent
}

type limiter struct {
	window, maxWait     time.Duration
	limit, background   int
	pauseFor, maxPause  time.Duration
	mu                  sync.Mutex
	sent                []time.Time
	pausedUntil         time.Time
	pause               time.Duration
	waiting, urgentWait int
	changed             chan struct{} // closed when a turn may have come up
}

func newLimiter() *limiter {
	l := &limiter{
		window: window, limit: limit, background: background,
		pauseFor: pauseFor, maxPause: maxPause, maxWait: maxWait,
		changed: make(chan struct{}),
	}
	// STARTGG_LIMIT lowers the limit, to test the queue without nearing start.gg's.
	if n, err := strconv.Atoi(os.Getenv("STARTGG_LIMIT")); err == nil && n > 0 && n < limit {
		l.limit, l.background = n, max(1, n*background/limit)
	}
	return l
}

// shared is used by every client newClient makes, as they share a key.
var shared = newLimiter()

// Busy reports whether requests are waiting or start.gg refused one recently.
func Busy() bool { return shared.busy() }

func (l *limiter) busy() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.waiting > 0 || time.Now().Before(l.pausedUntil)
}

// prune must be called with l.mu held.
func (l *limiter) prune(now time.Time) {
	i := 0
	for i < len(l.sent) && now.Sub(l.sent[i]) >= l.window {
		i++
	}
	l.sent = l.sent[i:]
}

// wake must be called with l.mu held.
func (l *limiter) wake() {
	close(l.changed)
	l.changed = make(chan struct{})
}

// wait holds a request until it may be sent. Urgent ones go first and may use the whole limit.
func (l *limiter) wait(ctx context.Context, urgent bool) error {
	l.mu.Lock()
	l.waiting++
	if urgent {
		l.urgentWait++
	}
	defer func() {
		l.waiting--
		if urgent {
			l.urgentWait--
		}
		l.wake()
		l.mu.Unlock()
	}()
	giveUp := time.Now().Add(l.maxWait)
	for {
		now := time.Now()
		l.prune(now)
		max := l.limit
		if !urgent {
			max = l.background
		}
		next := l.pausedUntil
		switch {
		case now.Before(l.pausedUntil):
		case len(l.sent) >= max:
			next = l.sent[len(l.sent)-max].Add(l.window)
		case !urgent && l.urgentWait > 0:
			next = now.Add(time.Second)
		default:
			l.sent = append(l.sent, now)
			return nil
		}
		if next.After(giveUp) {
			return ErrBusy
		}
		changed := l.changed
		l.mu.Unlock()
		timer := time.NewTimer(time.Until(next))
		select {
		case <-timer.C:
		case <-changed:
		case <-ctx.Done():
		}
		timer.Stop()
		l.mu.Lock()
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (l *limiter) refused() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Refused while paused, it was sent with the request that started the pause: it doesn't pause again.
	if wait := time.Until(l.pausedUntil); wait > 0 {
		return wait
	}
	if l.pause == 0 || time.Since(l.pausedUntil) > l.window {
		l.pause = l.pauseFor
	}
	pause := l.pause
	l.pausedUntil = time.Now().Add(pause)
	l.pause = min(2*l.pause, l.maxPause)
	l.wake()
	return pause
}

// limited resends a request start.gg refused with a 429: it did nothing, so even a mutation is safe to resend.
type limited struct {
	graphql.Client
	limiter *limiter
}

func (c limited) MakeRequest(ctx context.Context, req *graphql.Request, resp *graphql.Response) error {
	urgent := isUrgent(ctx)
	for {
		if err := c.limiter.wait(ctx, urgent); err != nil {
			return err
		}
		err := c.Client.MakeRequest(ctx, req, resp)
		httpErr, ok := errors.AsType[*graphql.HTTPError](err)
		if !ok || httpErr.StatusCode != http.StatusTooManyRequests {
			return err
		}
		pause := c.limiter.refused()
		log.Warn("start.gg is refusing requests for being too many: holding them", "op", req.OpName, "for", pause)
	}
}
