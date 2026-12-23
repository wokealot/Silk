package roblox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

var (
	ErrModerated = errors.New("name or description was moderated")
	ErrQuota     = errors.New("upload quota reached")
)

type CreateRequest struct {
	AssetType   string
	Name        string
	Description string
	ContentType string
	UserID      int64
	GroupID     int64
	Data        []byte
}

type Operation struct {
	Path    string
	Done    bool
	AssetID int64
	Error   string
}

func classify(msg string) error {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "moderat"), strings.Contains(m, "inappropriate"):
		return fmt.Errorf("%w: %s", ErrModerated, msg)
	case strings.Contains(m, "quota"):
		return fmt.Errorf("%w: %s", ErrQuota, msg)
	}
	return errors.New(msg)
}

func wrapStatus(err error) error {
	var se *StatusError
	if errors.As(err, &se) && se.Message != "" {
		if c := classify(se.Message); errors.Is(c, ErrModerated) || errors.Is(c, ErrQuota) {
			return c
		}
	}
	return err
}

func multipartBody(r CreateRequest) (string, []byte, error) {
	creator := map[string]string{}
	if r.GroupID > 0 {
		creator["groupId"] = strconv.FormatInt(r.GroupID, 10)
	} else {
		creator["userId"] = strconv.FormatInt(r.UserID, 10)
	}
	meta, err := json.Marshal(map[string]any{
		"assetType":       r.AssetType,
		"displayName":     r.Name,
		"description":     r.Description,
		"creationContext": map[string]any{"creator": creator},
	})
	if err != nil {
		return "", nil, err
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("request", string(meta)); err != nil {
		return "", nil, err
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="fileContent"; filename="asset"`)
	h.Set("Content-Type", r.ContentType)
	part, err := w.CreatePart(h)
	if err != nil {
		return "", nil, err
	}
	if _, err := part.Write(r.Data); err != nil {
		return "", nil, err
	}
	if err := w.Close(); err != nil {
		return "", nil, err
	}
	return w.FormDataContentType(), buf.Bytes(), nil
}

type rawOperation struct {
	Path  string `json:"path"`
	Done  bool   `json:"done"`
	Error *struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Response *struct {
		AssetID string `json:"assetId"`
		Path    string `json:"path"`
	} `json:"response"`
}

func parseOperation(b []byte) (Operation, error) {
	var raw rawOperation
	if err := json.Unmarshal(b, &raw); err != nil {
		return Operation{}, err
	}

	op := Operation{Path: raw.Path, Done: raw.Done}
	if raw.Error != nil {
		op.Error = raw.Error.Message
		return op, classify(raw.Error.Message)
	}
	if raw.Done && raw.Response != nil {
		id := raw.Response.AssetID
		if id == "" {
			id = raw.Response.Path[strings.LastIndex(raw.Response.Path, "/")+1:]
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return op, fmt.Errorf("bad asset id %q in operation", id)
		}
		op.AssetID = n
	}
	return op, nil
}

func (c *Client) CreateAsset(ctx context.Context, key string, r CreateRequest) (Operation, error) {
	contentType, payload, err := multipartBody(r)
	if err != nil {
		return Operation{}, err
	}

	b, err := c.Do(ctx, Request{
		Method:      "POST",
		URL:         c.Hosts.APIs + "/assets/v1/assets",
		ContentType: contentType,
		Body:        func() (io.Reader, error) { return bytes.NewReader(payload), nil },
		APIKey:      key,
		Slow:        true,
	})
	if err != nil {
		return Operation{}, wrapStatus(err)
	}
	return parseOperation(b)
}

func (c *Client) GetOperation(ctx context.Context, key, path string) (Operation, error) {
	b, err := c.Do(ctx, Request{Method: "GET", URL: c.Hosts.APIs + "/assets/v1/" + strings.TrimPrefix(path, "/"), APIKey: key})
	if err != nil {
		return Operation{}, wrapStatus(err)
	}
	return parseOperation(b)
}

type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	*f = flexInt(n)
	return err
}

type Quota struct {
	Used, Limit int
	ResetAt     time.Time
}

func (c *Client) AudioQuota(ctx context.Context, key string, userID int64) (Quota, error) {
	b, err := c.Do(ctx, Request{Method: "GET", URL: fmt.Sprintf("%s/cloud/v2/users/%d/asset-quotas", c.Hosts.APIs, userID), APIKey: key})
	if err != nil {
		return Quota{}, err
	}

	var resp struct {
		AssetQuotas []struct {
			QuotaType      string    `json:"quotaType"`
			AssetType      string    `json:"assetType"`
			Usage          flexInt   `json:"usage"`
			Capacity       flexInt   `json:"capacity"`
			UsageResetTime time.Time `json:"usageResetTime"`
		} `json:"assetQuotas"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return Quota{}, err
	}
	for _, q := range resp.AssetQuotas {
		if strings.EqualFold(q.AssetType, "AUDIO") && strings.EqualFold(strings.ReplaceAll(q.QuotaType, "_", ""), "RATELIMITUPLOAD") {
			return Quota{Used: int(q.Usage), Limit: int(q.Capacity), ResetAt: q.UsageResetTime}, nil
		}
	}
	return Quota{}, nil
}
