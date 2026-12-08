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
	in := Settings{Port: 40000, Cookie: "secret-cookie-value", UserKey: "user-key-value"}
	if err := s.SaveSettings(in); err != nil {
		t.Fatal(err)
	}

	raw, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	for _, secret := range []string{"secret-cookie-value", "user-key-value"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("%s stored in plain text", secret)
		}
	}

	s2, _ := Open(dir)
	out, err := s2.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if out.Port != 40000 || out.Cookie != in.Cookie || out.UserKey != in.UserKey {
		t.Fatalf("got %+v", out)
	}
}

func TestDefaultSettings(t *testing.T) {
	s, _ := Open(t.TempDir())
	out, err := s.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if out.Port != 38073 {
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

func TestClearRunsKeepsMap(t *testing.T) {
	s, _ := Open(t.TempDir())
	s.SaveRun(RunRecord{ID: "a", Started: time.Now()})
	s.MapPut(1, "User:1", 2)
	if err := s.ClearRuns(); err != nil {
		t.Fatal(err)
	}
	if runs, _ := s.Runs(); len(runs) != 0 {
		t.Fatalf("runs left: %d", len(runs))
	}
	if _, ok := s.MapGet(1, "User:1"); !ok {
		t.Fatal("clearing history wiped the id map")
	}
}

func TestForgetIDs(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	s.MapPut(1, "User:1", 2)
	if err := s.ForgetIDs(); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(dir)
	if _, ok := s2.MapGet(1, "User:1"); ok {
		t.Fatal("ids still remembered after forgetting")
	}
}

func TestExportImportIDs(t *testing.T) {
	a, _ := Open(t.TempDir())
	a.MapPut(1000000001, "User:1", 2000000001)
	a.MapPut(1000000002, "Group:9", 2000000002)
	out := a.ExportIDs()

	b, _ := Open(t.TempDir())
	b.MapPut(1000000003, "User:1", 2000000003)
	n, err := b.ImportIDs(out)
	if err != nil || n != 2 {
		t.Fatalf("imported %d %v", n, err)
	}
	if got, ok := b.MapGet(1000000002, "Group:9"); !ok || got != 2000000002 {
		t.Fatal("imported id missing")
	}
	if _, ok := b.MapGet(1000000003, "User:1"); !ok {
		t.Fatal("import wiped existing ids")
	}
	if n, _ := b.ImportIDs(out); n != 0 {
		t.Fatalf("re-import counted %d as new", n)
	}
}

func TestAccountsRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	set := Settings{Port: 38073, Cookie: "c1", UserKey: "k1"}
	set.Remember(1, "one")
	set.Cookie, set.UserKey = "c2", "k2"
	set.Remember(2, "two")
	set.Cookie = "c2b"
	set.Remember(2, "two")
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}

	raw, _ := os.ReadFile(filepath.Join(s.Dir, "settings.json"))
	for _, secret := range []string{`"c1"`, `"k1"`, `"c2b"`, `"k2"`} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("%s saved in the clear", secret)
		}
	}

	got, err := s.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Accounts) != 2 || got.Accounts[1].Cookie != "c2b" {
		t.Fatalf("accounts %+v", got.Accounts)
	}
	if !got.Use(1) || got.Cookie != "c1" || got.UserKey != "k1" {
		t.Fatalf("after switching: %+v", got)
	}
	got.Forget(2)
	if got.Use(2) || len(got.Accounts) != 1 {
		t.Fatal("forgotten account still there")
	}
}

func TestAccentDefaultsToRed(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.LoadSettings()
	if got.Accent != "red" {
		t.Fatalf("default accent %q", got.Accent)
	}
	got.Accent = "pink"
	s.SaveSettings(got)
	again, _ := s.LoadSettings()
	if again.Accent != "pink" {
		t.Fatalf("saved accent %q", again.Accent)
	}
}
