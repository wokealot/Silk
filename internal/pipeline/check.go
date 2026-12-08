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

func KindOf(typeID int32) string {
	for kind, spec := range assetTypes {
		if slices.Contains(spec.TypeIDs, typeID) {
			return kind
		}
	}
	return "none"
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

func existing(ctx context.Context, api API, ids []int64) []int64 {
	if err := locateBucket.Wait(ctx); err != nil {
		return ids
	}
	locs, err := api.Locate(ctx, ids, 0)
	if err != nil || len(locs) != len(ids) {
		return ids
	}

	var real []int64
	for _, loc := range locs {
		if loc.Code != 404 {
			real = append(real, loc.AssetID)
		}
	}
	return real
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

	label := func(c *CheckItem, n store.AssetNote) {
		if n.Missing {
			c.Status = "notAsset"
			return
		}
		c.Name = n.Name
		_, cached := st.MapGet(c.ID, target)
		switch {
		case !slices.Contains(spec.TypeIDs, n.TypeID):
			c.Status = "wrongType"
		case fmt.Sprintf("%s:%d", n.CreatorType, n.CreatorID) == target || n.CreatorID == 1:
			c.Status = "yours"
		case cached:
			c.Status = "reuploaded"
		default:
			c.Status = "upload"
		}
	}

	unknown := lookup[:0:0]
	for _, id := range lookup {
		if n, ok := st.Note(id); ok {
			label(&out[index[id]], n)
			continue
		}
		unknown = append(unknown, id)
	}
	lookup = unknown
	learned := map[int64]store.AssetNote{}

	for start := 0; start < len(lookup); start += 50 {
		chunk := lookup[start:min(start+50, len(lookup))]
		real := existing(ctx, api, chunk)
		infos, _, err := checkInfo(ctx, api, real)
		if err != nil {
			st.SaveNotes(learned)
			return nil, err
		}
		for _, in := range infos {
			n := store.AssetNote{Name: in.Name, TypeID: in.TypeID, CreatorType: in.CreatorType, CreatorID: in.CreatorID}
			learned[in.ID] = n
			label(&out[index[in.ID]], n)
		}
		for _, id := range chunk {
			if out[index[id]].Status == "" {
				learned[id] = store.AssetNote{Missing: true}
				out[index[id]].Status = "notAsset"
			}
		}
	}
	st.SaveNotes(learned)
	forgetDead(ctx, api, st, target, out)
	return out, nil
}

func forgetDead(ctx context.Context, api API, st *store.Store, target string, items []CheckItem) {
	olds := map[int64]int{}
	var news []int64
	for i, c := range items {
		if c.Status != "reuploaded" {
			continue
		}
		if id, ok := st.MapGet(c.ID, target); ok {
			olds[id] = i
			news = append(news, id)
		}
	}

	for start := 0; start < len(news); start += 50 {
		chunk := news[start:min(start+50, len(news))]
		alive := map[int64]bool{}
		for _, id := range existing(ctx, api, chunk) {
			alive[id] = true
		}
		for _, id := range chunk {
			if !alive[id] {
				st.MapDelete(items[olds[id]].ID, target)
				items[olds[id]].Status = "upload"
			}
		}
	}
}
