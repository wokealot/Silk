package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActiveRunRoundTrip(t *testing.T) {
	s, _ := Open(t.TempDir())
	want := ActiveRun{ID: "r1", AssetType: "Sound", CreatorType: "User", CreatorID: 7, UserID: 7, PlaceID: 9, PlaceIDs: []int64{9}, Remaining: []int64{1000000001, 1000000002}, Started: time.Now().Truncate(time.Second)}
	if err := s.SaveActive(want); err != nil {
		t.Fatal(err)
	}
	got, ok := s.LoadActive()
	if !ok || got.ID != "r1" || len(got.Remaining) != 2 || got.UserID != 7 || !got.Started.Equal(want.Started) {
		t.Fatalf("got %+v %v", got, ok)
	}
	s.ClearActive()
	if _, ok := s.LoadActive(); ok {
		t.Fatal("cleared run still loads")
	}
}

func TestCorruptActiveRunIsIgnored(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	os.WriteFile(filepath.Join(dir, "active.json"), []byte(`{"id":"r1","remaining":[1,`), 0o600)
	if _, ok := s.LoadActive(); ok {
		t.Fatal("half-written run file was used")
	}
}

func TestEmptyActiveRunIsIgnored(t *testing.T) {
	s, _ := Open(t.TempDir())
	s.SaveActive(ActiveRun{ID: "r1"})
	if _, ok := s.LoadActive(); ok {
		t.Fatal("a run with nothing left was offered for resume")
	}
}
