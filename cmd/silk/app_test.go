package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/server"
	"github.com/wokealot/Silk/internal/store"
)

func TestEveryPluginRouteReachesTheServer(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client := roblox.New(roblox.DefaultHosts())
	app := &App{st: st, client: client, srv: server.New(st, client, version, client.User), hub: newHub(), token: "t", dir: t.TempDir()}
	mux := http.NewServeMux()
	app.routes(mux)

	for _, route := range []struct{ method, path string }{
		{"GET", "/status"},
		{"POST", "/runs"},
		{"GET", "/runs/abc/results"},
		{"POST", "/check"},
		{"POST", "/check/cancel"},
		{"POST", "/known"},
		{"GET", "/targets"},
	} {
		req := httptest.NewRequest(route.method, route.path, strings.NewReader("{}"))
		req.Host = "127.0.0.1:38073"
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code == http.StatusNotFound && !strings.Contains(rec.Body.String(), "run") {
			t.Errorf("%s %s is not routed to the plugin server (404)", route.method, route.path)
		}
	}
}

func TestFailedPluginRequestsAreLogged(t *testing.T) {
	st, _ := store.Open(t.TempDir())
	client := roblox.New(roblox.DefaultHosts())
	app := &App{st: st, client: client, srv: server.New(st, client, version, client.User), hub: newHub(), token: "t", dir: t.TempDir()}
	mux := http.NewServeMux()
	app.routes(mux)
	events := app.hub.subscribe()

	req := httptest.NewRequest("POST", "/check", strings.NewReader("{}"))
	req.Host = "127.0.0.1:38073"
	mux.ServeHTTP(httptest.NewRecorder(), req)

	select {
	case msg := <-events:
		if !strings.Contains(string(msg), "plugin POST /check failed (401)") {
			t.Fatalf("unexpected log %s", msg)
		}
	default:
		t.Fatal("failed plugin request was not logged")
	}
}

func TestQuitWaitsForARunningRun(t *testing.T) {
	long := time.Now().Add(-time.Minute)
	if quitDue(true, 0, long, 8*time.Second, true) {
		t.Fatal("quit while a run was still going")
	}
	if !quitDue(true, 0, long, 8*time.Second, false) {
		t.Fatal("didn't quit after the window closed and nothing was running")
	}
	if quitDue(true, 1, long, 8*time.Second, false) {
		t.Fatal("quit with a window open")
	}
	if quitDue(false, 0, long, 8*time.Second, false) {
		t.Fatal("quit before the window ever connected")
	}
}

func TestIDExportImportRoutes(t *testing.T) {
	st, _ := store.Open(t.TempDir())
	st.MapPut(1000000001, "User:1", 2000000001)
	client := roblox.New(roblox.DefaultHosts())
	app := &App{st: st, client: client, srv: server.New(st, client, version, client.User), hub: newHub(), token: "t", dir: t.TempDir()}
	mux := http.NewServeMux()
	app.routes(mux)

	req := httptest.NewRequest("GET", "/api/ids/export", nil)
	req.Host, req.Header = "127.0.0.1:38073", http.Header{"X-Silk-Token": {"t"}}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "2000000001") || !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("export %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest("POST", "/api/ids/import", strings.NewReader(`{"Group:9":{"1000000002":2000000002}}`))
	req.Host, req.Header = "127.0.0.1:38073", http.Header{"X-Silk-Token": {"t"}, "Content-Type": {"application/json"}}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"added":1`) {
		t.Fatalf("import %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := st.MapGet(1000000002, "Group:9"); !ok {
		t.Fatal("imported id not saved")
	}
}

func TestTrayOnlyWhileARunCarriesOnWithoutAWindow(t *testing.T) {
	gone := time.Now().Add(-5 * time.Second)
	if !trayDue(true, 0, gone, 2*time.Second, true) {
		t.Fatal("window closed during a run should show the tray icon")
	}
	if trayDue(true, 0, gone, 2*time.Second, false) {
		t.Fatal("no run means no tray icon, Silk just quits")
	}
	if trayDue(true, 1, gone, 2*time.Second, true) {
		t.Fatal("an open window means no tray icon")
	}
	if trayDue(true, 0, time.Now(), 2*time.Second, true) {
		t.Fatal("a quick reload shouldn't flash the tray icon")
	}
}
