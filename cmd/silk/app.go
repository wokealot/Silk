package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	latest     release
	checkedAt  time.Time
	signingIn  atomic.Bool
	restart    atomic.Bool
	updating   atomic.Bool
	accent     atomic.Value
	avatars    map[int64]string
	openWindow func()
}

type quotaView struct {
	Used    int       `json:"used"`
	Limit   int       `json:"limit"`
	ResetAt time.Time `json:"resetAt"`
}

type accountView struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	KeySet bool   `json:"keySet"`
	Avatar string `json:"avatar"`
	Active bool   `json:"active"`
}

type stateView struct {
	Version   string                `json:"version"`
	User      roblox.User           `json:"user"`
	CookieSet bool                  `json:"cookieSet"`
	SigningIn bool                  `json:"signingIn"`
	UserKey   string                `json:"userKey"`
	Accent    string                `json:"accent"`
	Accounts  []accountView         `json:"accounts"`
	Port      int                   `json:"port"`
	DataDir   string                `json:"dataDir"`
	Run       *pipeline.RunSnapshot `json:"run"`
	Items     []pipeline.Item       `json:"items"`
	Quota     *quotaView            `json:"quota"`

	PluginInstalled bool           `json:"pluginInstalled"`
	PluginSeen      bool           `json:"pluginSeen"`
	PluginsDir      string         `json:"pluginsDir"`
	Avatar          string         `json:"avatar"`
	Update          *updateView    `json:"update"`
	Latest          string         `json:"latest"`
	Resume          *resumeView    `json:"resume"`
	Month           map[string]int `json:"month"`
	LastRun         *lastRunView   `json:"lastRun"`
	Daily           []dayView      `json:"daily"`
	Recent          []lastRunView  `json:"recent"`
	Totals          totalsView     `json:"totals"`
}

type resumeView struct {
	AssetType string    `json:"assetType"`
	Remaining int       `json:"remaining"`
	Started   time.Time `json:"started"`
	Waiting   bool      `json:"waiting"`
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

func (a *App) signIn(cookie string, tried func()) {
	defer a.signingIn.Store(false)
	var once sync.Once
	defer once.Do(tried)
	if cookie == "" {
		return
	}

	for wait := 2 * time.Second; ; wait = min(wait*2, 30*time.Second) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		u, err := a.client.Authenticated(ctx, strings.TrimSpace(cookie))
		cancel()

		set, loadErr := a.st.LoadSettings()
		if a.client.User().ID != 0 || (loadErr == nil && set.Cookie != cookie) {
			return
		}
		if err == nil {
			a.client.Use(cookie, u)
			if _, saved := set.Account(u.ID); loadErr == nil && !saved {
				set.Remember(u.ID, u.Name)
				a.st.SaveSettings(set)
			}
			a.signingIn.Store(false)
			once.Do(tried)
			a.broadcastState()
			return
		}

		log.Println("saved cookie:", err)
		if errors.Is(err, roblox.ErrCookieInvalid) {
			a.signingIn.Store(false)
			once.Do(tried)
			a.broadcastState()
			return
		}
		once.Do(tried)
		time.Sleep(wait)
	}
}

