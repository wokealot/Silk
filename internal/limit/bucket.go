package limit

import (
	"context"
	"sync"
	"time"
)

type Bucket struct {
	base time.Duration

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

func (b *Bucket) reserve() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()

	slot := time.Now()
	if b.next.After(slot) {
		slot = b.next
	}
	if b.paused.After(slot) {
		slot = b.paused
	}
	b.next = slot.Add(b.gap)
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

	until := time.Now().Add(d)
	if until.After(b.paused) {
		b.paused = until
	}
	b.next = b.paused
	b.gap = min(b.gap*2, b.base*16)
	b.wins = 0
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
