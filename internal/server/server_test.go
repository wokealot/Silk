package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wokealot/Silk/internal/pipeline"
	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/store"
)

type fake struct {
	mu      sync.Mutex
	calls   int
	release chan struct{}
}

func (f *fake) hit() {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
}

func (f *fake) AssetsInfo(ctx context.Context, ids []int64) ([]roblox.AssetInfo, error) {
	f.hit()
	out := make([]roblox.AssetInfo, len(ids))
	for i, id := range ids {
		out[i] = roblox.AssetInfo{ID: id, Name: "A", TypeID: 24, CreatorType: "User", CreatorID: 3}
	}
	return out, nil
}

func (f *fake) Locate(ctx context.Context, ids []int64, place int64) ([]roblox.Location, error) {
	f.hit()
	out := make([]roblox.Location, len(ids))
	for i, id := range ids {
		out[i] = roblox.Location{AssetID: id, URL: "u"}
	}
	return out, nil
}

func (f *fake) CreatorPlaces(ctx context.Context, t string, id int64) ([]int64, error) {
	f.hit()
	return nil, nil
}

func (f *fake) Download(ctx context.Context, url string) ([]byte, error) {
	f.hit()
	return []byte("x"), nil
}

func (f *fake) CreateAsset(ctx context.Context, key string, r roblox.CreateRequest) (roblox.Operation, error) {
	f.hit()
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return roblox.Operation{}, ctx.Err()
		}
	}
	return roblox.Operation{Done: true, AssetID: 9000 + int64(len(r.Data))}, nil
}

func (f *fake) GetOperation(ctx context.Context, key, path string) (roblox.Operation, error) {
	return roblox.Operation{Done: true, AssetID: 1}, nil
}

func setup(t *testing.T, f pipeline.API, settings store.Settings) (*Server, *httptest.Server) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.SaveSettings(settings)
	s := New(st, f, "2.0.0", func() roblox.User { return roblox.User{ID: 77, Name: "woke"} })
	s.Limits = pipeline.Limits{Create: 60000, Poll: 60000, Locate: 60000, Info: 60000}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)
	return s, srv
}

