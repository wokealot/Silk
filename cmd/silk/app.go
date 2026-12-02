package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/wokealot/Silk/internal/pipeline"
	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/server"
	"github.com/wokealot/Silk/internal/store"
)

type App struct {
	st     *store.Store
	client *roblox.Client
	srv    *server.Server
	hub    *hub
	token  string
	dir    string
	quit   func()

	mu         sync.Mutex
	quota      *quotaView
	quotaAt    time.Time
	viewers    int
	lastSeen   time.Time
	everSeen   bool
	openWindow func()
}

type quotaView struct {
	Used  int `json:"used"`
	Limit int `json:"limit"`
}

type groupKeyView struct {
	ID  int64  `json:"id"`
	Key string `json:"key"`
}

type stateView struct {
	Version   string                `json:"version"`
	User      roblox.User           `json:"user"`
	CookieSet bool                  `json:"cookieSet"`
	UserKey   string                `json:"userKey"`
	GroupKeys []groupKeyView        `json:"groupKeys"`
	Port      int                   `json:"port"`
	DataDir   string                `json:"dataDir"`
	Run       *pipeline.RunSnapshot `json:"run"`
	Items     []pipeline.Item       `json:"items"`
	Quota     *quotaView            `json:"quota"`
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (a *App) routes(mux *http.ServeMux) {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/state", a.state)
	api.HandleFunc("GET /api/events", a.events)
	api.HandleFunc("POST /api/cookie", a.saveCookie)
	api.HandleFunc("POST /api/key", a.saveUserKey)
	api.HandleFunc("POST /api/groupkey", a.saveGroupKey)
	api.HandleFunc("DELETE /api/groupkey/{id}", a.removeGroupKey)
	api.HandleFunc("POST /api/port", a.setPort)
	api.HandleFunc("POST /api/run/{action}", a.runAction)
	api.HandleFunc("GET /api/runs", a.runs)
	api.HandleFunc("GET /api/runs/{id}/export", a.export)
	api.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		go a.quit()
	})
	mux.Handle("/api/", uiGuard(a.token, api))

	plugin := a.srv.Handler()
	for _, p := range []string{"/status", "/runs", "/runs/"} {
		mux.Handle(p, pluginGuard(plugin))
	}
	mux.Handle("POST /focus", pluginGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		if a.openWindow != nil {
			go a.openWindow()
		}
	})))
	mux.Handle("/", http.FileServerFS(frontendFS()))
}

func (a *App) currentQuota(force bool) *quotaView {
	a.mu.Lock()
	if !force && time.Since(a.quotaAt) < time.Minute {
		q := a.quota
		a.mu.Unlock()
		return q
	}
	a.mu.Unlock()

	set, _ := a.st.LoadSettings()
	u := a.client.User()
	if set.UserKey == "" || u.ID == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	used, limit, err := a.client.AudioQuota(ctx, set.UserKey, u.ID)
	if err != nil || limit == 0 {
		return nil
	}

	q := &quotaView{Used: used, Limit: limit}
	a.mu.Lock()
	a.quota, a.quotaAt = q, time.Now()
	a.mu.Unlock()
	return q
}

func (a *App) snapshot() stateView {
	set, _ := a.st.LoadSettings()
	v := stateView{
		Version:   version,
		User:      a.client.User(),
		CookieSet: set.Cookie != "",
		UserKey:   mask(set.UserKey),
		GroupKeys: []groupKeyView{},
		Port:      set.Port,
		DataDir:   a.dir,
		Items:     []pipeline.Item{},
	}
	for id, k := range set.GroupKeys {
		v.GroupKeys = append(v.GroupKeys, groupKeyView{ID: id, Key: mask(k)})
	}
	sort.Slice(v.GroupKeys, func(i, j int) bool { return v.GroupKeys[i].ID < v.GroupKeys[j].ID })
	if run := a.srv.Current(); run != nil {
		snap := run.Snapshot()
		v.Run, v.Items = &snap, run.Items()
	}
	v.Quota = a.currentQuota(false)
	return v
}

func (a *App) state(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.snapshot())
}

func (a *App) broadcastState() {
	a.hub.publish("state", a.snapshot())
}

func (a *App) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	c := a.hub.subscribe()
	a.viewer(1)
	defer func() {
		a.hub.unsubscribe(c)
		a.viewer(-1)
	}()

	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-c:
			if !open {
				return
			}
			w.Write(msg)
			flusher.Flush()
		case <-ping.C:
			w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}

func (a *App) viewer(delta int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.viewers += delta
	a.lastSeen = time.Now()
	if delta > 0 {
		a.everSeen = true
	}
}

