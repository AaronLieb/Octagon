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

// start.gg allows 80 requests a minute for an API key, and answers more with
// a 429. Every request through the shared client waits its turn here, so that
// a burst (a TO calling a dozen sets at once) is queued instead of refused.
const (
	window = time.Minute
	// limit leaves start.gg's 80 some room for the CLI, run on the same key.
	limit = 72
	// background is how many of those page refreshes may take: the rest are
	// kept for what a TO is waiting on, like calling or reporting a set.
	background = 56
	// pauseFor is how long everything waits after start.gg refuses a request
	// anyway, doubling each time it does so again, up to maxPause.
	pauseFor = 15 * time.Second
	maxPause = time.Minute
	// maxWait is the longest a request waits for its turn before giving up.
	maxWait = 90 * time.Second
)

// ErrBusy means start.gg refused a request for being one too many, and it
// couldn't be sent again in time.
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

// limiter counts the requests sent in the last window, and holds the rest.
type limiter struct {
	window, maxWait     time.Duration
	limit, background   int
	pauseFor, maxPause  time.Duration
	mu                  sync.Mutex
	sent                []time.Time
	pausedUntil         time.Time
	pause               time.Duration // the next pause after a refusal
	waiting, urgentWait int
	changed             chan struct{} // closed when a turn may have come up
}

func newLimiter() *limiter {
	l := &limiter{
		window: window, limit: limit, background: background,
		pauseFor: pauseFor, maxPause: maxPause, maxWait: maxWait,
		changed: make(chan struct{}),
	}
	// STARTGG_LIMIT lowers the limit, to see the queue at work without
	// coming near start.gg's.
	if n, err := strconv.Atoi(os.Getenv("STARTGG_LIMIT")); err == nil && n > 0 && n < limit {
		l.limit, l.background = n, max(1, n*background/limit)
	}
	return l
}

// shared is the limiter of every client newClient makes: they share a key.
var shared = newLimiter()

// Busy reports whether start.gg requests are being held: some are waiting, or
// start.gg refused one recently.
func Busy() bool { return shared.busy() }

func (l *limiter) busy() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.waiting > 0 || time.Now().Before(l.pausedUntil)
}

// prune forgets requests sent before the window. l.mu is held.
func (l *limiter) prune(now time.Time) {
	i := 0
	for i < len(l.sent) && now.Sub(l.sent[i]) >= l.window {
		i++
	}
	l.sent = l.sent[i:]
}

// wake tells the waiting requests to look again. l.mu is held.
func (l *limiter) wake() {
	close(l.changed)
	l.changed = make(chan struct{})
}

// wait holds a request until it may be sent. Urgent ones may use the whole
// limit and go first; the rest only the background share.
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
			next = now.Add(time.Second) // or once they've gone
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

// refused holds every request for a while after start.gg refuses one.
func (l *limiter) refused() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pause == 0 || time.Since(l.pausedUntil) > l.window {
		l.pause = l.pauseFor
	}
	pause := l.pause
	l.pausedUntil = time.Now().Add(pause)
	l.pause = min(2*l.pause, l.maxPause)
	l.wake()
	return pause
}

// limited is a client whose requests take their turn, and are sent again
// after a pause when start.gg refuses them for being too many: a refused
// request did nothing, so even a mutation is safe to send again.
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