func post(t *testing.T, srv *httptest.Server, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(srv.URL+"/runs", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func results(t *testing.T, srv *httptest.Server, id string, after int) map[string]any {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("%s/runs/%s/results?after=%d", srv.URL, id, after))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return out
}

func runBody(ids ...int64) map[string]any {
	return map[string]any{"assetType": "Animation", "ids": ids, "placeId": 5, "creatorId": 456, "isGroup": true, "placeIds": []int64{}, "pluginVersion": "2.0.0"}
}

func TestStartAndPollCursor(t *testing.T) {
	_, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	code, out := post(t, srv, runBody(11000000001, 12000000001))
	if code != 200 {
		t.Fatalf("code %d %v", code, out)
	}
	id := out["id"].(string)

	var first map[string]any
	deadline := time.Now().Add(3 * time.Second)
	for {
		first = results(t, srv, id, 0)
		if first["done"] == true {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never done: %v", first)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if first["total"].(float64) != 2 || first["handled"].(float64) != 2 {
		t.Fatalf("counts %v", first)
	}
	if len(first["pairs"].([]any)) != 2 || first["next"].(float64) != 2 {
		t.Fatalf("first %v", first)
	}
	again := results(t, srv, id, 0)
	if len(again["pairs"].([]any)) != 2 {
		t.Fatalf("same cursor changed: %v", again)
	}
	rest := results(t, srv, id, 2)
	if len(rest["pairs"].([]any)) != 0 {
		t.Fatalf("after cursor %v", rest)
	}
}

func TestBusy(t *testing.T) {
	f := &fake{release: make(chan struct{})}
	defer close(f.release)
	_, srv := setup(t, f, store.Settings{Cookie: "c", UserKey: "uk"})
	if code, _ := post(t, srv, runBody(10000000001)); code != 200 {
		t.Fatalf("first %d", code)
	}
	if code, _ := post(t, srv, runBody(20000000001)); code != 503 {
		t.Fatalf("second %d", code)
	}
}

func TestVersionMismatch(t *testing.T) {
	_, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	body := runBody(10000000001)
	body["pluginVersion"] = "1.7.2"
	if code, _ := post(t, srv, body); code != 409 {
		t.Fatalf("code %d", code)
	}
}

func TestGroupUsesUserKey(t *testing.T) {
	f := &fake{}
	_, srv := setup(t, f, store.Settings{Cookie: "c", UserKey: "uk"})
	code, out := post(t, srv, runBody(10000000001))
	if code != 200 {
		t.Fatalf("code %d %v", code, out)
	}
}

func TestNoKey(t *testing.T) {
	f := &fake{}
	_, srv := setup(t, f, store.Settings{Cookie: "c"})
	code, out := post(t, srv, runBody(10000000001))
	if code != 401 || out["reason"] != "add your API key in Silk settings" {
		t.Fatalf("code %d %v", code, out)
	}
	if f.calls != 0 {
		t.Fatalf("api called %d times", f.calls)
	}
}

func TestStatus(t *testing.T) {
	_, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	resp, err := http.Get(srv.URL + "/status")
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	if out["version"] != "2.0.0" || out["ready"] != true || out["user"].(map[string]any)["name"] != "woke" {
		t.Fatalf("status %v", out)
	}
}

func TestUnknownRun(t *testing.T) {
	_, srv := setup(t, &fake{}, store.Settings{})
	resp, _ := http.Get(srv.URL + "/runs/nope/results?after=0")
	if resp.StatusCode != 404 {
		t.Fatalf("code %d", resp.StatusCode)
	}
}

func TestPluginSeen(t *testing.T) {
	s, srv := setup(t, &fake{}, store.Settings{})
	if s.PluginSeen() {
		t.Fatal("seen before any request")
	}
	resp, _ := http.Get(srv.URL + "/status")
	resp.Body.Close()
	if !s.PluginSeen() {
		t.Fatal("not seen after /status")
	}
}

func TestCheckRoute(t *testing.T) {
	_, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	b, _ := json.Marshal(map[string]any{"assetType": "Animation", "ids": []int64{11000000005, 5}, "creatorId": 456, "isGroup": true})
	resp, err := http.Post(srv.URL+"/check", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Items []pipeline.CheckItem `json:"items"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 || len(out.Items) != 2 || out.Items[0].Status != "upload" || out.Items[1].Status != "notAsset" {
		t.Fatalf("code %d %+v", resp.StatusCode, out)
	}
}

func TestResultsIncludeFailedIDs(t *testing.T) {
	_, srv := setup(t, &failing{}, store.Settings{Cookie: "c", UserKey: "uk"})
	_, out := post(t, srv, runBody(11000000007))
	id := out["id"].(string)
	deadline := time.Now().Add(3 * time.Second)
	for {
		res := results(t, srv, id, 0)
		if res["done"] == true {
			if ids := res["failedIds"].([]any); len(ids) != 1 {
				t.Fatalf("res %v", res)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("never done")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type failing struct{ fake }

func (f *failing) CreateAsset(ctx context.Context, key string, r roblox.CreateRequest) (roblox.Operation, error) {
	return roblox.Operation{}, fmt.Errorf("boom")
}

func TestResumeStartsRunWithRemainingIDs(t *testing.T) {
	s, _ := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "k"})
	run, err := s.Resume(store.ActiveRun{ID: "old", AssetType: "Animation", CreatorType: "User", CreatorID: 77, UserID: 77, PlaceID: 5, Remaining: []int64{1000000001, 1000000002}})
	if err != nil {
		t.Fatal(err)
	}
	if s.Current() != run || len(run.Items()) != 2 {
		t.Fatalf("resumed run has %d items", len(run.Items()))
	}
	<-run.Done()
}

func TestResumeRefusesAnotherAccount(t *testing.T) {
	s, _ := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "k"})
	if _, err := s.Resume(store.ActiveRun{ID: "old", AssetType: "Animation", UserID: 999, Remaining: []int64{1000000001}}); err == nil {
		t.Fatal("resumed a run that belongs to another account")
	}
}

func TestCheckIncludesSoundQuota(t *testing.T) {
	s, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	s.Quota = func() (int, bool) { return 50, true }
	ask := func(kind string) map[string]any {
		b, _ := json.Marshal(map[string]any{"assetType": kind, "ids": []int64{11000000005}})
		resp, err := http.Post(srv.URL+"/check", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	if left, ok := ask("Sound")["quotaLeft"].(float64); !ok || left != 50 {
		t.Fatalf("sound check missing quotaLeft: %v", ask("Sound"))
	}
	if _, ok := ask("Animation")["quotaLeft"]; ok {
		t.Fatal("animation check shouldn't carry a sound quota")
	}
	s.Quota = func() (int, bool) { return 0, false }
	if _, ok := ask("Sound")["quotaLeft"]; ok {
		t.Fatal("unknown quota was sent as a number")
	}
}

func TestTargetsRoute(t *testing.T) {
	s, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	s.Groups = func(ctx context.Context, userID int64) ([]roblox.Group, error) {
		return []roblox.Group{{ID: 11, Name: "Studio A"}}, nil
	}
	resp, err := http.Get(srv.URL + "/targets")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		User   roblox.Group   `json:"user"`
		Groups []roblox.Group `json:"groups"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 || out.User.ID != 77 || out.User.Name != "woke" || len(out.Groups) != 1 || out.Groups[0].Name != "Studio A" {
		t.Fatalf("code %d %+v", resp.StatusCode, out)
	}
}

func TestRetryStartsRunWithFailedIDs(t *testing.T) {
	s, srv := setup(t, &failing{}, store.Settings{Cookie: "c", UserKey: "uk"})
	post(t, srv, runBody(11000000007))
	<-s.Current().Done()

	run, err := s.Retry()
	if err != nil {
		t.Fatal(err)
	}
	if s.Current() != run || len(run.Items()) != 1 || run.Items()[0].ID != 11000000007 {
		t.Fatalf("retry run %+v", run.Items())
	}
	<-run.Done()
}

func TestRetryNeedsFailures(t *testing.T) {
	s, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	if _, err := s.Retry(); err == nil {
		t.Fatal("retry with no run should fail")
	}
	post(t, srv, runBody(1000000001))
	<-s.Current().Done()
	if _, err := s.Retry(); err == nil {
		t.Fatal("retry with nothing failed should fail")
	}
}

func TestKnownOnlyAnswersFromMemory(t *testing.T) {
	s, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	s.st.SaveNotes(map[int64]store.AssetNote{
		11000000001: {Name: "a", TypeID: 24},
		11000000002: {Name: "s", TypeID: 3},
		11000000003: {Missing: true},
		11000000004: {Name: "model", TypeID: 10},
	})
	b, _ := json.Marshal(map[string]any{"ids": []int64{11000000001, 11000000002, 11000000003, 11000000004, 11000000005}})
	resp, err := http.Post(srv.URL+"/known", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Kinds map[string]string `json:"kinds"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	want := map[string]string{"11000000001": "Animation", "11000000002": "Sound", "11000000003": "none", "11000000004": "none"}
	if resp.StatusCode != 200 || len(out.Kinds) != len(want) {
		t.Fatalf("code %d got %+v", resp.StatusCode, out.Kinds)
	}
	for id, kind := range want {
		if out.Kinds[id] != kind {
			t.Fatalf("%s: got %q want %q", id, out.Kinds[id], kind)
		}
	}
}

func TestCancelRoute(t *testing.T) {
	f := &fake{release: make(chan struct{})}
	_, srv := setup(t, f, store.Settings{Cookie: "c", UserKey: "uk"})
	code, out := post(t, srv, runBody(11000000001, 12000000001))
	if code != 200 {
		t.Fatalf("code %d %v", code, out)
	}
	id := out["id"].(string)

	resp, err := http.Post(srv.URL+"/runs/"+id+"/cancel", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("cancel answered %d", resp.StatusCode)
	}
	close(f.release)

	deadline := time.Now().Add(3 * time.Second)
	for {
		got := results(t, srv, id, 0)
		if got["done"] == true {
			if got["state"] != "Cancelled" {
				t.Fatalf("state %v", got["state"])
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("never done: %v", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestHistoryRoutes(t *testing.T) {
	s, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	now := time.Now()
	s.st.SaveRun(store.RunRecord{ID: "a", AssetType: "Animation", PlaceID: 5, Started: now.Add(-time.Hour), Ended: now.Add(-time.Hour), Pairs: []store.Pair{{OldID: 1, NewID: 2}}})
	s.st.SaveRun(store.RunRecord{ID: "b", AssetType: "Sound", PlaceID: 6, Started: now, Ended: now, Pairs: []store.Pair{{OldID: 3, NewID: 4}}})
	s.st.SaveRun(store.RunRecord{ID: "c", AssetType: "Mesh", PlaceID: 5, Started: now, Ended: now})

	var list struct {
		Runs []struct {
			ID        string `json:"id"`
			AssetType string `json:"assetType"`
			Count     int    `json:"count"`
		} `json:"runs"`
	}
	resp, err := http.Get(srv.URL + "/history?placeId=5")
	if err != nil {
		t.Fatal(err)
	}
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list.Runs) != 1 || list.Runs[0].ID != "a" || list.Runs[0].Count != 1 {
		t.Fatalf("runs %+v", list.Runs)
	}

	var one struct {
		AssetType string       `json:"assetType"`
		Pairs     []store.Pair `json:"pairs"`
	}
	resp, err = http.Get(srv.URL + "/history/a")
	if err != nil {
		t.Fatal(err)
	}
	json.NewDecoder(resp.Body).Decode(&one)
	resp.Body.Close()
	if one.AssetType != "Animation" || len(one.Pairs) != 1 || one.Pairs[0].NewID != 2 {
		t.Fatalf("run %+v", one)
	}
}

func TestStatusSendsAccent(t *testing.T) {
	s, srv := setup(t, &fake{}, store.Settings{Cookie: "c", UserKey: "uk"})
	s.Accent = func() string { return "blue" }
	resp, err := http.Get(srv.URL + "/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Accent string `json:"accent"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if out.Accent != "blue" {
		t.Fatalf("accent %q", out.Accent)
	}
}

type stuckFake struct {
	fake
	asked chan struct{}
}

func (f *stuckFake) Locate(ctx context.Context, ids []int64, place int64) ([]roblox.Location, error) {
	select {
	case f.asked <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCancelStopsOnlyItsOwnCheck(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.SaveSettings(store.Settings{Cookie: "c", UserKey: "uk"})
	f := &stuckFake{asked: make(chan struct{}, 1)}
	s := New(st, f, "2.0.0", func() roblox.User { return roblox.User{ID: 77, Name: "woke"} })
	s.Limits = pipeline.Limits{Create: 60000, Poll: 60000, Locate: 60000, Info: 60000}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.Close)

	code := make(chan int, 1)
	go func() {
		resp, err := http.Post(srv.URL+"/check", "application/json", strings.NewReader(`{"assetType":"Animation","ids":[11000000005],"checkId":"mine"}`))
		if err != nil {
			code <- 0
			return
		}
		resp.Body.Close()
		code <- resp.StatusCode
	}()
	<-f.asked

	stop := func(id string) {
		resp, err := http.Post(srv.URL+"/check/cancel", "application/json", strings.NewReader(`{"checkId":"`+id+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	stop("someone else")
	select {
	case got := <-code:
		t.Fatalf("another check's cancel stopped this one (%d)", got)
	case <-time.After(100 * time.Millisecond):
	}
	stop("mine")
	select {
	case got := <-code:
		if got != http.StatusConflict {
			t.Fatalf("got %d", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel didn't stop the check")
	}
}
