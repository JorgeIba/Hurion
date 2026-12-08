// Package judges holds helpers shared by online-judge clients.
package judges

import (
	"context"
	"time"
)

// Limiter spaces requests at least interval apart. Calls are serialized.
type Limiter struct {
	lock     chan struct{} // 1-buffered; a context-aware mutex
	next     time.Time     // earliest time the next request may be sent
	interval time.Duration
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error
}

// NewLimiter returns a Limiter. now and sleep are injectable for tests;
// production callers pass time.Now and SleepContext.
func NewLimiter(interval time.Duration, now func() time.Time, sleep func(context.Context, time.Duration) error) *Limiter {
	return &Limiter{lock: make(chan struct{}, 1), interval: interval, now: now, sleep: sleep}
}

// Wait blocks until the caller may send one request, or returns ctx.Err().
// A call that fails does not consume a slot.
func (l *Limiter) Wait(ctx context.Context) error {
	// select picks randomly when both cases are ready, so check first.
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case l.lock <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-l.lock }()

	if wait := l.next.Sub(l.now()); wait > 0 {
		if err := l.sleep(ctx, wait); err != nil {
			return err
		}
	}
	l.next = l.now().Add(l.interval)
	return nil
}

// SleepContext sleeps for d or until ctx is done, in which case it returns ctx.Err().
func SleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
