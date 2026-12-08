package judges

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const testInterval = 2 * time.Second

// fakeClock is a goroutine-safe clock whose sleep records durations and advances time.
type fakeClock struct {
	mu     sync.Mutex
	t      time.Time
	sleeps []time.Duration
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Unix(1_000_000, 0)} }

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func (c *fakeClock) sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sleeps = append(c.sleeps, d)
	c.t = c.t.Add(d)
	return nil
}

func (c *fakeClock) recorded() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.sleeps...)
}

func TestLimiter_Wait(t *testing.T) {
	t.Parallel()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name   string
		run    func(t *testing.T, l *Limiter, c *fakeClock)
		expect []time.Duration
	}{
		{
			name: "spacing: first call free, then one interval each",
			run: func(t *testing.T, l *Limiter, _ *fakeClock) {
				for range 3 {
					assert.NoError(t, l.Wait(context.Background()))
				}
			},
			expect: []time.Duration{testInterval, testInterval},
		},
		{
			name: "gap longer than interval does not sleep",
			run: func(t *testing.T, l *Limiter, c *fakeClock) {
				assert.NoError(t, l.Wait(context.Background()))
				c.advance(testInterval + time.Nanosecond)
				assert.NoError(t, l.Wait(context.Background()))
			},
			expect: nil,
		},
		{
			name: "partial gap sleeps only the remainder",
			run: func(t *testing.T, l *Limiter, c *fakeClock) {
				assert.NoError(t, l.Wait(context.Background()))
				c.advance(testInterval / 4)
				assert.NoError(t, l.Wait(context.Background()))
			},
			expect: []time.Duration{testInterval * 3 / 4},
		},
		{
			name: "cancelled context does not consume a slot",
			run: func(t *testing.T, l *Limiter, _ *fakeClock) {
				assert.ErrorIs(t, l.Wait(cancelled), context.Canceled)
				assert.NoError(t, l.Wait(context.Background()))
				assert.NoError(t, l.Wait(context.Background()))
			},
			expect: []time.Duration{testInterval},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := newFakeClock()
			tt.run(t, NewLimiter(testInterval, c.now, c.sleep), c)
			assert.Equal(t, tt.expect, c.recorded())
		})
	}
}

func TestLimiter_Wait_SleepCancelled(t *testing.T) {
	t.Parallel()

	c := newFakeClock()
	fail := true
	l := NewLimiter(testInterval, c.now, func(ctx context.Context, d time.Duration) error {
		if fail {
			return context.Canceled
		}
		return c.sleep(ctx, d)
	})

	assert.NoError(t, l.Wait(context.Background())) // takes the first slot
	assert.ErrorIs(t, l.Wait(context.Background()), context.Canceled)

	fail = false
	assert.NoError(t, l.Wait(context.Background()))
	// Still a full interval: the failed call did not push next.
	assert.Equal(t, []time.Duration{testInterval}, c.recorded())
}

func TestLimiter_Wait_CancelledWhileQueued(t *testing.T) {
	t.Parallel()

	c := newFakeClock()
	entered, release := make(chan struct{}), make(chan struct{})
	block := false
	l := NewLimiter(testInterval, c.now, func(ctx context.Context, d time.Duration) error {
		if block {
			close(entered)
			<-release
		}
		return c.sleep(ctx, d)
	})
	assert.NoError(t, l.Wait(context.Background())) // takes the first slot

	// holder sleeps (blocked) while holding the lock.
	block = true
	holderDone := make(chan error, 1)
	go func() { holderDone <- l.Wait(context.Background()) }()
	<-entered

	ctx, cancel := context.WithCancel(context.Background())
	queued := make(chan error, 1)
	go func() { queued <- l.Wait(ctx) }()
	cancel()
	assert.ErrorIs(t, <-queued, context.Canceled)

	close(release)
	assert.NoError(t, <-holderDone)
	assert.Equal(t, []time.Duration{testInterval}, c.recorded())
}

func TestLimiter_Wait_Concurrent(t *testing.T) {
	t.Parallel()

	const n = 8
	c := newFakeClock()
	start := c.now()
	l := NewLimiter(testInterval, c.now, c.sleep)

	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.NoError(t, l.Wait(context.Background()))
		}()
	}
	wg.Wait()

	// Slots are serialized: one free call, then n-1 waits of exactly one interval,
	// so the fake clock advanced by (n-1) intervals.
	sleeps := c.recorded()
	assert.Len(t, sleeps, n-1)
	for _, d := range sleeps {
		assert.Equal(t, testInterval, d)
	}
	assert.Equal(t, start.Add((n-1)*testInterval), c.now())
}

func TestSleepContext(t *testing.T) {
	t.Parallel()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name string
		ctx  context.Context
		d    time.Duration
		err  error
	}{
		{name: "tiny duration completes", ctx: context.Background(), d: time.Nanosecond},
		{name: "cancelled context returns immediately", ctx: cancelled, d: time.Hour, err: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.ErrorIs(t, SleepContext(tt.ctx, tt.d), tt.err)
		})
	}
}
