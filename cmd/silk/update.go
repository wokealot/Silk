package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

const releasesAPI = "https://api.github.com"

type release struct {
	Tag string `json:"tag_name"`
	URL string `json:"html_url"`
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
