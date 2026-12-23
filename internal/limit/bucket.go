package limit

import (
	"context"
	"sync"
	"time"
)

type Bucket struct {
	base  time.Duration
	burst time.Duration

	mu     sync.Mutex
	gap    time.Duration
	next   time.Time
	paused time.Time
	wins   int
}

func NewBucket(perMinute int) *Bucket {
	gap := time.Minute / time.Duration(max(perMinute, 1))
	return &Bucket{base: gap, gap: gap}
}

func NewBurstBucket(perMinute, burst int) *Bucket {
	b := NewBucket(perMinute)
	b.burst = time.Duration(burst)
	return b
}

func (b *Bucket) reserve() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now()
	if banked := now.Add(-b.burst * b.gap); b.next.Before(banked) {
		b.next = banked
	}

	slot := b.next
	if now.After(slot) {
		slot = now
	}
	if b.paused.After(slot) {
		slot = b.paused
		b.next = slot
	}
	b.next = b.next.Add(b.gap)
	return slot
}

func (b *Bucket) Wait(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		d := time.Until(b.reserve())
		if d > 0 {
			t := time.NewTimer(d)
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			}
		}

		if !b.PausedUntil().After(time.Now()) {
			return nil
		}
	}
}

func (b *Bucket) Pause(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now()
	fresh := !b.paused.After(now)
	if until := now.Add(d); until.After(b.paused) {
		b.paused = until
	}
	b.next = b.paused
	b.wins = 0
	if fresh {
		b.gap = min(b.gap*2, b.base*16)
	}
}

func (b *Bucket) Success() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.gap == b.base {
		return
	}
	b.wins++
	if b.wins >= 10 {
		b.wins = 0
		b.gap = max(b.base, b.gap*4/5)
	}
}

func (b *Bucket) Gap() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.gap
}

func (b *Bucket) PausedUntil() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.paused
}
