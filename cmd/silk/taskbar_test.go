package main

import (
	"testing"

	"github.com/wokealot/Silk/internal/pipeline"
)

func TestTaskbarFor(t *testing.T) {
	cases := []struct {
		snap pipeline.RunSnapshot
		want barState
	}{
		{pipeline.RunSnapshot{State: pipeline.StateRunning, Total: 10, Done: 3, Failed: 1, Skipped: 1}, barState{Mode: barNormal, Done: 5, Total: 10}},
		{pipeline.RunSnapshot{State: pipeline.StatePaused, Total: 10, Done: 3}, barState{Mode: barPaused, Done: 3, Total: 10}},
		{pipeline.RunSnapshot{State: pipeline.StateFinished, Total: 10, Done: 10}, barState{Mode: barNone}},
		{pipeline.RunSnapshot{State: pipeline.StateCancelled, Total: 10, Done: 2}, barState{Mode: barNone}},
	}
	for _, c := range cases {
		if got := taskbarFor(c.snap); got != c.want {
			t.Errorf("taskbarFor(%+v) = %+v, want %+v", c.snap, got, c.want)
		}
	}
}
