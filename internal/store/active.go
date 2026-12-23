package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type ActiveRun struct {
	ID          string    `json:"id"`
	AssetType   string    `json:"assetType"`
	CreatorType string    `json:"creatorType"`
	CreatorID   int64     `json:"creatorId"`
	UserID      int64     `json:"userId"`
	PlaceID     int64     `json:"placeId"`
	PlaceIDs    []int64   `json:"placeIds"`
	Remaining   []int64   `json:"remaining"`
	Started     time.Time `json:"started"`
	Waiting     bool      `json:"waiting,omitempty"`
}

func (s *Store) activePath() string { return filepath.Join(s.Dir, "active.json") }

func (s *Store) SaveActive(a ActiveRun) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	s.activeMu.Lock()
	defer s.activeMu.Unlock()
	return writeFile(s.activePath(), b)
}

func (s *Store) LoadActive() (ActiveRun, bool) {
	b, err := os.ReadFile(s.activePath())
	if err != nil {
		return ActiveRun{}, false
	}
	var a ActiveRun
	if json.Unmarshal(b, &a) != nil || a.ID == "" || len(a.Remaining) == 0 {
		return ActiveRun{}, false
	}
	return a, true
}

func (s *Store) ClearActive() {
	s.activeMu.Lock()
	defer s.activeMu.Unlock()
	os.Remove(s.activePath())
}
