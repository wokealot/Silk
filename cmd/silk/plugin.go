package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
)

//go:generate go run ../../tools/pack plugin/Silk.rbxmx ../../plugin/default.project.json

//go:embed plugin/Silk.rbxmx
var pluginFile []byte

func pluginsDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserCacheDir()
	}
	return filepath.Join(base, "Roblox", "Plugins")
}

func pluginInstalled(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "Silk.rbxmx"))
	return err == nil && bytes.Equal(b, pluginFile)
}

func installPlugin(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "Silk.rbxmx"), pluginFile, 0o644)
}
