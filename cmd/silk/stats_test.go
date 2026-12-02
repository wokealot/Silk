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
