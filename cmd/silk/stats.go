package main

import (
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
