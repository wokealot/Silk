package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/server"
	"github.com/wokealot/Silk/internal/store"
)

const version = "2.3.1"

//go:embed frontend
var frontend embed.FS

func frontendFS() fs.FS {
	sub, err := fs.Sub(frontend, "frontend")
	if err != nil {
		panic(err)
	}
	return sub
}

func dataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Silk")
}

func newToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func buildID() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func alreadyRunning(port int, build string) (running bool, replaced bool) {
	c := &http.Client{Timeout: 2 * time.Second}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	resp, err := c.Get(base + "/status")
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	var s struct {
		Version string `json:"version"`
		Build   string `json:"build"`
	}
	if json.NewDecoder(resp.Body).Decode(&s) != nil || s.Version == "" {
		return false, false
	}
	if build != "" && s.Build != build {
		handoff, err := c.Post(base+"/handoff", "application/json", nil)
		if err == nil {
			handoff.Body.Close()
			if handoff.StatusCode == http.StatusNoContent {
				return true, true
			}
		}
	}
	focus, err := c.Post(base+"/focus", "application/json", nil)
	if err == nil {
		focus.Body.Close()
	}
	return true, false
}

func listen(port int, build string) (net.Listener, bool) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		return ln, false
	}
	running, replaced := alreadyRunning(port, build)
	if !replaced {
		return nil, running
	}
	for range 30 {
		time.Sleep(200 * time.Millisecond)
		if ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			return ln, false
		}
	}
	return nil, false
}

func serveIPv6(srv *http.Server, port int) {
	var err error
	for range 15 {
		var ln net.Listener
		if ln, err = net.Listen("tcp", fmt.Sprintf("[::1]:%d", port)); err == nil {
			if err = srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
				log.Println("serve ipv6:", err)
			}
			return
		}
		time.Sleep(time.Second)
	}
	log.Println("listen ipv6:", err)
}

func main() {
	dir := dataDir()
	st, err := store.Open(dir)
	if err != nil {
		fatal("Silk could not open its data folder: " + err.Error())
	}
	logPath := filepath.Join(dir, "silk.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() > 1<<20 {
		os.Rename(logPath, filepath.Join(dir, "silk.old.log"))
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		log.SetOutput(f)
	}

	set, err := st.LoadSettings()
	if err != nil {
		log.Println("settings:", err)
	}

	build := buildID()
	ln, running := listen(set.Port, build)
	if ln == nil {
		if running {
			return
		}
		fatal(fmt.Sprintf("Port %d is taken by another program. Close it or change the port in %s.", set.Port, filepath.Join(dir, "settings.json")))
	}

	client := roblox.New(roblox.DefaultHosts())

	cleanupOldExe()
	syncPlugin(pluginsDir(), pluginFor(set.Port))
	go refreshIcon()

	srv := server.New(st, client, version, client.User)
	var once sync.Once
	done := make(chan struct{})
	token, open := newToken(), true
	if h, ok := readHandoff(dir); ok {
		token, open = h.Token, !h.Viewers
	}
	app := &App{st: st, client: client, srv: srv, hub: newHub(), token: token, dir: dir}
	app.accent.Store(set.Accent)
	srv.Accent = func() string { return app.accent.Load().(string) }
	app.quit = func() { once.Do(func() { close(done) }) }
	srv.OnRun = app.pump
	app.signingIn.Store(set.Cookie != "")
	srv.SigningIn = app.signingIn.Load
	srv.Build = build
	srv.Groups = client.UserGroups
	srv.Quota = func() (int, bool) {
		q := app.currentQuota(false)
		if q == nil {
			return 0, false
		}
		return max(q.Limit-q.Used, 0), true
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", set.Port, app.token)
	app.openWindow = func() {
		if err := openWindow(url, filepath.Join(dir, "window")); err != nil {
			log.Println("window:", err)
		}
	}

	mux := http.NewServeMux()
	app.routes(mux)
	httpSrv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println("serve:", err)
			app.quit()
		}
	}()
	go serveIPv6(httpSrv, set.Port)

	signedIn := make(chan struct{})
	go app.signIn(set.Cookie, func() { close(signedIn) })

	startTray(app.openWindow, func() {
		srv.Suspend()
		app.quit()
	})
	if open {
		go func() {
			select {
			case <-signedIn:
			case <-time.After(5 * time.Second):
			}
			app.openWindow()
		}()
	}
	go app.watchViewers(8 * time.Second)
	go app.watchUpdates(30 * time.Minute)

	<-done
	stopTray()
	srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	httpSrv.Shutdown(ctx)
	waitForNotifications(9 * time.Second)

	if app.restart.Load() {
		if exe, err := os.Executable(); err == nil {
			exec.Command(exe).Start()
		}
	}
}
