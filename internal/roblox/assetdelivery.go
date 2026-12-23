package roblox

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
)

type Location struct {
	AssetID int64
	URL     string
	Error   string
	Code    int
}

func (c *Client) Locate(ctx context.Context, ids []int64, placeID int64) ([]Location, error) {
	if len(ids) > 50 {
		return nil, ErrTooMany
	}

	items := make([]map[string]any, len(ids))
	for i, id := range ids {
		items[i] = map[string]any{"assetId": id, "requestId": strconv.FormatInt(id, 10)}
	}
	payload, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}

	header := http.Header{}
	if placeID > 0 {
		header.Set("Roblox-Place-Id", strconv.FormatInt(placeID, 10))
	}

	b, err := c.Do(ctx, Request{
		Method:      "POST",
		URL:         c.Hosts.AssetDelivery + "/v2/assets/batch",
		ContentType: "application/json",
		Body:        func() (io.Reader, error) { return bytes.NewReader(payload), nil },
		Header:      header,
		Cookie:      true,
	})
	if err != nil {
		return nil, err
	}

	var resp []struct {
		RequestID string `json:"requestId"`
		Locations []struct {
			Location string `json:"location"`
		} `json:"locations"`
		Errors []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}

	byID := make(map[string]Location, len(resp))
	for _, r := range resp {
		var loc Location
		if len(r.Locations) > 0 {
			loc.URL = r.Locations[0].Location
		}
		if len(r.Errors) > 0 {
			loc.Error = r.Errors[0].Message
			loc.Code = r.Errors[0].Code
		}
		byID[r.RequestID] = loc
	}

	out := make([]Location, len(ids))
	for i, id := range ids {
		loc, ok := byID[strconv.FormatInt(id, 10)]
		if !ok {
			loc.Error = "missing from response"
		}
		loc.AssetID = id
		out[i] = loc
	}
	return out, nil
}

func (c *Client) Download(ctx context.Context, url string) ([]byte, error) {
	return c.Do(ctx, Request{Method: "GET", URL: url, Slow: true})
}
