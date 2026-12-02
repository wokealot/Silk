package main

import (
	"sort"
	"time"

	"github.com/wokealot/Silk/internal/store"
)

type lastRunView struct {
	AssetType string    `json:"assetType"`
	Done      int       `json:"done"`
	Failed    int       `json:"failed"`
	Ended     time.Time `json:"ended"`
}

func monthStats(runs []store.RunRecord, now time.Time) map[string]int {
	out := map[string]int{"Animation": 0, "Sound": 0, "Mesh": 0, "Image": 0}
	since := now.Add(-30 * 24 * time.Hour)
	for _, r := range runs {
		if r.Ended.After(since) {
			out[r.AssetType] += len(r.Pairs)
		}
	}
	return out
}

func lastRun(runs []store.RunRecord) *lastRunView {
	var last *store.RunRecord
	for i := range runs {
		if last == nil || runs[i].Ended.After(last.Ended) {
			last = &runs[i]
		}
	}
	if last == nil {
		return nil
	}
	return &lastRunView{AssetType: last.AssetType, Done: len(last.Pairs), Failed: len(last.Failed), Ended: last.Ended}
}

type dayView struct {
	Date   string         `json:"date"`
	Counts map[string]int `json:"counts"`
}

type totalsView struct {
	Reuploaded int `json:"reuploaded"`
	Failed     int `json:"failed"`
	Runs       int `json:"runs"`
	Remembered int `json:"remembered"`
}

func dailyStats(runs []store.RunRecord, now time.Time, loc *time.Location) []dayView {
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	days := make([]dayView, 30)
	index := map[string]int{}
	for i := range days {
		date := today.AddDate(0, 0, i-29).Format("2006-01-02")
		days[i] = dayView{Date: date, Counts: map[string]int{"Animation": 0, "Sound": 0, "Mesh": 0, "Image": 0}}
		index[date] = i
	}
	for _, r := range runs {
		if i, ok := index[r.Ended.In(loc).Format("2006-01-02")]; ok {
			days[i].Counts[r.AssetType] += len(r.Pairs)
		}
	}
	return days
}

func recentRuns(runs []store.RunRecord, n int) []lastRunView {
	sorted := append([]store.RunRecord(nil), runs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Ended.After(sorted[j].Ended) })
	out := []lastRunView{}
	for i := 0; i < len(sorted) && i < n; i++ {
		r := sorted[i]
		out = append(out, lastRunView{AssetType: r.AssetType, Done: len(r.Pairs), Failed: len(r.Failed), Ended: r.Ended})
	}
	return out
}

func totalStats(runs []store.RunRecord) totalsView {
	t := totalsView{Runs: len(runs)}
	for _, r := range runs {
		t.Reuploaded += len(r.Pairs)
		t.Failed += len(r.Failed)
	}
	return t
}
