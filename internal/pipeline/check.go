package pipeline

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/store"
)

type CheckItem struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func checkInfo(ctx context.Context, api API, ids []int64) ([]roblox.AssetInfo, []int64, error) {
	for tries := 0; ; tries++ {
		if err := infoBucket.Wait(ctx); err != nil {
			return nil, nil, err
		}
		infos, err := api.AssetsInfo(ctx, ids)
		var rl *roblox.RateLimitError
		switch {
		case err == nil:
			return infos, nil, nil
		case errors.As(err, &rl) && tries < 5:
			infoBucket.Pause(rl.RetryAfter)
			continue
		case !invalidIDs(err):
			return nil, nil, err
		case len(ids) == 1:
			return nil, ids, nil
		}

		half := len(ids) / 2
		left, badLeft, err := checkInfo(ctx, api, ids[:half])
		if err != nil {
			return nil, nil, err
		}
		right, badRight, err := checkInfo(ctx, api, ids[half:])
		if err != nil {
			return nil, nil, err
		}
		return append(left, right...), append(badLeft, badRight...), nil
	}
}

func Check(ctx context.Context, api API, st *store.Store, cfg Config) ([]CheckItem, error) {
	spec, ok := assetTypes[cfg.AssetType]
	if !ok {
		return nil, fmt.Errorf("unsupported asset type %s", cfg.AssetType)
	}
	bucketsFor(cfg.Key, cfg.Limits)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	target := fmt.Sprintf("%s:%d", cfg.CreatorType, cfg.CreatorID)
	seen := map[int64]bool{}
	var out []CheckItem
	var lookup []int64
	index := map[int64]int{}

	for _, id := range cfg.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		index[id] = len(out)
		out = append(out, CheckItem{ID: id, Name: fmt.Sprint(id)})
		if id < 1000000 {
			out[len(out)-1].Status = "notAsset"
			continue
		}
		lookup = append(lookup, id)
	}

	for start := 0; start < len(lookup); start += 50 {
		chunk := lookup[start:min(start+50, len(lookup))]
		infos, bad, err := checkInfo(ctx, api, chunk)
		if err != nil {
			return nil, err
		}
		for _, id := range bad {
			out[index[id]].Status = "notAsset"
		}
		for _, in := range infos {
			c := &out[index[in.ID]]
			c.Name = in.Name
			_, cached := st.MapGet(in.ID, target)
			switch {
			case !slices.Contains(spec.TypeIDs, in.TypeID):
				c.Status = "wrongType"
			case fmt.Sprintf("%s:%d", in.CreatorType, in.CreatorID) == target || in.CreatorID == 1:
				c.Status = "yours"
			case cached:
				c.Status = "reuploaded"
			default:
				c.Status = "upload"
			}
		}
		for _, id := range chunk {
			if out[index[id]].Status == "" {
				out[index[id]].Status = "notAsset"
			}
		}
	}
	return out, nil
}
