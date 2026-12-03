package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/wokealot/Silk/internal/pipeline"
)

var notifying sync.WaitGroup

func waitForNotifications(limit time.Duration) {
	done := make(chan struct{})
	go func() {
		notifying.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
	}
}

var typeWords = map[string]string{"Animation": "animations", "Sound": "sounds", "Mesh": "meshes", "Image": "images"}

func doneMessage(s pipeline.RunSnapshot) (string, string) {
	word := typeWords[s.AssetType]
	if word == "" {
		word = "assets"
	}
	if s.State == pipeline.StateCancelled {
		return "Cancelled reuploading " + word, fmt.Sprintf("%d done before it stopped.", s.Done)
	}
	body := fmt.Sprintf("%d done. Studio swaps them in as they finish.", s.Done)
	if s.Failed > 0 {
		body = fmt.Sprintf("%d done, %d failed. Studio swaps them in as they finish.", s.Done, s.Failed)
	}
	return "Finished reuploading " + word, body
}

func trayTip(s pipeline.RunSnapshot) string {
	word := typeWords[s.AssetType]
	if word == "" {
		word = "assets"
	}
	return fmt.Sprintf("Silk · reuploading %s, %d of %d", word, s.Done+s.Failed+s.Skipped, s.Total)
}
