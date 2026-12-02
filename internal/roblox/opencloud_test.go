package roblox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestCreateAssetMultipart(t *testing.T) {
	var req map[string]any
	var file []byte
	var key string
	var hadCookie bool
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("x-api-key")
		_, err := r.Cookie(".ROBLOSECURITY")
		hadCookie = err == nil
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		json.Unmarshal([]byte(r.FormValue("request")), &req)
		f, _, _ := r.FormFile("fileContent")
		file, _ = io.ReadAll(f)
		w.Write([]byte(`{"path":"operations/abc","done":false}`))
	})

	op, err := c.CreateAsset(context.Background(), "KEY", CreateRequest{AssetType: "Animation", Name: "Slash", ContentType: "model/x-rbxm", GroupID: 42, Data: []byte("rbx")})
	if err != nil {
		t.Fatal(err)
	}
	if op.Path != "operations/abc" || op.Done {
		t.Fatalf("op %+v", op)
	}
	if key != "KEY" || hadCookie {
		t.Fatalf("key %q cookie %v", key, hadCookie)
	}
	creator := req["creationContext"].(map[string]any)["creator"].(map[string]any)
	if req["assetType"] != "Animation" || req["displayName"] != "Slash" || creator["groupId"] != "42" {
		t.Fatalf("request %v", req)
	}
	if _, ok := creator["userId"]; ok {
		t.Fatal("sent userId for group")
	}
	if string(file) != "rbx" {
		t.Fatalf("file %q", file)
	}
}

func TestCreateAssetUser(t *testing.T) {
	var req map[string]any
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		r.ParseMultipartForm(1 << 20)
		json.Unmarshal([]byte(r.FormValue("request")), &req)
		w.Write([]byte(`{"path":"operations/x"}`))
	})
	if _, err := c.CreateAsset(context.Background(), "K", CreateRequest{AssetType: "Audio", Name: "A", ContentType: "audio/ogg", UserID: 9, Data: []byte("a")}); err != nil {
		t.Fatal(err)
	}
	creator := req["creationContext"].(map[string]any)["creator"].(map[string]any)
	if creator["userId"] != "9" {
		t.Fatalf("creator %v", creator)
	}
}

func TestOperationDoneAssetID(t *testing.T) {
	resp := `{"path":"operations/abc","done":true,"response":{"assetId":"123"}}`
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/assets/v1/operations/abc" {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Write([]byte(resp))
	})
	op, err := c.GetOperation(context.Background(), "K", "operations/abc")
	if err != nil || !op.Done || op.AssetID != 123 {
		t.Fatalf("op %+v err %v", op, err)
	}
	resp = `{"path":"operations/abc","done":true,"response":{"path":"assets/456"}}`
	op, _ = c.GetOperation(context.Background(), "K", "operations/abc")
	if op.AssetID != 456 {
		t.Fatalf("op %+v", op)
	}
}

func TestOperationErrorStringCode(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"path":"operations/abc","done":true,"error":{"code":"INVALID_ARGUMENT","message":"Asset name is moderated"}}`))
	})
	op, err := c.GetOperation(context.Background(), "K", "operations/abc")
	if !errors.Is(err, ErrModerated) {
		t.Fatalf("err %v op %+v", err, op)
	}
}

func TestCreateModerated(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"message":"Asset name is moderated"}`))
	})
	_, err := c.CreateAsset(context.Background(), "K", CreateRequest{AssetType: "Animation", Name: "bad", ContentType: "model/x-rbxm", UserID: 1, Data: []byte("x")})
	if !errors.Is(err, ErrModerated) {
		t.Fatalf("got %v", err)
	}
}

func TestCreateQuota(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"message":"You have exceeded your monthly upload quota"}`))
	})
	_, err := c.CreateAsset(context.Background(), "K", CreateRequest{AssetType: "Audio", Name: "a", ContentType: "audio/ogg", UserID: 1, Data: []byte("x")})
	if !errors.Is(err, ErrQuota) {
		t.Fatalf("got %v", err)
	}
}

func TestAudioQuotaReadsUploadQuota(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cloud/v2/users/9/asset-quotas" {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Write([]byte(`{"assetQuotas":[
			{"quotaType":"RATE_LIMIT_UPLOAD","assetType":"DECAL","usage":1,"capacity":5},
			{"quotaType":"RATE_LIMIT_CREATOR_STORE_DISTRIBUTE","assetType":"AUDIO","usage":1,"capacity":10},
			{"quotaType":"RATE_LIMIT_UPLOAD","assetType":"AUDIO","usage":"1240","capacity":"2000","period":"MONTH","usageResetTime":"2026-12-18T00:00:00Z"}
		]}`))
	})
	q, err := c.AudioQuota(context.Background(), "K", 9)
	if err != nil || q.Used != 1240 || q.Limit != 2000 || !q.ResetAt.Equal(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("%+v %v", q, err)
	}
}
