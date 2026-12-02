package limit

import (
	"context"
	"sync"
	"time"
)

type Bucket struct {
	gap time.Duration

	mu     sync.Mutex
	next   time.Time
	paused time.Time
}

func NewBucket(perMinute int) *Bucket {
	return &Bucket{gap: time.Minute / time.Duration(max(perMinute, 1))}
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
	if err := ctx.Err(); err != nil {
		return err
	}

	d := time.Until(b.reserve())
	if d <= 0 {
		return nil
	}

	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Bucket) Pause(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if until := time.Now().Add(d); until.After(b.paused) {
		b.paused = until
	}
}

func (b *Bucket) PausedUntil() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.paused
}
