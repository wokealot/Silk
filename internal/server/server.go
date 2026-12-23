package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/wokealot/Silk/internal/pipeline"
	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/store"
)

type Server struct {
	Limits pipeline.Limits
	OnRun  func(*pipeline.Run)
	Build  string
	Quota  func() (int, bool)
	Groups func(ctx context.Context, userID int64) ([]roblox.Group, error)
	Accent func() string

	SigningIn func() bool

	st      *store.Store
	api     pipeline.API
	version string
	user    func() roblox.User

	mu       sync.Mutex
	runs     map[string]*pipeline.Run
	cur      *pipeline.Run
	lastPing time.Time
	checks   map[int]activeCheck
	checkSeq int
}

type activeCheck struct {
	id     string
	cancel context.CancelFunc
}

type startBody struct {
	AssetType     string  `json:"assetType"`
	IDs           []int64 `json:"ids"`
	PlaceID       int64   `json:"placeId"`
	CreatorID     int64   `json:"creatorId"`
	IsGroup       bool    `json:"isGroup"`
	PlaceIDs      []int64 `json:"placeIds"`
	PluginVersion string  `json:"pluginVersion"`
	DeferIDs      []int64 `json:"deferIds"`
	CheckID       string  `json:"checkId"`
}

func New(st *store.Store, api pipeline.API, version string, user func() roblox.User) *Server {
	return &Server{st: st, api: api, version: version, user: user, runs: map[string]*pipeline.Run{}, checks: map[int]activeCheck{}}
}

func (s *Server) beginCheck(ctx context.Context, id string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkSeq++
	seq := s.checkSeq
	s.checks[seq] = activeCheck{id: id, cancel: cancel}
	return ctx, func() {
		cancel()
		s.mu.Lock()
		delete(s.checks, seq)
		s.mu.Unlock()
	}
}

func (s *Server) Checking() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.checks) > 0
}

