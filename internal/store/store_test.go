package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	in := Settings{Port: 40000, Cookie: "secret-cookie-value", UserKey: "user-key-value", GroupKeys: map[int64]string{42: "group-key-value"}}
	if err := s.SaveSettings(in); err != nil {
		t.Fatal(err)
	}

	raw, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	for _, secret := range []string{"secret-cookie-value", "user-key-value", "group-key-value"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("%s stored in plain text", secret)
		}
	}

	s2, _ := Open(dir)
	out, err := s2.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if out.Port != 40000 || out.Cookie != in.Cookie || out.UserKey != in.UserKey || out.GroupKeys[42] != "group-key-value" {
		t.Fatalf("got %+v", out)
	}
}

func TestDefaultSettings(t *testing.T) {
	s, _ := Open(t.TempDir())
	out, err := s.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if out.Port != 38073 || out.GroupKeys == nil {
		t.Fatalf("got %+v", out)
	}
}

func TestMapPersists(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	if err := s.MapPut(100, "Group:7", 200); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(dir)
	if id, ok := s2.MapGet(100, "Group:7"); !ok || id != 200 {
		t.Fatalf("got %d %v", id, ok)
	}
	if _, ok := s2.MapGet(100, "User:7"); ok {
		t.Fatal("map leaked across targets")
	}
}

func TestRunsNewestFirst(t *testing.T) {
	s, _ := Open(t.TempDir())
	now := time.Now()
	s.SaveRun(RunRecord{ID: "a", Started: now.Add(-time.Hour), Pairs: []Pair{{1, 2}}})
	s.SaveRun(RunRecord{ID: "b", Started: now})
	runs, err := s.Runs()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].ID != "b" || runs[1].Pairs[0].NewID != 2 {
		t.Fatalf("got %+v", runs)
	}
}
