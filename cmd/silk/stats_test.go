package main

import (
	"testing"
	"time"

	"github.com/wokealot/Silk/internal/store"
)

func TestMonthStatsCountsTheLast30Days(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	pairs := func(n int) []store.Pair { return make([]store.Pair, n) }
	runs := []store.RunRecord{
		{AssetType: "Animation", Ended: now.Add(-time.Hour), Pairs: pairs(3)},
		{AssetType: "Animation", Ended: now.Add(-10 * 24 * time.Hour), Pairs: pairs(2)},
		{AssetType: "Sound", Ended: now.Add(-29 * 24 * time.Hour), Pairs: pairs(4)},
		{AssetType: "Sound", Ended: now.Add(-31 * 24 * time.Hour), Pairs: pairs(50)},
	}
	got := monthStats(runs, now)
	if got["Animation"] != 5 || got["Sound"] != 4 || got["Mesh"] != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestLastRunSummary(t *testing.T) {
	now := time.Now()
	runs := []store.RunRecord{
		{AssetType: "Sound", Ended: now.Add(-2 * time.Hour), Pairs: make([]store.Pair, 1)},
		{AssetType: "Animation", Ended: now.Add(-time.Hour), Pairs: make([]store.Pair, 46), Failed: make([]store.Failure, 2)},
	}
	got := lastRun(runs)
	if got == nil || got.AssetType != "Animation" || got.Done != 46 || got.Failed != 2 {
		t.Fatalf("got %+v", got)
	}
	if lastRun(nil) != nil {
		t.Fatal("no runs should mean no last run")
	}
}

func TestDailyStatsBucketsTheLast30DaysOldestFirst(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	pairs := func(n int) []store.Pair { return make([]store.Pair, n) }
	runs := []store.RunRecord{
		{AssetType: "Animation", Ended: now.Add(-time.Hour), Pairs: pairs(3)},
		{AssetType: "Sound", Ended: now.Add(-2 * time.Hour), Pairs: pairs(2)},
		{AssetType: "Mesh", Ended: now.Add(-29 * 24 * time.Hour), Pairs: pairs(4)},
		{AssetType: "Image", Ended: now.Add(-40 * 24 * time.Hour), Pairs: pairs(9)},
	}
	got := dailyStats(runs, now, time.UTC)
	if len(got) != 30 {
		t.Fatalf("want 30 days, got %d", len(got))
	}
	if got[29].Date != "2026-12-02" || got[29].Counts["Animation"] != 3 || got[29].Counts["Sound"] != 2 {
		t.Fatalf("today wrong: %+v", got[29])
	}
	if got[0].Date != "2026-11-03" || got[0].Counts["Mesh"] != 4 {
		t.Fatalf("oldest wrong: %+v", got[0])
	}
	for _, d := range got {
		if d.Counts["Image"] != 0 {
			t.Fatalf("run older than 30 days leaked into %s", d.Date)
		}
	}
}

func TestRecentRunsNewestFirstAndCapped(t *testing.T) {
	now := time.Now()
	var runs []store.RunRecord
	for i := 0; i < 8; i++ {
		runs = append(runs, store.RunRecord{AssetType: "Sound", Ended: now.Add(-time.Duration(i) * time.Hour), Pairs: make([]store.Pair, i)})
	}
	got := recentRuns(runs, 5)
	if len(got) != 5 || got[0].Done != 0 || got[4].Done != 4 {
		t.Fatalf("got %+v", got)
	}
}

func TestTotalsAcrossAllRuns(t *testing.T) {
	runs := []store.RunRecord{
		{Pairs: make([]store.Pair, 10), Failed: make([]store.Failure, 1)},
		{Pairs: make([]store.Pair, 5)},
	}
	got := totalStats(runs)
	if got.Reuploaded != 15 || got.Failed != 1 || got.Runs != 2 {
		t.Fatalf("got %+v", got)
	}
}
