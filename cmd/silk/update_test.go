package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v2.0.1", "2.0.0", true},
		{"v2.1.0", "2.0.9", true},
		{"v10.0.0", "9.9.9", true},
		{"v2.0.0", "2.0.0", false},
		{"v1.9.0", "2.0.0", false},
		{"garbage", "2.0.0", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.latest, c.current, got)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/wokealot/Silk/releases/latest" {
			t.Errorf("path %s", r.URL.Path)
		}
		io.WriteString(w, `{"tag_name":"v2.1.0","html_url":"https://github.com/wokealot/Silk/releases/tag/v2.1.0"}`)
	}))
	defer srv.Close()
	got, err := latestRelease(context.Background(), srv.URL)
	if err != nil || got.Tag != "v2.1.0" || got.URL == "" {
		t.Fatalf("got %+v %v", got, err)
	}
}
