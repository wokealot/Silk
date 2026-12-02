package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type handoff struct {
	Token   string `json:"token"`
	Viewers bool   `json:"viewers"`
}

func writeHandoff(dir, token string, viewers bool) error {
	b, err := json.Marshal(handoff{Token: token, Viewers: viewers})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "handoff.json"), b, 0o600)
}

func readHandoff(dir string) (handoff, bool) {
	path := filepath.Join(dir, "handoff.json")
	info, err := os.Stat(path)
	if err != nil {
		return handoff{}, false
	}
	b, err := os.ReadFile(path)
	os.Remove(path)
	if err != nil || time.Since(info.ModTime()) > 2*time.Minute {
		return handoff{}, false
	}
	var h handoff
	if json.Unmarshal(b, &h) != nil || h.Token == "" {
		return handoff{}, false
	}
	return h, true
}

func releaseURL(url string) bool {
	return strings.HasPrefix(url, "https://github.com/wokealot/Silk/releases")
}
