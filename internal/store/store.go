package store

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"
)

type Account struct {
	ID      int64
	Name    string
	Cookie  string
	UserKey string
}

type Settings struct {
	Port     int
	Cookie   string
	UserKey  string
	Accent   string
	Accounts []Account
}

func (s *Settings) Remember(id int64, name string) {
	acc := Account{ID: id, Name: name, Cookie: s.Cookie, UserKey: s.UserKey}
	for i := range s.Accounts {
		if s.Accounts[i].ID == id {
			s.Accounts[i] = acc
			return
		}
	}
	s.Accounts = append(s.Accounts, acc)
}

func (s *Settings) Account(id int64) (Account, bool) {
	for _, acc := range s.Accounts {
		if acc.ID == id {
			return acc, true
		}
	}
	return Account{}, false
}

func (s *Settings) Use(id int64) bool {
	acc, ok := s.Account(id)
	if ok {
		s.Cookie, s.UserKey = acc.Cookie, acc.UserKey
	}
	return ok
}

func (s *Settings) Forget(id int64) {
	s.Accounts = slices.DeleteFunc(s.Accounts, func(acc Account) bool { return acc.ID == id })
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

	mapDirty bool
	mapSaved time.Time

	activeMu sync.Mutex

	runsMu  sync.Mutex
	runs    []RunRecord
	runsSet bool
}

type accountFile struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Cookie  string `json:"cookie,omitempty"`
	UserKey string `json:"userKey,omitempty"`
}

type settingsFile struct {
	Port     int           `json:"port"`
	Cookie   string        `json:"cookie,omitempty"`
	UserKey  string        `json:"userKey,omitempty"`
	Accent   string        `json:"accent,omitempty"`
	Accounts []accountFile `json:"accounts,omitempty"`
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
	if s.ids == nil {
		s.ids = map[string]map[int64]int64{}
	}
	if s.notes == nil {
		s.notes = map[int64]AssetNote{}
	}
	return s, nil
}

func writeFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	var err error
	for range 10 {
		if err = os.Rename(tmp, path); err == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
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
	out := Settings{Port: 38073, Accent: "red"}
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
	if f.Accent != "" {
		out.Accent = f.Accent
	}
	if out.Cookie, err = open(f.Cookie); err != nil {
		out.Cookie = ""
	}
	if out.UserKey, err = open(f.UserKey); err != nil {
		out.UserKey = ""
	}
	for _, a := range f.Accounts {
		acc := Account{ID: a.ID, Name: a.Name}
		if acc.Cookie, err = open(a.Cookie); err != nil {
			continue
		}
		if acc.UserKey, err = open(a.UserKey); err != nil {
			continue
		}
		out.Accounts = append(out.Accounts, acc)
	}
	return out, nil
}

func (s *Store) SaveSettings(in Settings) error {
	f := settingsFile{Port: in.Port, Accent: in.Accent}
	var err error
	if f.Cookie, err = seal(in.Cookie); err != nil {
		return err
	}
	if f.UserKey, err = seal(in.UserKey); err != nil {
		return err
	}
	for _, acc := range in.Accounts {
		a := accountFile{ID: acc.ID, Name: acc.Name}
		if a.Cookie, err = seal(acc.Cookie); err != nil {
			return err
		}
		if a.UserKey, err = seal(acc.UserKey); err != nil {
			return err
		}
		f.Accounts = append(f.Accounts, a)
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

func (s *Store) saveMapLocked() error {
	b, err := json.Marshal(s.ids)
	if err != nil {
		return err
	}
	s.mapSaved = time.Now()
	if err := writeFile(filepath.Join(s.Dir, "map.json"), b); err != nil {
		s.mapDirty = true
		return err
	}
	s.mapDirty = false
	return nil
}

func (s *Store) MapPutLater(oldID int64, target string, newID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ids[target] == nil {
		s.ids[target] = map[int64]int64{}
	}
	s.ids[target][oldID] = newID
	if time.Since(s.mapSaved) < time.Second {
		s.mapDirty = true
		return nil
	}
	return s.saveMapLocked()
}

func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.mapDirty {
		return nil
	}
	return s.saveMapLocked()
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
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	s.runsSet = false
	return writeFile(filepath.Join(s.Dir, "history", r.ID+".json"), b)
}

func (s *Store) Runs() ([]RunRecord, error) {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	if s.runsSet {
		return slices.Clone(s.runs), nil
	}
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
	s.runs, s.runsSet = runs, true
	return slices.Clone(runs), nil
}

func (s *Store) ClearRuns() error {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	s.runsSet = false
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
	s.mapDirty = false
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
