package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHandoffRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := writeHandoff(dir, "tok", true); err != nil {
		t.Fatal(err)
	}
	h, ok := readHandoff(dir)
	if !ok || h.Token != "tok" || !h.Viewers {
		t.Fatalf("got %+v %v", h, ok)
	}
	if _, ok := readHandoff(dir); ok {
		t.Fatal("handoff was read twice")
	}
}

func TestStaleHandoffIsIgnored(t *testing.T) {
	dir := t.TempDir()
	writeHandoff(dir, "tok", true)
	old := time.Now().Add(-10 * time.Minute)
	os.Chtimes(filepath.Join(dir, "handoff.json"), old, old)
	if _, ok := readHandoff(dir); ok {
		t.Fatal("stale handoff was used")
	}
}

func TestReleaseURLsOnly(t *testing.T) {
	for url, want := range map[string]bool{
		"https://github.com/wokealot/Silk/releases/tag/v1.1.2": true,
		"https://github.com/wokealot/Silk/releases":            true,
		"https://evil.example/github.com/wokealot/Silk":        false,
		"file:///C:/Windows/system32/calc.exe":                 false,
		"https://github.com/someone/else":                      false,
	} {
		if got := releaseURL(url); got != want {
			t.Errorf("releaseURL(%q) = %v", url, got)
		}
	}
}
