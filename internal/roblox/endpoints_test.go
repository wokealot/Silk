package roblox

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestLocateMapsByRequestID(t *testing.T) {
	var placeHeader string
	var sent []map[string]any
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		placeHeader = r.Header.Get("Roblox-Place-Id")
		json.NewDecoder(r.Body).Decode(&sent)
		w.Write([]byte(`[
			{"requestId":"22","errors":[{"code":403,"message":"User is not authorized to access Asset."}]},
			{"requestId":"11","locations":[{"location":"https://cdn/11"}]}
		]`))
	})

	locs, err := c.Locate(context.Background(), []int64{11, 22}, 999)
	if err != nil {
		t.Fatal(err)
	}
	if placeHeader != "999" {
		t.Fatalf("place header %q", placeHeader)
	}
	if len(sent) != 2 || sent[0]["assetId"].(float64) != 11 || sent[0]["requestId"] != "11" {
		t.Fatalf("sent %v", sent)
	}
	if locs[0].AssetID != 11 || locs[0].URL != "https://cdn/11" || locs[0].Error != "" {
		t.Fatalf("loc0 %+v", locs[0])
	}
	if locs[1].AssetID != 22 || locs[1].URL != "" || locs[1].Error != "User is not authorized to access Asset." {
		t.Fatalf("loc1 %+v", locs[1])
	}
}

func TestLocateNoPlaceHeader(t *testing.T) {
	has := true
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, has = r.Header["Roblox-Place-Id"]
		w.Write([]byte(`[]`))
	})
	if _, err := c.Locate(context.Background(), []int64{1}, 0); err != nil {
		t.Fatal(err)
	}
	if has {
		t.Fatal("sent Roblox-Place-Id with placeID 0")
	}
}

func TestCreatorPlacesPaginates(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/groups/7/gamesV2" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("cursor") == "" {
			w.Write([]byte(`{"nextPageCursor":"p2","data":[{"rootPlace":{"id":1}},{"rootPlace":{"id":2}}]}`))
			return
		}
		w.Write([]byte(`{"nextPageCursor":null,"data":[{"rootPlace":{"id":3}}]}`))
	})
	ids, err := c.CreatorPlaces(context.Background(), "Group", 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[0] != 1 || ids[2] != 3 {
		t.Fatalf("got %v", ids)
	}
}

func TestAssetsInfoRejectsOver50(t *testing.T) {
	hits := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { hits++ })
	ids := make([]int64, 51)
	if _, err := c.AssetsInfo(context.Background(), ids); err == nil {
		t.Fatal("expected error")
	}
	if hits != 0 {
		t.Fatal("made a request")
	}
}

func TestAssetsInfoParses(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("assetIds") != "5,6" {
			t.Errorf("assetIds %q", r.URL.Query().Get("assetIds"))
		}
		w.Write([]byte(`{"data":[{"id":5,"name":"Slash","typeId":24,"creator":{"type":"User","targetId":9}}]}`))
	})
	info, err := c.AssetsInfo(context.Background(), []int64{5, 6})
	if err != nil {
		t.Fatal(err)
	}
	if len(info) != 1 || info[0] != (AssetInfo{ID: 5, Name: "Slash", TypeID: 24, CreatorType: "User", CreatorID: 9}) {
		t.Fatalf("got %+v", info)
	}
}
