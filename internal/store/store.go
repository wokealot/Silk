package store

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Settings struct {
	Port    int
	Cookie  string
	UserKey string
}

type Pair struct {
	OldID int64 `json:"oldId"`
	NewID int64 `json:"newId"`
}

type Failure struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Retry  bool   `json:"retry"`
}

type RunRecord struct {
	ID        string    `json:"id"`
	AssetType string    `json:"assetType"`
	PlaceID   int64     `json:"placeId"`
	Started   time.Time `json:"started"`
	Ended     time.Time `json:"ended"`
	Pairs     []Pair    `json:"pairs"`
	Failed    []Failure `json:"failed"`
}

type Store struct {
	Dir string

	mu    sync.Mutex
	ids   map[string]map[int64]int64
	notes map[int64]AssetNote
}

type settingsFile struct {
	Port    int    `json:"port"`
	Cookie  string `json:"cookie,omitempty"`
	UserKey string `json:"userKey,omitempty"`
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "history"), 0o700); err != nil {
		return nil, err
	}
	s := &Store{Dir: dir, ids: map[string]map[int64]int64{}, notes: map[int64]AssetNote{}}
	if b, err := os.ReadFile(filepath.Join(dir, "map.json")); err == nil {
		json.Unmarshal(b, &s.ids)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "assets.json")); err == nil {
		json.Unmarshal(b, &s.notes)
	}
	return s, nil
}

func writeFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func seal(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	b, err := protect([]byte(s))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

func open(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	out, err := unprotect(b)
	return string(out), err
}

func (s *Store) LoadSettings() (Settings, error) {
	out := Settings{Port: 38073}
	b, err := os.ReadFile(filepath.Join(s.Dir, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}

	var f settingsFile
	if err := json.Unmarshal(b, &f); err != nil {
		return out, err
	}
	if f.Port != 0 {
		out.Port = f.Port
	}
	if out.Cookie, err = open(f.Cookie); err != nil {
		return out, err
	}
	if out.UserKey, err = open(f.UserKey); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Store) SaveSettings(in Settings) error {
	f := settingsFile{Port: in.Port}
	var err error
	if f.Cookie, err = seal(in.Cookie); err != nil {
		return err
	}
	if f.UserKey, err = seal(in.UserKey); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(s.Dir, "settings.json"), b)
}

func (s *Store) MapGet(oldID int64, target string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.ids[target][oldID]
	return id, ok
}

func (s *Store) MapPut(oldID int64, target string, newID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ids[target] == nil {
		s.ids[target] = map[int64]int64{}
	}
	s.ids[target][oldID] = newID
	b, err := json.Marshal(s.ids)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(s.Dir, "map.json"), b)
}

func (s *Store) MapDelete(oldID int64, target string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ids[target], oldID)
	b, err := json.Marshal(s.ids)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(s.Dir, "map.json"), b)
}

func (s *Store) SaveRun(r RunRecord) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(s.Dir, "history", r.ID+".json"), b)
}

func (s *Store) Runs() ([]RunRecord, error) {
	paths, err := filepath.Glob(filepath.Join(s.Dir, "history", "*.json"))
	if err != nil {
		return nil, err
	}
	runs := make([]RunRecord, 0, len(paths))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var r RunRecord
		if json.Unmarshal(b, &r) == nil {
			runs = append(runs, r)
		}
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].Started.After(runs[j].Started) })
	return runs, nil
}

func (s *Store) ClearRuns() error {
	paths, err := filepath.Glob(filepath.Join(s.Dir, "history", "*.json"))
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ForgetIDs() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids = map[string]map[int64]int64{}
	err := os.Remove(filepath.Join(s.Dir, "map.json"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Store) ExportIDs() map[string]map[int64]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]map[int64]int64{}
	for target, ids := range s.ids {
		out[target] = map[int64]int64{}
		for oldID, newID := range ids {
			out[target][oldID] = newID
		}
	}
	return out
}

func (s *Store) ImportIDs(in map[string]map[int64]int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	added := 0
	for target, ids := range in {
		if s.ids[target] == nil {
			s.ids[target] = map[int64]int64{}
		}
		for oldID, newID := range ids {
			if oldID <= 0 || newID <= 0 {
				continue
			}
			if s.ids[target][oldID] != newID {
				added++
			}
			s.ids[target][oldID] = newID
		}
	}
	b, err := json.Marshal(s.ids)
	if err != nil {
		return 0, err
	}
	return added, writeFile(filepath.Join(s.Dir, "map.json"), b)
}