func (a *App) routes(mux *http.ServeMux) {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/state", a.state)
	api.HandleFunc("GET /api/events", a.events)
	api.HandleFunc("POST /api/cookie", a.saveCookie)
	api.HandleFunc("POST /api/key", a.saveUserKey)
	api.HandleFunc("POST /api/account/switch", a.switchAccount)
	api.HandleFunc("POST /api/account/remove", a.removeAccount)
	api.HandleFunc("POST /api/port", a.setPort)
	api.HandleFunc("POST /api/accent", a.setAccent)
	api.HandleFunc("POST /api/plugin/install", func(w http.ResponseWriter, r *http.Request) {
		set, _ := a.st.LoadSettings()
		if err := installPlugin(pluginsDir(), pluginFor(set.Port)); err != nil {
			fail(w, http.StatusInternalServerError, "couldn't write the plugin: "+err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("POST /api/plugin/open", func(w http.ResponseWriter, r *http.Request) {
		os.MkdirAll(pluginsDir(), 0o755)
		if err := openFolder(pluginsDir()); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("POST /api/run/{action}", a.runAction)
	api.HandleFunc("GET /api/runs", a.runs)
	api.HandleFunc("POST /api/data/open", func(w http.ResponseWriter, r *http.Request) {
		if err := openFolder(a.dir); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("POST /api/update", a.update)
	api.HandleFunc("POST /api/open-release", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			URL string `json:"url"`
		}
		if err := readJSON(r, &b); err != nil || !releaseURL(b.URL) {
			fail(w, http.StatusBadRequest, "not a Silk release link")
			return
		}
		if err := openFolder(b.URL); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		go a.checkUpdate()
	})
	api.HandleFunc("POST /api/resume", func(w http.ResponseWriter, r *http.Request) {
		act, ok := a.st.LoadActive()
		if !ok {
			fail(w, http.StatusNotFound, "there's no run to resume")
			return
		}
		if _, err := a.srv.Resume(act); err != nil {
			fail(w, http.StatusConflict, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("POST /api/resume/discard", func(w http.ResponseWriter, r *http.Request) {
		a.st.ClearActive()
		w.WriteHeader(http.StatusNoContent)
		go a.broadcastState()
	})
	api.HandleFunc("GET /api/ids/export", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="silk-ids.json"`)
		json.NewEncoder(w).Encode(a.st.ExportIDs())
	})
	api.HandleFunc("POST /api/ids/import", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]map[int64]int64
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, "that isn't a Silk id file")
			return
		}
		added, err := a.st.ImportIDs(in)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"added": added})
	})
	api.HandleFunc("POST /api/forget", func(w http.ResponseWriter, r *http.Request) {
		if err := a.st.ForgetIDs(); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("DELETE /api/runs", func(w http.ResponseWriter, r *http.Request) {
		if err := a.st.ClearRuns(); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("GET /api/runs/{id}/export", a.export)
	api.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		go a.quit()
	})
	mux.Handle("/api/", uiGuard(a.token, api))

	plugin := a.logFailures(a.srv.Handler())
	for _, p := range []string{"/status", "/runs", "/runs/", "/check", "/check/cancel", "/targets", "/known", "/history", "/history/"} {
		mux.Handle(p, pluginGuard(plugin))
	}
	mux.Handle("POST /handoff", pluginGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if run := a.srv.Current(); run != nil {
			select {
			case <-run.Done():
			default:
				w.WriteHeader(http.StatusConflict)
				return
			}
		}
		a.mu.Lock()
		viewers := a.viewers > 0
		a.mu.Unlock()
		writeHandoff(a.dir, a.token, viewers)
		w.WriteHeader(http.StatusNoContent)
		a.hub.publish("bye", struct{}{})
		go func() {
			time.Sleep(300 * time.Millisecond)
			a.quit()
		}()
	})))
	mux.Handle("POST /focus", pluginGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		if a.openWindow != nil {
			go a.openWindow()
		}
	})))
	files := http.FileServerFS(frontendFS())
	page, _ := fs.ReadFile(frontendFS(), "index.html")
	page = bytes.ReplaceAll(page, []byte("{{version}}"), []byte(version))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		files.ServeHTTP(w, r)
	}))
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
	got, err := a.client.AudioQuota(ctx, set.UserKey, u.ID)
	if err != nil || got.Limit == 0 {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.quotaAt = time.Now().Add(-30 * time.Second)
		return a.quota
	}

	q := &quotaView{Used: got.Used, Limit: got.Limit, ResetAt: got.ResetAt}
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
		SigningIn: a.signingIn.Load(),
		UserKey:   mask(set.UserKey),
		Accent:    set.Accent,
		Port:      set.Port,
		DataDir:   a.dir,
		Items:     []pipeline.Item{},
	}
	v.Accounts = []accountView{}
	for _, acc := range set.Accounts {
		v.Accounts = append(v.Accounts, accountView{ID: acc.ID, Name: acc.Name, KeySet: acc.UserKey != "", Avatar: a.avatar(acc.ID), Active: acc.ID == v.User.ID})
	}
	if run := a.srv.Current(); run != nil {
		snap := run.Snapshot()
		v.Run, v.Items = &snap, run.Items()
	}
	v.Quota = a.currentQuota(false)
	v.PluginsDir = pluginsDir()
	v.PluginInstalled = pluginPresent(v.PluginsDir)
	v.PluginSeen = a.srv.PluginSeen()
	v.Avatar = a.avatar(v.User.ID)
	if runs, err := a.st.Runs(); err == nil {
		v.Month, v.LastRun = monthStats(runs, time.Now()), lastRun(runs)
		v.Daily, v.Recent, v.Totals = dailyStats(runs, time.Now(), time.Local), recentRuns(runs, 5), totalStats(runs)
	}
	for _, ids := range a.st.ExportIDs() {
		v.Totals.Remembered += len(ids)
	}
	if act, ok := a.st.LoadActive(); ok && act.UserID == v.User.ID && !a.running() {
		v.Resume = &resumeView{AssetType: act.AssetType, Remaining: len(act.Remaining), Started: act.Started, Waiting: act.Waiting}
	}
	a.mu.Lock()
	v.Latest = a.latest.Tag
	v.Update = offer(a.latest, version)
	a.mu.Unlock()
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

func quitDue(everSeen bool, viewers int, lastSeen time.Time, grace time.Duration, running bool) bool {
	return everSeen && viewers == 0 && time.Since(lastSeen) > grace && !running
}

func trayDue(everSeen bool, viewers int, lastSeen time.Time, grace time.Duration, running bool) bool {
	return everSeen && viewers == 0 && time.Since(lastSeen) > grace && running
}

func (a *App) running() bool {
	run := a.srv.Current()
	if run == nil {
		return false
	}
	select {
	case <-run.Done():
		return false
	default:
		return true
	}
}

func (a *App) watchViewers(grace time.Duration) {
	shown := false
	for range time.Tick(time.Second) {
		a.mu.Lock()
		everSeen, viewers, lastSeen := a.everSeen, a.viewers, a.lastSeen
		a.mu.Unlock()
		running := a.running()
		if quitDue(everSeen, viewers, lastSeen, grace, running || a.srv.Checking()) {
			showTray(false)
			a.quit()
			return
		}
		if want := trayDue(everSeen, viewers, lastSeen, 2*time.Second, running); want != shown {
			shown = want
			showTray(want)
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
	before := a.client.User().ID
	if a.running() {
		who, err := a.client.Authenticated(ctx, strings.TrimSpace(b.Cookie))
		if err == nil && who.ID != before {
			fail(w, http.StatusConflict, "wait for the current run to finish before changing accounts")
			return
		}
	}
	u, err := a.client.SetCookie(ctx, b.Cookie)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}

	set, err := a.st.LoadSettings()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not read settings: "+err.Error())
		return
	}
	if u.ID != before && before != 0 {
		saved, _ := set.Account(u.ID)
		set.UserKey = saved.UserKey
	}
	set.Cookie = a.client.Cookie()
	set.Remember(u.ID, u.Name)
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	if run := a.srv.Current(); run != nil && run.Snapshot().Reason == "cookie expired" {
		run.Resume()
	}
	if u.ID != before {
		a.forgetQuota()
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
	if _, err := a.client.AudioQuota(ctx, b.Key, u.ID); err != nil {
		fail(w, http.StatusBadRequest, "Roblox rejected that key: "+err.Error())
		return
	}

	set, err := a.st.LoadSettings()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not read settings: "+err.Error())
		return
	}
	set.UserKey = b.Key
	set.Remember(u.ID, u.Name)
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	a.resumeIfKeyPause(b.Key)
	a.currentQuota(true)
	w.WriteHeader(http.StatusNoContent)
	go a.broadcastState()
}

func (a *App) switchAccount(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID int64 `json:"id"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, http.StatusBadRequest, "bad request")
		return
	}
	if a.running() {
		fail(w, http.StatusConflict, "wait for the current run to finish before changing accounts")
		return
	}

	set, err := a.st.LoadSettings()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not read settings: "+err.Error())
		return
	}
	if !set.Use(b.ID) {
		fail(w, http.StatusNotFound, "that account isn't saved")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	u, err := a.client.SetCookie(ctx, set.Cookie)
	if err != nil {
		fail(w, http.StatusBadRequest, "that login no longer works, add its cookie again in Setup: "+err.Error())
		return
	}

	set.Remember(u.ID, u.Name)
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	a.forgetQuota()
	a.currentQuota(true)
	writeJSON(w, http.StatusOK, u)
	go a.broadcastState()
}

func (a *App) forgetQuota() {
	a.mu.Lock()
	a.quota, a.quotaAt = nil, time.Time{}
	a.mu.Unlock()
}

func (a *App) removeAccount(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID int64 `json:"id"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, http.StatusBadRequest, "bad request")
		return
	}
	if b.ID == a.client.User().ID {
		fail(w, http.StatusConflict, "switch to another account first")
		return
	}

	set, err := a.st.LoadSettings()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not read settings: "+err.Error())
		return
	}
	set.Forget(b.ID)
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
	go a.broadcastState()
}

func (a *App) resumeIfKeyPause(key string) {
	run := a.srv.Current()
	if run == nil || !a.running() || run.Config().UserID != a.client.User().ID {
		return
	}
	run.SetKey(key)
	if run.Snapshot().Reason == pipeline.KeyRejected {
		run.Resume()
	}
}

var accents = []string{"mono", "red", "blue", "purple", "pink"}

func (a *App) setAccent(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Accent string `json:"accent"`
	}
	if err := readJSON(r, &b); err != nil || !slices.Contains(accents, b.Accent) {
		fail(w, http.StatusBadRequest, "unknown accent")
		return
	}
	set, err := a.st.LoadSettings()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not read settings: "+err.Error())
		return
	}
	set.Accent = b.Accent
	if err := a.st.SaveSettings(set); err != nil {
		fail(w, http.StatusInternalServerError, "could not save: "+err.Error())
		return
	}
	a.accent.Store(b.Accent)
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
	set, err := a.st.LoadSettings()
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not read settings: "+err.Error())
		return
	}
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
	case "retry":
		if _, err := a.srv.Retry(); err != nil {
			fail(w, http.StatusConflict, err.Error())
			return
		}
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
			logEvent(e)
			if e.Run != nil {
				setTaskbar(taskbarFor(*e.Run))
				setTrayTip(trayTip(*e.Run))
			}
			a.hub.publish(e.Kind, e)
		case <-run.Done():
			setTaskbar(barState{Mode: barNone})
			if !silkFocused() {
				notify(doneMessage(run.Snapshot()))
			}
			for {
				select {
				case e := <-run.Events:
					logEvent(e)
					a.hub.publish(e.Kind, e)
				default:
					a.broadcastState()
					return
				}
			}
		}
	}
}

func (a *App) avatar(userID int64) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if userID == 0 {
		return ""
	}
	if url, asked := a.avatars[userID]; asked {
		return url
	}
	if a.avatars == nil {
		a.avatars = map[int64]string{}
	}
	a.avatars[userID] = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		url, err := a.client.Avatar(ctx, userID)
		if err != nil || url == "" {
			time.AfterFunc(time.Minute, func() {
				a.mu.Lock()
				defer a.mu.Unlock()
				delete(a.avatars, userID)
			})
			return
		}
		a.mu.Lock()
		a.avatars[userID] = url
		a.mu.Unlock()
		a.broadcastState()
	}()
	return ""
}

func (a *App) checkUpdate() {
	a.mu.Lock()
	if time.Since(a.checkedAt) < time.Minute {
		a.mu.Unlock()
		return
	}
	a.checkedAt = time.Now()
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r, err := latestRelease(ctx, releasesAPI)
	if err != nil {
		log.Println("update check:", err)
		return
	}

	a.mu.Lock()
	changed := r.Tag != a.latest.Tag || r.hasExe() != a.latest.hasExe()
	a.latest = r
	a.mu.Unlock()
	if changed {
		a.broadcastState()
	}
}

func (a *App) watchUpdates(every time.Duration) {
	for {
		a.checkUpdate()
		time.Sleep(every)
	}
}

func (a *App) update(w http.ResponseWriter, r *http.Request) {
	if run := a.srv.Current(); run != nil {
		select {
		case <-run.Done():
		default:
			fail(w, http.StatusConflict, "wait for the current run to finish first")
			return
		}
	}

	a.mu.Lock()
	latest := a.latest
	a.mu.Unlock()
	if !newerVersion(latest.Tag, version) {
		fail(w, http.StatusConflict, "you're already on the latest version")
		return
	}
	if !latest.hasExe() {
		fail(w, http.StatusConflict, "this version is still being built, try again in a minute")
		return
	}
	if !a.updating.CompareAndSwap(false, true) {
		fail(w, http.StatusConflict, "already updating")
		return
	}
	defer a.updating.Store(false)

	exe, err := os.Executable()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if err := applyUpdate(ctx, latest, exe); err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}

	a.mu.Lock()
	viewers := a.viewers > 0
	a.mu.Unlock()
	writeHandoff(a.dir, a.token, viewers)
	w.WriteHeader(http.StatusNoContent)
	a.restart.Store(true)
	a.hub.publish("bye", struct{}{})
	go func() {
		time.Sleep(300 * time.Millisecond)
		a.quit()
	}()
}

type recorder struct {
	http.ResponseWriter
	code int
	body []byte
}

func (r *recorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.code >= 400 && len(r.body) < 1024 {
		r.body = append(r.body, b...)
	}
	return r.ResponseWriter.Write(b)
}

func (a *App) logFailures(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		if rec.code < 400 {
			return
		}

		why := strings.TrimSpace(string(rec.body))
		var body struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal(rec.body, &body) == nil && body.Reason != "" {
			why = body.Reason
		}
		msg := fmt.Sprintf("plugin %s %s failed (%d): %s", r.Method, r.URL.Path, rec.code, why)
		log.Println(msg)
		a.hub.publish("log", pipeline.Event{Kind: "log", Level: "warn", Log: msg})
	})
}

func logEvent(e pipeline.Event) {
	switch {
	case e.Kind == "log" && e.Log != "":
		log.Printf("%s: %s", e.Level, e.Log)
	case e.Item != nil && e.Item.State == pipeline.StateFailed:
		log.Printf("failed %d (%s): %s", e.Item.ID, e.Item.Name, e.Item.Reason)
	}
}
