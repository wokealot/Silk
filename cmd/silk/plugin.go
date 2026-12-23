package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:generate go run ../../tools/pack plugin/Silk.rbxmx ../../plugin/default.project.json
//go:generate go run ../../tools/winres rsrc_windows_amd64.syso winres/icon-*.png

//go:embed plugin/Silk.rbxmx
var pluginFile []byte

const defaultPort = `"Port", 38073)`

func pluginFor(port int) []byte {
	return bytes.Replace(pluginFile, []byte(defaultPort), []byte(fmt.Sprintf(`"Port", %d)`, port)), 1)
}

func pluginsDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserCacheDir()
	}
	return filepath.Join(base, "Roblox", "Plugins")
}

func pluginInstalled(dir string, want []byte) bool {
	b, err := os.ReadFile(filepath.Join(dir, "Silk.rbxmx"))
	return err == nil && bytes.Equal(b, want)
}

func pluginPresent(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "Silk.rbxmx"))
	return err == nil
}

func installPlugin(dir string, data []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "Silk.rbxmx"), data, 0o644)
}

func syncPlugin(dir string, want []byte) bool {
	if !pluginPresent(dir) || pluginInstalled(dir, want) {
		return false
	}
	return installPlugin(dir, want) == nil
}
