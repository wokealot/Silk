package main

import (
	"context"
	"crypto/rand"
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
	"path/filepath"
	"sync"
	"time"

	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/server"
	"github.com/wokealot/Silk/internal/store"
)

const version = "2.0.0"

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

func alreadyRunning(port int) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/status", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var s struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(resp.Body).Decode(&s) != nil || s.Version == "" {
		return false
	}
	focus, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/focus", port), "application/json", nil)
	if err == nil {
		focus.Body.Close()
	}
	return true
}

func main() {
	dir := dataDir()
	st, err := store.Open(dir)
	if err != nil {
		fatal("Silk could not open its data folder: " + err.Error())
	}
	f, err := os.OpenFile(filepath.Join(dir, "silk.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err == nil {
		log.SetOutput(f)
	}

	set, err := st.LoadSettings()
	if err != nil {
		log.Println("settings:", err)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", set.Port))
	if err != nil {
		if alreadyRunning(set.Port) {
			return
		}
		fatal(fmt.Sprintf("Port %d is taken by another program. Close it or change the port in %s.", set.Port, filepath.Join(dir, "settings.json")))
	}

	client := roblox.New(roblox.DefaultHosts())
	if set.Cookie != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		if _, err := client.SetCookie(ctx, set.Cookie); err != nil {
			log.Println("saved cookie:", err)
		}
		cancel()
	}

	srv := server.New(st, client, version, client.User)
	var once sync.Once
	done := make(chan struct{})
	app := &App{st: st, client: client, srv: srv, hub: newHub(), token: newToken(), dir: dir}
	app.quit = func() { once.Do(func() { close(done) }) }
	srv.OnRun = app.pump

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

	go app.openWindow()
	go app.watchViewers(8 * time.Second)

	<-done
	srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	httpSrv.Shutdown(ctx)
}
