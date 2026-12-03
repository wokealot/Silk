package main

import (
	"testing"

	"github.com/wokealot/Silk/internal/pipeline"
)

func TestDoneMessage(t *testing.T) {
	title, body := doneMessage(pipeline.RunSnapshot{AssetType: "Sound", State: pipeline.StateFinished, Done: 40, Failed: 2})
	if title != "Finished reuploading sounds" || body != "40 done, 2 failed. Studio swaps them in as they finish." {
		t.Fatalf("got %q / %q", title, body)
	}
	title, body = doneMessage(pipeline.RunSnapshot{AssetType: "Mesh", State: pipeline.StateCancelled, Done: 1})
	if title != "Cancelled reuploading meshes" || body != "1 done before it stopped." {
		t.Fatalf("got %q / %q", title, body)
	}
}

func TestTrayTip(t *testing.T) {
	got := trayTip(pipeline.RunSnapshot{AssetType: "Sound", Total: 120, Done: 40, Failed: 3, Skipped: 2})
	if got != "Silk · reuploading sounds, 45 of 120" {
		t.Fatalf("got %q", got)
	}
}
