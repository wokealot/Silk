package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/wokealot/Silk/internal/pipeline"
	"github.com/wokealot/Silk/internal/roblox"
)

//go:generate go run ../../tools/pack plugin/Silk.rbxmx ../../plugin/default.project.json
//go:generate go run ../../tools/winres rsrc_windows_amd64.syso winres/icon-*.png

//go:embed plugin/Silk.rbxmx
var pluginFile []byte

//go:embed plugin/icon.png
var iconPNG []byte

const iconPlaceholder = `"rbxassetid://0"`

func pluginsDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserCacheDir()
	}
	return filepath.Join(base, "Roblox", "Plugins")
}

func pluginWithIcon(iconID int64) []byte {
	if iconID == 0 {
		return pluginFile
	}
	return bytes.Replace(pluginFile, []byte(iconPlaceholder), []byte(fmt.Sprintf(`"rbxassetid://%d"`, iconID)), 1)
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

func uploadIcon(ctx context.Context, c *roblox.Client, key string, userID int64) (int64, error) {
	op, err := c.CreateAsset(ctx, key, roblox.CreateRequest{AssetType: "Decal", Name: "Silk icon", Description: "Toolbar icon for the Silk plugin", ContentType: "image/png", UserID: userID, Data: iconPNG})
	if err != nil {
		return 0, err
	}
	for tries := 0; !op.Done; tries++ {
		if tries > 30 {
			return 0, errors.New("upload took too long")
		}
		time.Sleep(2 * time.Second)
		if op, err = c.GetOperation(ctx, key, op.Path); err != nil {
			return 0, err
		}
	}

	for range 40 {
		locs, err := c.Locate(ctx, []int64{op.AssetID}, 0)
		if err == nil && len(locs) == 1 && locs[0].URL != "" {
			if data, err := c.Download(ctx, locs[0].URL); err == nil {
				if id, ok := pipeline.DecalImageID(data); ok {
					return id, nil
				}
			}
		}
		time.Sleep(3 * time.Second)
	}
	return 0, errors.New("icon is still being reviewed by Roblox")
}

func iconSum() string {
	sum := sha256.Sum256(iconPNG)
	return hex.EncodeToString(sum[:8])
}

func syncPlugin(dir string, want []byte) bool {
	if !pluginPresent(dir) || pluginInstalled(dir, want) {
		return false
	}
	return installPlugin(dir, want) == nil
}
