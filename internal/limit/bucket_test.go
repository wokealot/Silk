package limit

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestBucketSpacing(t *testing.T) {
	b := NewBucket(600)
	start := time.Now()
	for range 5 {
		if err := b.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	d := time.Since(start)
	if d < 400*time.Millisecond || d >= 600*time.Millisecond {
		t.Fatalf("5 waits took %s", d)
	}
}

func TestPauseDoesNotStack(t *testing.T) {
	b := NewBucket(60)
	var wg sync.WaitGroup
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.Pause(time.Second)
		}()
	}
	wg.Wait()
	if until := time.Until(b.PausedUntil()); until > 1100*time.Millisecond {
		t.Fatalf("paused for %s", until)
	}
}

func TestWaitCancel(t *testing.T) {
	b := NewBucket(60)
	b.Pause(time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if err := b.Wait(ctx); err != context.Canceled {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("did not return immediately")
	}
}

func TestWaitAfterPause(t *testing.T) {
	b := NewBucket(6000)
	b.Pause(200 * time.Millisecond)
	start := time.Now()
	if err := b.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 180*time.Millisecond {
		t.Fatalf("waited only %s", d)
	}
}

func TestQueuedWaitersHonorALaterPause(t *testing.T) {
	b := NewBucket(600)
	b.Wait(context.Background())
	done := make(chan time.Time, 1)
	go func() {
		b.Wait(context.Background())
		done <- time.Now()
	}()
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	b.Pause(300 * time.Millisecond)
	if got := (<-done).Sub(start); got < 250*time.Millisecond {
		t.Fatalf("a queued waiter ran %s into a 300ms pause", got)
	}
}

func TestPauseSlowsTheRateAndSuccessRecoversIt(t *testing.T) {
	b := NewBucket(600)
	base := b.Gap()
	b.Pause(time.Millisecond)
	if b.Gap() != 2*base {
		t.Fatalf("gap after a rate limit = %s, want %s", b.Gap(), 2*base)
	}
	for range 200 {
		b.Success()
	}
	if b.Gap() != base {
		t.Fatalf("gap after many successes = %s, want back to %s", b.Gap(), base)
	}
}
