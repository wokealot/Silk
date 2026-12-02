package roblox

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testCookie = CookieWarning + "abc"

func testClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New(Hosts{Users: srv.URL, Develop: srv.URL, AssetDelivery: srv.URL, Games: srv.URL, APIs: srv.URL, Thumbnails: srv.URL, Economy: srv.URL, Groups: srv.URL})
	c.cookie = testCookie
	return c
}

func body(s string) func() (io.Reader, error) {
	return func() (io.Reader, error) { return strings.NewReader(s), nil }
}

func TestDoRebuildsBodyOnCSRFRetry(t *testing.T) {
	var bodies []string
	var tokens []string
	var cookieCounts []int
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		tokens = append(tokens, r.Header.Get("x-csrf-token"))
		n := 0
		for _, ck := range r.Cookies() {
			if ck.Name == ".ROBLOSECURITY" {
				n++
			}
		}
		cookieCounts = append(cookieCounts, n)
		if len(bodies) == 1 {
			w.Header().Set("x-csrf-token", "T")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte("ok"))
	})

	out, err := c.Do(context.Background(), Request{Method: "POST", URL: c.Hosts.Users + "/x", Body: body("payload"), Cookie: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "ok" {
		t.Fatalf("got %q", out)
	}
	if len(bodies) != 2 || bodies[0] != "payload" || bodies[1] != "payload" {
		t.Fatalf("bodies %q", bodies)
	}
	if tokens[1] != "T" {
		t.Fatalf("csrf not sent on retry: %q", tokens)
	}
	if cookieCounts[0] != 1 || cookieCounts[1] != 1 {
		t.Fatalf("cookie counts %v", cookieCounts)
	}
}

func TestDoRateLimit(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	_, err := c.Do(context.Background(), Request{Method: "GET", URL: c.Hosts.APIs + "/x"})
	var rl *RateLimitError
	if !errors.As(err, &rl) || rl.RetryAfter != 7*time.Second {
		t.Fatalf("got %v", err)
	}
}

func TestDo401(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err := c.Do(context.Background(), Request{Method: "GET", URL: c.Hosts.APIs + "/x", APIKey: "k"})
	if !errors.Is(err, ErrAPIKeyInvalid) {
		t.Fatalf("api key: %v", err)
	}
	_, err = c.Do(context.Background(), Request{Method: "GET", URL: c.Hosts.APIs + "/x", Cookie: true})
	if !errors.Is(err, ErrCookieInvalid) {
		t.Fatalf("cookie: %v", err)
	}
}

func TestStatusErrorMessage(t *testing.T) {
	resp := `{"errors":[{"message":"bad"}]}`
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(resp))
	})
	_, err := c.Do(context.Background(), Request{Method: "GET", URL: c.Hosts.APIs + "/x"})
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 400 || se.Message != "bad" {
		t.Fatalf("got %v", err)
	}
	resp = `{"message":"bad2"}`
	_, err = c.Do(context.Background(), Request{Method: "GET", URL: c.Hosts.APIs + "/x"})
	if !errors.As(err, &se) || se.Message != "bad2" {
		t.Fatalf("got %v", err)
	}
}

func TestSetCookieNeedsWarning(t *testing.T) {
	hits := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { hits++ })
	if _, err := c.SetCookie(context.Background(), "abc"); err == nil {
		t.Fatal("expected error")
	}
	if hits != 0 {
		t.Fatalf("made %d requests", hits)
	}
}

func TestSetCookieAuthenticates(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/users/authenticated" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"id":5,"name":"wokealot","displayName":"woke"}`))
	})
	u, err := c.SetCookie(context.Background(), " "+CookieWarning+"zzz ")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != 5 || u.Name != "wokealot" || c.User().ID != 5 {
		t.Fatalf("got %+v", u)
	}
}

func TestAvatar(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/users/avatar-headshot" || r.URL.Query().Get("userIds") != "42" {
			t.Errorf("bad request %s", r.URL)
		}
		io.WriteString(w, `{"data":[{"targetId":42,"state":"Completed","imageUrl":"https://tr.rbxcdn.com/x.png"}]}`)
	})
	got, err := c.Avatar(context.Background(), 42)
	if err != nil || got != "https://tr.rbxcdn.com/x.png" {
		t.Fatalf("got %q %v", got, err)
	}
}