func (a *App) watchViewers(grace time.Duration) {
	for range time.Tick(time.Second) {
		a.mu.Lock()
		gone := a.everSeen && a.viewers == 0 && time.Since(a.lastSeen) > grace
		a.mu.Unlock()
		if gone {
			a.quit()
			return
		}
	}
}

func (a *App) saveCookie(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Cookie string `json:"cookie"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, http.StatusBadRequest, "bad request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	u, err := a.client.SetCookie(ctx, b.Cookie)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}

	set, _ := a.st.LoadSettings()
	set.Cookie = a.client.Cookie()
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	if run := a.srv.Current(); run != nil && run.Snapshot().Reason == "cookie expired" {
		run.Resume()
	}
	a.currentQuota(true)
	writeJSON(w, http.StatusOK, u)
	go a.broadcastState()
}

func (a *App) saveUserKey(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Key string `json:"key"`
	}
	if err := readJSON(r, &b); err != nil || b.Key == "" {
		fail(w, http.StatusBadRequest, "paste an API key")
		return
	}
	u := a.client.User()
	if u.ID == 0 {
		fail(w, http.StatusBadRequest, "add your cookie first")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if _, _, err := a.client.AudioQuota(ctx, b.Key, u.ID); err != nil {
		fail(w, http.StatusBadRequest, "Roblox rejected that key: "+err.Error())
		return
	}

	set, _ := a.st.LoadSettings()
	set.UserKey = b.Key
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	a.resumeIfKeyPause()
	a.currentQuota(true)
	w.WriteHeader(http.StatusNoContent)
	go a.broadcastState()
}

func (a *App) resumeIfKeyPause() {
	if run := a.srv.Current(); run != nil && run.Snapshot().State == pipeline.StatePaused {
		run.Resume()
	}
}

func (a *App) saveGroupKey(w http.ResponseWriter, r *http.Request) {
	var b struct {
		GroupID int64  `json:"groupId"`
		Key     string `json:"key"`
	}
	if err := readJSON(r, &b); err != nil || b.GroupID <= 0 || b.Key == "" {
		fail(w, http.StatusBadRequest, "enter a group id and an API key")
		return
	}
	set, _ := a.st.LoadSettings()
	set.GroupKeys[b.GroupID] = b.Key
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	a.resumeIfKeyPause()
	w.WriteHeader(http.StatusNoContent)
	go a.broadcastState()
}

func (a *App) removeGroupKey(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	set, _ := a.st.LoadSettings()
	delete(set.GroupKeys, id)
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
	go a.broadcastState()
}

func (a *App) setPort(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Port int `json:"port"`
	}
	if err := readJSON(r, &b); err != nil || b.Port < 1024 || b.Port > 49151 {
		fail(w, http.StatusBadRequest, "port has to be between 1024 and 49151")
		return
	}
	set, _ := a.st.LoadSettings()
	set.Port = b.Port
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
	go a.broadcastState()
}

func (a *App) runAction(w http.ResponseWriter, r *http.Request) {
	run := a.srv.Current()
	if run == nil {
		fail(w, http.StatusNotFound, "nothing is running")
		return
	}
	switch r.PathValue("action") {
	case "pause":
		run.Pause("paused by you")
	case "resume":
		run.Resume()
	case "cancel":
		run.Cancel()
	case "skip":
		var b struct {
			ID int64 `json:"id"`
		}
		if err := readJSON(r, &b); err != nil {
			fail(w, http.StatusBadRequest, "bad request")
			return
		}
		run.Skip(b.ID)
	default:
		fail(w, http.StatusNotFound, "unknown action")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) runs(w http.ResponseWriter, r *http.Request) {
	runs, err := a.st.Runs()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

func (a *App) export(w http.ResponseWriter, r *http.Request) {
	runs, _ := a.st.Runs()
	for _, run := range runs {
		if run.ID != r.PathValue("id") {
			continue
		}
		pairs := run.Pairs
		if pairs == nil {
			pairs = []store.Pair{}
		}
		name := fmt.Sprintf("Silk_%s_%s.json", run.AssetType, run.Started.Format("2006-01-02_15-04-05"))
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
		writeJSON(w, http.StatusOK, pairs)
		return
	}
	fail(w, http.StatusNotFound, "run not found")
}

func (a *App) pump(run *pipeline.Run) {
	a.broadcastState()
	for {
		select {
		case e := <-run.Events:
			a.hub.publish(e.Kind, e)
		case <-run.Done():
			for {
				select {
				case e := <-run.Events:
					a.hub.publish(e.Kind, e)
				default:
					a.broadcastState()
					return
				}
			}
		}
	}
}
