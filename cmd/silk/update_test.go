package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v2.0.1", "2.0.0", true},
		{"v2.1.0", "2.0.9", true},
		{"v10.0.0", "9.9.9", true},
		{"v2.0.0", "2.0.0", false},
		{"v1.9.0", "2.0.0", false},
		{"garbage", "2.0.0", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.latest, c.current, got)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/wokealot/Silk/releases/latest" {
			t.Errorf("path %s", r.URL.Path)
		}
		io.WriteString(w, `{"tag_name":"v2.1.0","html_url":"https://github.com/wokealot/Silk/releases/tag/v2.1.0"}`)
	}))
	defer srv.Close()
	got, err := latestRelease(context.Background(), srv.URL)
	if err != nil || got.Tag != "v2.1.0" || got.URL == "" {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestApplyUpdateSwapsExe(t *testing.T) {
	newExe := []byte("new silk")
	sum := sha256.Sum256(newExe)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(newExe)
	}))
	defer srv.Close()

	dir := t.TempDir()
	exe := filepath.Join(dir, "Silk.exe")
	os.WriteFile(exe, []byte("old silk"), 0o755)

	r := release{Tag: "v2.1.0", Assets: []asset{{Name: "Silk.exe", URL: srv.URL + "/Silk.exe", Digest: "sha256:" + hex.EncodeToString(sum[:])}}}
	if err := applyUpdate(context.Background(), r, exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new silk" {
		t.Fatalf("exe is %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old silk" {
		t.Fatalf("old exe is %q", b)
	}
}

func TestApplyUpdateRejectsBadDigest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("tampered"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	exe := filepath.Join(dir, "Silk.exe")
	os.WriteFile(exe, []byte("old silk"), 0o755)

	r := release{Tag: "v2.1.0", Assets: []asset{{Name: "Silk.exe", URL: srv.URL, Digest: "sha256:" + strings.Repeat("0", 64)}}}
	if err := applyUpdate(context.Background(), r, exe); err == nil {
		t.Fatal("bad download was accepted")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old silk" {
		t.Fatalf("exe changed to %q", b)
	}
}

func TestApplyUpdateNeedsExeAsset(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "Silk.exe")
	os.WriteFile(exe, []byte("old silk"), 0o755)
	if err := applyUpdate(context.Background(), release{Tag: "v2.1.0"}, exe); err == nil {
		t.Fatal("release without Silk.exe was accepted")
	}
}

func TestSyncPluginRefreshesOutdatedInstall(t *testing.T) {
	dir := t.TempDir()
	if syncPlugin(dir, []byte("new")) {
		t.Fatal("installed a plugin the user never installed")
	}
	installPlugin(dir, []byte("old"))
	if !syncPlugin(dir, []byte("new")) || !pluginInstalled(dir, []byte("new")) {
		t.Fatal("outdated plugin wasn't refreshed")
	}
	if syncPlugin(dir, []byte("new")) {
		t.Fatal("rewrote a plugin that was already current")
	}
}

func TestOfferWaitsForTheExe(t *testing.T) {
	building := release{Tag: "v9.0.0", URL: "https://github.com/wokealot/Silk/releases/tag/v9.0.0"}
	if offer(building, "2.0.0") != nil {
		t.Fatal("a release that's still building shouldn't be offered")
	}
	ready := building
	ready.Assets = []asset{{Name: "Silk.exe"}}
	got := offer(ready, "2.0.0")
	if got == nil {
		t.Fatal("a finished newer release should be offered")
	}
	b, _ := json.Marshal(got)
	if string(b) != `{"tag":"v9.0.0","url":"https://github.com/wokealot/Silk/releases/tag/v9.0.0"}` {
		t.Fatalf("got %s", b)
	}
	if offer(ready, "9.0.0") != nil {
		t.Fatal("the same version shouldn't be offered")
	}
}
