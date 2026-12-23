package roblox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const CookieWarning = "_|WARNING:-DO-NOT-SHARE-THIS.--Sharing-this-will-allow-someone-to-log-in-as-you-and-to-steal-your-ROBUX-and-items.|_"

var (
	ErrCookieInvalid = errors.New("cookie is invalid or expired")
	ErrAPIKeyInvalid = errors.New("API key is invalid, expired, or missing a permission")
	ErrNoWarning     = errors.New("paste the whole cookie, including the _|WARNING part")
)

type Hosts struct {
	Users, Develop, AssetDelivery, Games, APIs, Thumbnails, Economy, Groups string
}

func DefaultHosts() Hosts {
	return Hosts{
		Users:         "https://users.roblox.com",
		Develop:       "https://develop.roblox.com",
		AssetDelivery: "https://assetdelivery.roblox.com",
		Games:         "https://games.roblox.com",
		APIs:          "https://apis.roblox.com",
		Thumbnails:    "https://thumbnails.roblox.com",
		Economy:       "https://economy.roblox.com",
		Groups:        "https://groups.roblox.com",
	}
}

type User struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

type Request struct {
	Method      string
	URL         string
	ContentType string
	Body        func() (io.Reader, error)
	Header      http.Header
	APIKey      string
	Cookie      bool
	Slow        bool
}

const (
	quickLimit = 30 * time.Second
	slowLimit  = 100 * time.Second
)

type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("HTTP %d", e.Code)
	}
	return fmt.Sprintf("HTTP %d: %s", e.Code, e.Message)
}

type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limited, retry in %s", e.RetryAfter)
}

type Client struct {
	HTTP  *http.Client
	Hosts Hosts

	mu     sync.RWMutex
	cookie string
	csrf   string
	user   User
}

func New(h Hosts) *Client {
	return &Client{HTTP: &http.Client{}, Hosts: h}
}

func (c *Client) User() User {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.user
}

func (c *Client) Cookie() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cookie
}

func (c *Client) SetCookie(ctx context.Context, cookie string) (User, error) {
	cookie = strings.TrimSpace(cookie)
	if !strings.HasPrefix(cookie, CookieWarning) {
		return User{}, ErrNoWarning
	}

	u, err := c.Authenticated(ctx, cookie)
	if err != nil {
		return User{}, err
	}

	c.Use(cookie, u)
	return u, nil
}

func (c *Client) Use(cookie string, u User) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cookie, c.user = strings.TrimSpace(cookie), u
}

func (c *Client) Authenticated(ctx context.Context, cookie string) (User, error) {
	b, err := c.do(ctx, Request{Method: "GET", URL: c.Hosts.Users + "/v1/users/authenticated", Cookie: true}, cookie)
	if err != nil {
		return User{}, err
	}
	var u User
	if err := json.Unmarshal(b, &u); err != nil {
		return User{}, err
	}
	return u, nil
}

func (c *Client) Do(ctx context.Context, r Request) ([]byte, error) {
	return c.do(ctx, r, c.Cookie())
}

func (c *Client) do(ctx context.Context, r Request, cookie string) ([]byte, error) {
	limit := quickLimit
	if r.Slow {
		limit = slowLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	for attempt := 0; ; attempt++ {
		req, err := c.build(ctx, r, cookie)
		if err != nil {
			return nil, err
		}

		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}

		if resp.StatusCode == http.StatusForbidden && attempt == 0 {
			if token := resp.Header.Get("x-csrf-token"); token != "" {
				c.mu.Lock()
				c.csrf = token
				c.mu.Unlock()
				continue
			}
		}
		return b, statusErr(resp, b, r)
	}
}

func (c *Client) build(ctx context.Context, r Request, cookie string) (*http.Request, error) {
	var body io.Reader = http.NoBody
	if r.Body != nil {
		b, err := r.Body()
		if err != nil {
			return nil, err
		}
		body = b
	}

	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, body)
	if err != nil {
		return nil, err
	}
	for k, v := range r.Header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", "RobloxStudio/WinInet")
	if r.ContentType != "" {
		req.Header.Set("Content-Type", r.ContentType)
	}
	if r.APIKey != "" {
		req.Header.Set("x-api-key", r.APIKey)
	}
	if r.Cookie && cookie != "" {
		req.AddCookie(&http.Cookie{Name: ".ROBLOSECURITY", Value: cookie})
	}
	c.mu.RLock()
	if c.csrf != "" && r.Method != "GET" {
		req.Header.Set("x-csrf-token", c.csrf)
	}
	c.mu.RUnlock()
	return req, nil
}

func statusErr(resp *http.Response, b []byte, r Request) error {
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusTooManyRequests:
		return &RateLimitError{RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
	case resp.StatusCode == http.StatusUnauthorized && r.APIKey != "":
		return ErrAPIKeyInvalid
	case resp.StatusCode == http.StatusUnauthorized && r.Cookie:
		return ErrCookieInvalid
	}
	return &StatusError{Code: resp.StatusCode, Message: errorMessage(b)}
}

func errorMessage(b []byte) string {
	var e struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(bytes.TrimSpace(b), &e) != nil {
		return ""
	}
	if len(e.Errors) > 0 && e.Errors[0].Message != "" {
		return e.Errors[0].Message
	}
	return e.Message
}

func retryAfter(v string) time.Duration {
	d := 2 * time.Second
	if s, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
		d = time.Duration(s) * time.Second
	} else if t, err := http.ParseTime(v); err == nil {
		d = time.Until(t)
	}
	return min(max(d, time.Second), 2*time.Minute)
}