func (s *Server) cancelChecks(w http.ResponseWriter, r *http.Request) {
	var b struct {
		CheckID string `json:"checkId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.CheckID == "" {
		reason(w, http.StatusBadRequest, "bad request")
		return
	}
	s.mu.Lock()
	for _, c := range s.checks {
		if c.id == b.CheckID {
			c.cancel()
		}
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) track(run *pipeline.Run) {
	for id, old := range s.runs {
		if old == s.cur {
			continue
		}
		select {
		case <-old.Done():
			delete(s.runs, id)
		default:
		}
	}
	s.cur = run
	s.runs[run.ID] = run
}

func (s *Server) Current() *pipeline.Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

func (s *Server) PluginSeen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.lastPing) < 5*time.Second
}

func (s *Server) Suspend() {
	if r := s.Current(); r != nil {
		r.Suspend()
		<-r.Done()
	}
}

func (s *Server) Close() {
	if r := s.Current(); r != nil {
		r.Cancel()
		<-r.Done()
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func reason(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"reason": msg})
}

func (s *Server) readiness() (bool, string) {
	set, err := s.st.LoadSettings()
	switch {
	case err != nil:
		return false, "could not read Silk settings"
	case s.user().ID == 0 && s.SigningIn != nil && s.SigningIn():
		return false, "Silk is still signing in to Roblox, try again in a moment"
	case s.user().ID == 0:
		return false, "add your cookie in Silk settings"
	case set.UserKey == "":
		return false, "add an API key in Silk settings"
	}
	return true, ""
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", s.status)
	mux.HandleFunc("POST /runs", s.start)
	mux.HandleFunc("GET /runs/{id}/results", s.results)
	mux.HandleFunc("POST /runs/{id}/cancel", s.cancel)
	mux.HandleFunc("GET /history", s.history)
	mux.HandleFunc("GET /history/{id}", s.historyRun)
	mux.HandleFunc("POST /check", s.check)
	mux.HandleFunc("POST /check/cancel", s.cancelChecks)
	mux.HandleFunc("GET /targets", s.targets)
	mux.HandleFunc("POST /known", s.known)
	return mux
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.lastPing = time.Now()
	s.mu.Unlock()
	ready, why := s.readiness()
	u := s.user()
	out := map[string]any{
		"version": s.version,
		"build":   s.Build,
		"ready":   ready,
		"reason":  why,
		"user":    map[string]any{"id": u.ID, "name": u.Name},
		"run":     nil,
	}
	if s.Accent != nil {
		out["accent"] = s.Accent()
	}
	if cur := s.Current(); cur != nil {
		snap := cur.Snapshot()
		out["run"] = map[string]any{"id": snap.ID, "state": snap.State}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	var b startBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		reason(w, http.StatusBadRequest, "bad request")
		return
	}
	if b.PluginVersion != "" && b.PluginVersion != s.version {
		reason(w, http.StatusConflict, fmt.Sprintf("plugin is %s but Silk is %s, update the older one", b.PluginVersion, s.version))
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur != nil {
		select {
		case <-s.cur.Done():
		default:
			reason(w, http.StatusServiceUnavailable, "Silk is already reuploading")
			return
		}
	}

	set, err := s.st.LoadSettings()
	if err != nil {
		reason(w, http.StatusInternalServerError, "could not read Silk settings")
		return
	}
	u := s.user()
	if u.ID == 0 {
		reason(w, http.StatusUnauthorized, "add your cookie in Silk settings")
		return
	}

	if set.UserKey == "" {
		reason(w, http.StatusUnauthorized, "add your API key in Silk settings")
		return
	}

	cfg := pipeline.Config{
		AssetType:   b.AssetType,
		IDs:         b.IDs,
		PlaceID:     b.PlaceID,
		PlaceIDs:    b.PlaceIDs,
		CreatorType: "User",
		CreatorID:   u.ID,
		UserID:      u.ID,
		Key:         set.UserKey,
		Limits:      s.Limits,
	}
	if b.AssetType == "Sound" {
		cfg.Deferred = b.DeferIDs
	}
	if b.IsGroup {
		cfg.CreatorType, cfg.CreatorID = "Group", b.CreatorID
	}

	run := pipeline.Start(context.Background(), s.api, s.st, cfg)
	s.track(run)
	if s.OnRun != nil {
		go s.OnRun(run)
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": run.ID})
}

func (s *Server) Retry() (*pipeline.Run, error) {
	set, err := s.st.LoadSettings()
	if err != nil || set.UserKey == "" {
		return nil, errors.New("add your API key in Silk settings")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return nil, errors.New("there's no run to retry")
	}
	select {
	case <-s.cur.Done():
	default:
		return nil, errors.New("Silk is already reuploading")
	}
	ids := s.cur.FailedIDs()
	if len(ids) == 0 {
		return nil, errors.New("nothing in the last run can be retried")
	}

	cfg := s.cur.Config()
	cfg.IDs, cfg.Deferred, cfg.Key, cfg.Limits = ids, nil, set.UserKey, s.Limits
	run := pipeline.Start(context.Background(), s.api, s.st, cfg)
	s.track(run)
	if s.OnRun != nil {
		go s.OnRun(run)
	}
	return run, nil
}

func (s *Server) Resume(a store.ActiveRun) (*pipeline.Run, error) {
	u := s.user()
	if u.ID == 0 || u.ID != a.UserID {
		return nil, errors.New("that run belongs to a different Roblox account")
	}
	set, err := s.st.LoadSettings()
	if err != nil || set.UserKey == "" {
		return nil, errors.New("add your API key in Silk settings")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur != nil {
		select {
		case <-s.cur.Done():
		default:
			return nil, errors.New("Silk is already reuploading")
		}
	}

	creatorType, creatorID := a.CreatorType, a.CreatorID
	if creatorType == "" {
		creatorType, creatorID = "User", u.ID
	}
	run := pipeline.Start(context.Background(), s.api, s.st, pipeline.Config{
		AssetType:   a.AssetType,
		IDs:         a.Remaining,
		PlaceID:     a.PlaceID,
		PlaceIDs:    a.PlaceIDs,
		CreatorType: creatorType,
		CreatorID:   creatorID,
		UserID:      u.ID,
		Key:         set.UserKey,
		Limits:      s.Limits,
	})
	s.track(run)
	if s.OnRun != nil {
		go s.OnRun(run)
	}
	return run, nil
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var b startBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		reason(w, http.StatusBadRequest, "bad request")
		return
	}
	set, _ := s.st.LoadSettings()
	u := s.user()
	if u.ID == 0 {
		reason(w, http.StatusUnauthorized, "add your cookie in Silk settings")
		return
	}

	cfg := pipeline.Config{AssetType: b.AssetType, IDs: b.IDs, CreatorType: "User", CreatorID: u.ID, Key: set.UserKey, Limits: s.Limits}
	if b.IsGroup {
		cfg.CreatorType, cfg.CreatorID = "Group", b.CreatorID
	}
	began := time.Now()
	ctx, end := s.beginCheck(r.Context(), b.CheckID)
	defer end()
	items, err := pipeline.Check(ctx, s.api, s.st, cfg)
	log.Printf("check %s: %d ids in %s", b.AssetType, len(b.IDs), time.Since(began).Round(time.Millisecond))
	switch {
	case ctx.Err() != nil:
		reason(w, http.StatusConflict, "the check was cancelled")
		return
	case errors.Is(err, context.DeadlineExceeded):
		reason(w, http.StatusGatewayTimeout, "Roblox is taking too long to answer, try again in a minute")
		return
	case errors.Is(err, roblox.ErrCookieInvalid):
		reason(w, http.StatusUnauthorized, "your Roblox cookie expired, add it again in Silk settings")
		return
	case err != nil:
		reason(w, http.StatusBadGateway, "couldn't check the ids with Roblox: "+err.Error())
		return
	}
	out := map[string]any{"items": items}
	if b.AssetType == "Sound" && s.Quota != nil {
		if left, ok := s.Quota(); ok {
			out["quotaLeft"] = left
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) known(w http.ResponseWriter, r *http.Request) {
	var b struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		reason(w, http.StatusBadRequest, "bad request")
		return
	}

	kinds := map[string]string{}
	for _, id := range b.IDs {
		n, ok := s.st.Note(id)
		switch {
		case !ok:
		case n.Missing:
			kinds[strconv.FormatInt(id, 10)] = "none"
		default:
			kinds[strconv.FormatInt(id, 10)] = pipeline.KindOf(n.TypeID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"kinds": kinds})
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	run := s.runs[r.PathValue("id")]
	s.mu.Unlock()
	if run == nil {
		reason(w, http.StatusNotFound, "unknown run")
		return
	}

	run.Cancel()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) results(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	run := s.runs[r.PathValue("id")]
	s.mu.Unlock()
	if run == nil {
		reason(w, http.StatusNotFound, "unknown run")
		return
	}

	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	pairs, next, done := run.Results(after)
	if pairs == nil {
		pairs = []store.Pair{}
	}
	snap := run.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"pairs":   pairs,
		"next":    next,
		"done":    done,
		"state":   snap.State,
		"reason":  snap.Reason,
		"total":   snap.Total,
		"handled": snap.Done + snap.Failed + snap.Skipped,
		"failed":  snap.Failed,
		"reasons": func() map[string]int {
			if !done {
				return map[string]int{}
			}
			return run.FailReasons()
		}(),
		"failedIds": func() []int64 {
			if !done {
				return []int64{}
			}
			ids := run.FailedIDs()
			if ids == nil {
				ids = []int64{}
			}
			return ids
		}(),
	})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	place, _ := strconv.ParseInt(r.URL.Query().Get("placeId"), 10, 64)
	type entry struct {
		ID        string    `json:"id"`
		AssetType string    `json:"assetType"`
		Ended     time.Time `json:"ended"`
		Count     int       `json:"count"`
	}
	out := []entry{}
	runs, _ := s.st.Runs()
	for _, run := range runs {
		if run.PlaceID == place && len(run.Pairs) > 0 && len(out) < 20 {
			out = append(out, entry{run.ID, run.AssetType, run.Ended, len(run.Pairs)})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

func (s *Server) historyRun(w http.ResponseWriter, r *http.Request) {
	runs, _ := s.st.Runs()
	for _, run := range runs {
		if run.ID == r.PathValue("id") {
			writeJSON(w, http.StatusOK, map[string]any{"assetType": run.AssetType, "pairs": run.Pairs})
			return
		}
	}
	reason(w, http.StatusNotFound, "that run isn't in Silk's history anymore")
}

func (s *Server) targets(w http.ResponseWriter, r *http.Request) {
	u := s.user()
	if u.ID == 0 {
		reason(w, http.StatusUnauthorized, "add your cookie in Silk settings")
		return
	}
	groups := []roblox.Group{}
	if s.Groups != nil {
		if got, err := s.Groups(r.Context(), u.ID); err == nil {
			groups = got
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": roblox.Group{ID: u.ID, Name: u.Name}, "groups": groups})
}
