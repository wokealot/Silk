package roblox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

func (c *Client) CreatorPlaces(ctx context.Context, creatorType string, creatorID int64) ([]int64, error) {
	base := fmt.Sprintf("%s/v2/users/%d/games?limit=50", c.Hosts.Games, creatorID)
	if creatorType == "Group" {
		base = fmt.Sprintf("%s/v2/groups/%d/gamesV2?limit=100", c.Hosts.Games, creatorID)
	}

	var ids []int64
	cursor := ""
	for page := 0; page < 20; page++ {
		u := base
		if cursor != "" {
			u += "&cursor=" + url.QueryEscape(cursor)
		}

		b, err := c.Do(ctx, Request{Method: "GET", URL: u, Cookie: true})
		if err != nil {
			return ids, err
		}

		var resp struct {
			NextPageCursor *string `json:"nextPageCursor"`
			Data           []struct {
				RootPlace struct {
					ID int64 `json:"id"`
				} `json:"rootPlace"`
			} `json:"data"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return ids, err
		}
		for _, d := range resp.Data {
			ids = append(ids, d.RootPlace.ID)
		}

		if resp.NextPageCursor == nil || *resp.NextPageCursor == "" {
			break
		}
		cursor = *resp.NextPageCursor
	}
	return ids, nil
}

func (c *Client) Avatar(ctx context.Context, userID int64) (string, error) {
	u := fmt.Sprintf("%s/v1/users/avatar-headshot?userIds=%d&size=150x150&format=Png&isCircular=false", c.Hosts.Thumbnails, userID)
	b, err := c.Do(ctx, Request{Method: "GET", URL: u})
	if err != nil {
		return "", err
	}
	var resp struct {
		Data []struct {
			ImageURL string `json:"imageUrl"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return "", err
	}
	if len(resp.Data) == 0 {
		return "", nil
	}
	return resp.Data[0].ImageURL, nil
}

type Group struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (c *Client) UserGroups(ctx context.Context, userID int64) ([]Group, error) {
	b, err := c.Do(ctx, Request{Method: "GET", URL: fmt.Sprintf("%s/v2/users/%d/groups/roles", c.Hosts.Groups, userID)})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data []struct {
			Group Group `json:"group"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	groups := make([]Group, 0, len(resp.Data))
	for _, d := range resp.Data {
		groups = append(groups, d.Group)
	}
	return groups, nil
}
