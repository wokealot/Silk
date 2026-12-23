package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
}

func TestUIGuardNeedsToken(t *testing.T) {
	h := uiGuard("tok", okHandler())

	req := httptest.NewRequest("POST", "http://127.0.0.1:38073/api/cookie", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "http://127.0.0.1:38073/api/cookie", nil)
	req.Header.Set("X-Silk-Token", "tok")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("with token: %d", rec.Code)
	}
}

func TestUIGuardEventsTokenInQuery(t *testing.T) {
	h := uiGuard("tok", okHandler())
	req := httptest.NewRequest("GET", "http://localhost:38073/api/events?t=tok", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestGuardsRejectForeignHost(t *testing.T) {
	for name, h := range map[string]http.Handler{"ui": uiGuard("tok", okHandler()), "plugin": pluginGuard(okHandler())} {
		req := httptest.NewRequest("GET", "http://evil.example:38073/status", nil)
		req.Header.Set("X-Silk-Token", "tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: %d", name, rec.Code)
		}
	}
}

func TestPluginGuardRejectsBrowserOrigin(t *testing.T) {
	h := pluginGuard(okHandler())
	req := httptest.NewRequest("POST", "http://127.0.0.1:38073/runs", strings.NewReader("{}"))
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "http://127.0.0.1:38073/runs", strings.NewReader("{}"))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("studio request blocked: %d", rec.Code)
	}
}

func TestHubFansOut(t *testing.T) {
	h := newHub()
	a, b := h.subscribe(), h.subscribe()
	h.publish("item", map[string]int{"id": 1})
	for _, c := range []chan []byte{a, b} {
		select {
		case msg := <-c:
			if !strings.Contains(string(msg), `"id":1`) || !strings.HasPrefix(string(msg), "event: item") {
				t.Fatalf("msg %q", msg)
			}
		case <-time.After(time.Second):
			t.Fatal("no message")
		}
	}
	h.unsubscribe(a)
	h.publish("x", 1)
	if _, open := <-a; open {
		t.Fatal("unsubscribed channel still open")
	}
}

func TestMaskKey(t *testing.T) {
	if got := mask("abcdefghijkl"); got != "••••••••ijkl" {
		t.Fatalf("got %q", got)
	}
	if got := mask(""); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestInstallPlugin(t *testing.T) {
	dir := t.TempDir() + "/Roblox/Plugins"
	if pluginInstalled(dir, pluginFile) {
		t.Fatal("installed before install")
	}
	if err := installPlugin(dir, pluginFile); err != nil {
		t.Fatal(err)
	}
	if !pluginInstalled(dir, pluginFile) {
		t.Fatal("not installed")
	}
}

func TestLocalHostNames(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:38073": true, "127.0.0.1:38073": true, "[::1]:38073": true, "[::1]": true,
		"evil.example:38073": false, "localhost.evil.example": false, "192.168.1.5:38073": false,
	} {
		req := httptest.NewRequest("GET", "/status", nil)
		req.Host = host
		if got := localHost(req); got != want {
			t.Errorf("localHost(%q) = %v", host, got)
		}
	}
}
