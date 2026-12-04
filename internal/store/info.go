package store

import (
	"encoding/json"
	"path/filepath"
	"time"
)

type AssetNote struct {
	Name        string    `json:"name,omitempty"`
	TypeID      int32     `json:"typeId,omitempty"`
	CreatorType string    `json:"creatorType,omitempty"`
	CreatorID   int64     `json:"creatorId,omitempty"`
	Missing     bool      `json:"missing,omitempty"`
	Seen        time.Time `json:"seen"`
}

const (
	noteLife    = 30 * 24 * time.Hour
	missingLife = 7 * 24 * time.Hour
)

func (n AssetNote) fresh(now time.Time) bool {
	if n.Missing {
		return now.Sub(n.Seen) < missingLife
	}
	return now.Sub(n.Seen) < noteLife
}

func (s *Store) Note(id int64) (AssetNote, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.notes[id]
	if !ok || !n.fresh(time.Now()) {
		return AssetNote{}, false
	}
	return n, true
}

func (s *Store) SaveNotes(notes map[int64]AssetNote) error {
	if len(notes) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for id, n := range s.notes {
		if !n.fresh(now) {
			delete(s.notes, id)
		}
	}
	for id, n := range notes {
		n.Seen = now
		s.notes[id] = n
	}
	b, err := json.Marshal(s.notes)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(s.Dir, "assets.json"), b)
}
