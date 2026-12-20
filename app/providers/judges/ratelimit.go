package judges

import (
	"context"
	"time"
)

type Limiter struct {
	contextAwareMutex chan struct{}
	nextSlot          time.Time
	interval          time.Duration
	now               func() time.Time
	sleep             func(context.Context, time.Duration) error
}

func NewLimiter(interval time.Duration, now func() time.Time, sleep func(context.Context, time.Duration) error) *Limiter {
	return &Limiter{contextAwareMutex: make(chan struct{}, 1), interval: interval, now: now, sleep: sleep}
}

func (l *Limiter) Wait(ctx context.Context) error {
	select {
	case l.contextAwareMutex <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-l.contextAwareMutex }()
	if err := ctx.Err(); err != nil {
		return err
	}

	if wait := l.nextSlot.Sub(l.now()); wait > 0 {
		if err := l.sleep(ctx, wait); err != nil {
			return err
		}
	}
	l.nextSlot = l.now().Add(l.interval)
	return nil
}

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
