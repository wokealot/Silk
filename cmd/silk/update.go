package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
)

const releasesAPI = "https://api.github.com"

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

type release struct {
	Tag    string  `json:"tag_name"`
	URL    string  `json:"html_url"`
	Assets []asset `json:"assets"`
}

type updateView struct {
	Tag string `json:"tag"`
	URL string `json:"url"`
}

func (r release) hasExe() bool {
	for _, a := range r.Assets {
		if a.Name == "Silk.exe" {
			return true
		}
	}
	return false
}

func offer(r release, current string) *updateView {
	if !newerVersion(r.Tag, current) || !r.hasExe() {
		return nil
	}
	return &updateView{Tag: r.Tag, URL: r.URL}
}

func latestRelease(ctx context.Context, base string) (release, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/repos/wokealot/Silk/releases/latest", nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return release{}, fmt.Errorf("github answered %d", resp.StatusCode)
	}
	var r release
	err = json.NewDecoder(resp.Body).Decode(&r)
	return r, err
}

func versionParts(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func newerVersion(latest, current string) bool {
	l, ok := versionParts(latest)
	c, ok2 := versionParts(current)
	if !ok || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func download(ctx context.Context, a asset, to string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download answered %d", resp.StatusCode)
	}

	f, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, hash), resp.Body)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	want, ok := strings.CutPrefix(a.Digest, "sha256:")
	if ok && hex.EncodeToString(hash.Sum(nil)) != want {
		return errors.New("the download doesn't match the release checksum")
	}
	return nil
}

func applyUpdate(ctx context.Context, r release, exe string) error {
	var exeAsset *asset
	for i := range r.Assets {
		if r.Assets[i].Name == "Silk.exe" {
			exeAsset = &r.Assets[i]
		}
	}
	if exeAsset == nil {
		return errors.New("this release has no Silk.exe")
	}

	next, old := exe+".new", exe+".old"
	if err := download(ctx, *exeAsset, next); err != nil {
		os.Remove(next)
		return err
	}
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(next)
		return err
	}
	if err := os.Rename(next, exe); err != nil {
		os.Rename(old, exe)
		return err
	}
	return nil
}

func cleanupOldExe() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".old")
		os.Remove(exe + ".new")
	}
}
