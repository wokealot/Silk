package roblox

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

type AssetInfo struct {
	ID          int64
	Name        string
	TypeID      int32
	CreatorType string
	CreatorID   int64
}

var ErrTooMany = errors.New("at most 50 ids per request")

func joinIDs(ids []int64) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(s, ",")
}

func (c *Client) AssetsInfo(ctx context.Context, ids []int64) ([]AssetInfo, error) {
	if len(ids) > 50 {
		return nil, ErrTooMany
	}

	b, err := c.Do(ctx, Request{Method: "GET", URL: c.Hosts.Develop + "/v1/assets?assetIds=" + joinIDs(ids), Cookie: true})
	if err != nil {
		return nil, err
	}

	var resp struct {
		Data []struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			TypeID  int32  `json:"typeId"`
			Creator struct {
				Type     string `json:"type"`
				TargetID int64  `json:"targetId"`
			} `json:"creator"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}

	out := make([]AssetInfo, len(resp.Data))
	for i, d := range resp.Data {
		out[i] = AssetInfo{ID: d.ID, Name: d.Name, TypeID: d.TypeID, CreatorType: d.Creator.Type, CreatorID: d.Creator.TargetID}
	}
	return out, nil
}
