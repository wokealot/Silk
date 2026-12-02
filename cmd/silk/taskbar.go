package main

import "github.com/wokealot/Silk/internal/pipeline"

type barMode int

const (
	barNone barMode = iota
	barNormal
	barPaused
)

type barState struct {
	Mode        barMode
	Done, Total int
}

func taskbarFor(s pipeline.RunSnapshot) barState {
	switch s.State {
	case pipeline.StateRunning:
		return barState{Mode: barNormal, Done: s.Done + s.Failed + s.Skipped, Total: s.Total}
	case pipeline.StatePaused:
		return barState{Mode: barPaused, Done: s.Done + s.Failed + s.Skipped, Total: s.Total}
	}
	return barState{Mode: barNone}
}
