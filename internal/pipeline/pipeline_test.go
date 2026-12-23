package pipeline

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/store"
)

type fakeAPI struct {
	mu        sync.Mutex
	info      map[int64]roblox.AssetInfo
	places    []int64
	locate    func(ids []int64, place int64) ([]roblox.Location, error)
	create    func(r roblox.CreateRequest) (roblox.Operation, error)
	getOp     func(path string) (roblox.Operation, error)
	locates   [][]int64
	creates   []roblox.CreateRequest
	nextAsset int64
	files     map[string][]byte
}

func newFake() *fakeAPI {
	f := &fakeAPI{info: map[int64]roblox.AssetInfo{}, nextAsset: 1000}
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		out := make([]roblox.Location, len(ids))
		for i, id := range ids {
			out[i] = roblox.Location{AssetID: id, URL: "https://cdn/x"}
		}
		return out, nil
	}
	f.create = func(r roblox.CreateRequest) (roblox.Operation, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.nextAsset++
		return roblox.Operation{Path: "operations/op", Done: true, AssetID: f.nextAsset}, nil
	}
	f.getOp = func(path string) (roblox.Operation, error) { return roblox.Operation{Done: true, AssetID: 1}, nil }
	return f
}

func (f *fakeAPI) anim(ids ...int64) {
	for _, id := range ids {
		f.info[id] = roblox.AssetInfo{ID: id, Name: "Anim", TypeID: 24, CreatorType: "User", CreatorID: 77}
	}
}

func (f *fakeAPI) AssetsInfo(ctx context.Context, ids []int64) ([]roblox.AssetInfo, error) {
	var out []roblox.AssetInfo
	for _, id := range ids {
		if i, ok := f.info[id]; ok {
			out = append(out, i)
		}
	}
	return out, nil
}

func (f *fakeAPI) Locate(ctx context.Context, ids []int64, place int64) ([]roblox.Location, error) {
	f.mu.Lock()
	f.locates = append(f.locates, append([]int64(nil), ids...))
	f.mu.Unlock()
	return f.locate(ids, place)
}

func (f *fakeAPI) CreatorPlaces(ctx context.Context, t string, id int64) ([]int64, error) {
	return f.places, nil
}

func (f *fakeAPI) Download(ctx context.Context, url string) ([]byte, error) {
	if b, ok := f.files[url]; ok {
		return b, nil
	}
	return []byte("data"), nil
}

func (f *fakeAPI) CreateAsset(ctx context.Context, key string, r roblox.CreateRequest) (roblox.Operation, error) {
	f.mu.Lock()
	f.creates = append(f.creates, r)
	f.mu.Unlock()
	return f.create(r)
}

func (f *fakeAPI) GetOperation(ctx context.Context, key, path string) (roblox.Operation, error) {
	return f.getOp(path)
}

func fastLimits() Limits {
	return Limits{Create: 60000, Poll: 60000, Locate: 60000, Info: 60000}
}

func cfg(ids ...int64) Config {
	return Config{AssetType: "Animation", IDs: ids, PlaceID: 1000000005, CreatorType: "Group", CreatorID: 9, Key: "K", Limits: fastLimits()}
}

func openStore(t *testing.T) *store.Store {
	s, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func wait(t *testing.T, r *Run) RunSnapshot {
	t.Helper()
	select {
	case <-r.Done():
	case <-time.After(5 * time.Second):
		t.Fatalf("run did not finish: %+v", r.Snapshot())
	}
	return r.Snapshot()
}

func notDone(f *fakeAPI) {
	base := f.create
	f.create = func(r roblox.CreateRequest) (roblox.Operation, error) {
		op, err := base(r)
		op.Done = false
		return op, err
	}
}

func TestHappyPath(t *testing.T) {
	f := newFake()
	f.anim(1000000001, 1000000002, 1000000003)
	st := openStore(t)
	r := Start(context.Background(), f, st, cfg(1000000001, 1000000002, 1000000003))
	snap := wait(t, r)
	if snap.Done != 3 || snap.Failed != 0 {
		t.Fatalf("snap %+v", snap)
	}
	pairs, next, done := r.Results(0)
	if len(pairs) != 3 || next != 3 || !done {
		t.Fatalf("results %v %d %v", pairs, next, done)
	}
	if _, ok := st.MapGet(1000000001, "Group:9"); !ok {
		t.Fatal("map cache not filled")
	}
	if f.creates[0].GroupID != 9 || f.creates[0].ContentType != "model/x-rbxm" || f.creates[0].AssetType != "Animation" {
		t.Fatalf("create %+v", f.creates[0])
	}
	runs, _ := st.Runs()
	if len(runs) != 1 || len(runs[0].Pairs) != 3 {
		t.Fatalf("history %+v", runs)
	}
}

func TestUserUploadUsesUserID(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	c := cfg(1000000001)
	c.CreatorType, c.CreatorID, c.UserID = "User", 50, 50
	wait(t, Start(context.Background(), f, openStore(t), c))
	if f.creates[0].UserID != 50 || f.creates[0].GroupID != 0 {
		t.Fatalf("create %+v", f.creates[0])
	}
}

func TestCacheHitSkipsAPI(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	st := openStore(t)
	st.MapPut(1000000001, "Group:9", 555)
	r := Start(context.Background(), f, st, cfg(1000000001))
	snap := wait(t, r)
	pairs, _, _ := r.Results(0)
	if snap.Done != 1 || len(f.creates) != 0 || len(pairs) != 1 || pairs[0].NewID != 555 {
		t.Fatalf("snap %+v creates %d pairs %v", snap, len(f.creates), pairs)
	}
}

func TestDropsWrongTypeAndDupes(t *testing.T) {
	f := newFake()
	f.anim(1000000005)
	f.info[1000000006] = roblox.AssetInfo{ID: 1000000006, TypeID: 3, CreatorType: "User", CreatorID: 77}
	r := Start(context.Background(), f, openStore(t), cfg(1000000005, 1000000005, 1000000006))
	snap := wait(t, r)
	if len(f.locates) != 1 || len(f.locates[0]) != 1 || f.locates[0][0] != 1000000005 {
		t.Fatalf("locates %v", f.locates)
	}
	if snap.Total != 2 || snap.Skipped != 1 {
		t.Fatalf("snap %+v", snap)
	}
}

func TestSkipsOwnAssets(t *testing.T) {
	f := newFake()
	f.info[1000000008] = roblox.AssetInfo{ID: 1000000008, TypeID: 24, CreatorType: "Group", CreatorID: 9}
	r := Start(context.Background(), f, openStore(t), cfg(1000000008))
	snap := wait(t, r)
	if snap.Skipped != 1 || len(f.locates) != 0 {
		t.Fatalf("snap %+v", snap)
	}
}

func TestNoPlaceFailsFast(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		return []roblox.Location{{AssetID: ids[0], Error: "User is not authorized to access Asset."}}, nil
	}
	c := cfg(1000000001)
	c.PlaceID = 0
	start := time.Now()
	r := Start(context.Background(), f, openStore(t), c)
	snap := wait(t, r)
	if time.Since(start) > time.Second || snap.Failed != 1 {
		t.Fatalf("snap %+v after %s", snap, time.Since(start))
	}
	if reason := r.Items()[0].Reason; !strings.Contains(reason, "no place to download through") {
		t.Fatalf("reason %q", reason)
	}
}

func TestPlacesTriedInOrder(t *testing.T) {
	f := newFake()
	f.anim(1000000001, 1000000002)
	f.places = []int64{100, 200}
	var mu sync.Mutex
	var tried []int64
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		mu.Lock()
		tried = append(tried, place)
		mu.Unlock()
		out := make([]roblox.Location, len(ids))
		for i, id := range ids {
			out[i] = roblox.Location{AssetID: id, Error: "nope"}
			if place == 200 {
				out[i].URL = "https://cdn/x"
			}
		}
		return out, nil
	}
	c := cfg(1000000001, 1000000002)
	c.PlaceID = 0
	snap := wait(t, Start(context.Background(), f, openStore(t), c))
	if snap.Done != 2 || len(tried) < 2 || tried[0] != 100 || tried[1] != 200 {
		t.Fatalf("snap %+v tried %v", snap, tried)
	}
}

func TestCookieExpiredPauses(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	var mu sync.Mutex
	calls := 0
	base := f.locate
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			return nil, roblox.ErrCookieInvalid
		}
		return base(ids, place)
	}
	r := Start(context.Background(), f, openStore(t), cfg(1000000001))
	deadline := time.Now().Add(2 * time.Second)
	for r.Snapshot().State != StatePaused {
		if time.Now().After(deadline) {
			t.Fatalf("never paused: %+v", r.Snapshot())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r.Snapshot().Reason != "cookie expired" {
		t.Fatalf("reason %q", r.Snapshot().Reason)
	}
	r.Resume()
	if snap := wait(t, r); snap.Done != 1 {
		t.Fatalf("snap %+v", snap)
	}
}

func TestRateLimitPausesOnlyCreate(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	first := true
	notDone(f)
	base := f.create
	f.create = func(r roblox.CreateRequest) (roblox.Operation, error) {
		if first {
			first = false
			return roblox.Operation{}, &roblox.RateLimitError{RetryAfter: 300 * time.Millisecond}
		}
		return base(r)
	}
	f.getOp = func(string) (roblox.Operation, error) { return roblox.Operation{Done: true, AssetID: 9}, nil }
	c := cfg(1000000001)
	c.Key = "rate-key"
	snap := wait(t, Start(context.Background(), f, openStore(t), c))
	if snap.Done != 1 {
		t.Fatalf("snap %+v", snap)
	}
	b := bucketsFor("rate-key", c.Limits)
	if !b.poll.PausedUntil().IsZero() || b.create.PausedUntil().IsZero() {
		t.Fatal("wrong bucket paused")
	}
}

func TestSkip(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	notDone(f)
	f.getOp = func(string) (roblox.Operation, error) { return roblox.Operation{Done: false}, nil }
	r := Start(context.Background(), f, openStore(t), cfg(1000000001))
	deadline := time.Now().Add(2 * time.Second)
	for r.Items()[0].State != StateProcessing {
		if time.Now().After(deadline) {
			t.Fatal("never reached processing")
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.Skip(1000000001)
	snap := wait(t, r)
	if snap.Skipped != 1 || r.Items()[0].State != StateSkipped {
		t.Fatalf("snap %+v", snap)
	}
}

func TestWatchdog(t *testing.T) {
	old := watchdog
	watchdog = 200 * time.Millisecond
	defer func() { watchdog = old }()

	f := newFake()
	f.anim(1000000001)
	notDone(f)
	f.getOp = func(string) (roblox.Operation, error) { return roblox.Operation{Done: false}, nil }
	r := Start(context.Background(), f, openStore(t), cfg(1000000001))
	snap := wait(t, r)
	if snap.Failed != 1 || r.Items()[0].Reason != "stuck at Processing" {
		t.Fatalf("snap %+v item %+v", snap, r.Items()[0])
	}
}

func TestModeratedRetriesCensored(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	first := true
	base := f.create
	f.create = func(r roblox.CreateRequest) (roblox.Operation, error) {
		if first {
			first = false
			return roblox.Operation{}, roblox.ErrModerated
		}
		return base(r)
	}
	snap := wait(t, Start(context.Background(), f, openStore(t), cfg(1000000001)))
	if snap.Done != 1 || len(f.creates) != 2 || f.creates[1].Name != "[Censored]" {
		t.Fatalf("snap %+v creates %+v", snap, f.creates)
	}
}

func TestQuotaFailsItem(t *testing.T) {
	f := newFake()
	f.info[1000000001] = roblox.AssetInfo{ID: 1000000001, Name: "s", TypeID: 3, CreatorType: "User", CreatorID: 77}
	f.create = func(roblox.CreateRequest) (roblox.Operation, error) { return roblox.Operation{}, roblox.ErrQuota }
	c := cfg(1000000001)
	c.AssetType = "Sound"
	r := Start(context.Background(), f, openStore(t), c)
	snap := wait(t, r)
	if snap.Failed != 1 || r.Items()[0].Reason != "Out of sound uploads this month" || r.Items()[0].Retry || len(r.FailedIDs()) != 0 {
		t.Fatalf("snap %+v", snap)
	}
	if f.creates[0].AssetType != "Audio" || f.creates[0].ContentType != "audio/mpeg" {
		t.Fatalf("create %+v", f.creates[0])
	}
}

func TestCancel(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	notDone(f)
	f.getOp = func(string) (roblox.Operation, error) { return roblox.Operation{}, nil }
	r := Start(context.Background(), f, openStore(t), cfg(1000000001))
	time.Sleep(50 * time.Millisecond)
	r.Cancel()
	snap := wait(t, r)
	if snap.State != StateCancelled {
		t.Fatalf("snap %+v", snap)
	}
}

func TestSniffAudio(t *testing.T) {
	cases := map[string]string{
		"OggS....":                    "audio/ogg",
		"fLaC....":                    "audio/flac",
		"RIFF\x00\x00\x00\x00WAVEfmt": "audio/wav",
		"ID3\x03....":                 "audio/mpeg",
	}
	for in, want := range cases {
		if got := sniffAudioType([]byte(in)); got != want {
			t.Errorf("%q: got %s want %s", in, got, want)
		}
	}
}

type strictInfo struct {
	*fakeAPI
	calls int
}

func (s *strictInfo) AssetsInfo(ctx context.Context, ids []int64) ([]roblox.AssetInfo, error) {
	s.calls++
	for _, id := range ids {
		if _, ok := s.info[id]; !ok {
			return nil, &roblox.StatusError{Code: 400, Message: "One or more of AssetIds are invalid."}
		}
	}
	return s.fakeAPI.AssetsInfo(ctx, ids)
}

func TestInvalidIDsDontSinkBatch(t *testing.T) {
	f := newFake()
	ids := []int64{16777215}
	for i := int64(0); i < 40; i++ {
		f.anim(110000000000000 + i)
		ids = append(ids, 110000000000000+i)
	}
	ids = append(ids, 1048576, 4294967296)
	api := &strictInfo{fakeAPI: f}
	r := Start(context.Background(), api, openStore(t), cfg(ids...))
	snap := wait(t, r)
	if snap.Done != 40 || snap.Failed != 0 || snap.Skipped != 3 {
		t.Fatalf("snap %+v", snap)
	}
	for _, it := range r.Items() {
		if it.State == StateSkipped && it.Reason != "not an asset" {
			t.Fatalf("item %+v", it)
		}
	}
}

func TestTinyIDsSkippedWithoutLookup(t *testing.T) {
	f := newFake()
	f.anim(110000000000001)
	api := &strictInfo{fakeAPI: f}
	r := Start(context.Background(), api, openStore(t), cfg(0, 1, 110000000000001))
	snap := wait(t, r)
	if snap.Done != 1 || snap.Skipped != 2 || api.calls != 1 {
		t.Fatalf("snap %+v calls %d", snap, api.calls)
	}
}

func TestLogEventsCarryItem(t *testing.T) {
	f := newFake()
	f.anim(110000000000007)
	r := Start(context.Background(), f, openStore(t), cfg(110000000000007))
	wait(t, r)
	for {
		select {
		case e := <-r.Events:
			if e.Kind == "log" && e.Item != nil && e.Item.ID == 110000000000007 && e.Item.NewID != 0 {
				return
			}
		default:
			t.Fatal("no log event with item")
		}
	}
}

const pngBytes = "\x89PNG\r\n\x1a\n...."

func decalXML(imageID int64) []byte {
	return []byte(fmt.Sprintf(`<roblox><Item class="Decal"><Properties><Content name="Texture"><url>http://www.roblox.com/asset/?id=%d</url></Content></Properties></Item></roblox>`, imageID))
}

func imageFake() *fakeAPI {
	f := newFake()
	f.files = map[string][]byte{}
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		out := make([]roblox.Location, len(ids))
		for i, id := range ids {
			out[i] = roblox.Location{AssetID: id, URL: fmt.Sprintf("https://cdn/%d", id)}
		}
		return out, nil
	}
	return f
}

func TestImageUploadSwapsImageID(t *testing.T) {
	f := imageFake()
	f.info[300000000001] = roblox.AssetInfo{ID: 300000000001, Name: "Logo", TypeID: 1, CreatorType: "User", CreatorID: 77}
	f.files["https://cdn/300000000001"] = []byte(pngBytes)

	c := cfg(300000000001)
	c.AssetType = "Image"
	r := Start(context.Background(), f, openStore(t), c)
	snap := wait(t, r)
	pairs, _, _ := r.Results(0)
	if snap.Done != 1 || len(pairs) != 1 || pairs[0].NewID != 1001 {
		t.Fatalf("snap %+v pairs %v items %+v", snap, pairs, r.Items())
	}
	if f.creates[0].AssetType != "Image" || f.creates[0].ContentType != "image/png" {
		t.Fatalf("create %+v", f.creates[0])
	}
}

func TestDecalSourceUsesItsImage(t *testing.T) {
	f := imageFake()
	f.info[300000000002] = roblox.AssetInfo{ID: 300000000002, Name: "Sign", TypeID: 13, CreatorType: "User", CreatorID: 77}
	f.files["https://cdn/300000000002"] = decalXML(400000000002)
	f.files["https://cdn/400000000002"] = []byte(pngBytes)

	c := cfg(300000000002)
	c.AssetType = "Image"
	r := Start(context.Background(), f, openStore(t), c)
	snap := wait(t, r)
	pairs, _, _ := r.Results(0)
	if snap.Done != 1 || pairs[0].NewID != 1001 || string(f.creates[0].Data) != pngBytes {
		t.Fatalf("snap %+v pairs %v items %+v", snap, pairs, r.Items())
	}
}

func TestDecalImageID(t *testing.T) {
	if id, ok := DecalImageID(decalXML(123456789)); !ok || id != 123456789 {
		t.Fatalf("got %d %v", id, ok)
	}
	if id, ok := DecalImageID([]byte(`<url>rbxassetid://987654321</url>`)); !ok || id != 987654321 {
		t.Fatalf("got %d %v", id, ok)
	}
	if _, ok := DecalImageID([]byte(pngBytes)); ok {
		t.Fatal("png parsed as decal")
	}
}

func TestSnapshotHasEndTime(t *testing.T) {
	f := newFake()
	f.anim(110000000000009)
	r := Start(context.Background(), f, openStore(t), cfg(110000000000009))
	snap := wait(t, r)
	if snap.Ended.IsZero() || snap.Ended.Before(snap.Started) {
		t.Fatalf("snap %+v", snap)
	}
}

func TestCheckLabelsEverything(t *testing.T) {
	f := newFake()
	f.anim(110000000000020)
	f.info[110000000000021] = roblox.AssetInfo{ID: 110000000000021, Name: "Mine", TypeID: 24, CreatorType: "Group", CreatorID: 9}
	f.info[110000000000022] = roblox.AssetInfo{ID: 110000000000022, Name: "Song", TypeID: 3, CreatorType: "User", CreatorID: 77}
	f.anim(110000000000023)
	st := openStore(t)
	st.MapPut(110000000000023, "Group:9", 42)
	api := &strictInfo{fakeAPI: f}
	got, err := Check(context.Background(), api, st, cfg(110000000000020, 110000000000021, 110000000000022, 110000000000023, 16777215, 1))
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]string{
		110000000000020: "upload",
		110000000000021: "yours",
		110000000000022: "wrongType",
		110000000000023: "reuploaded",
		16777215:        "notAsset",
		1:               "notAsset",
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for _, c := range got {
		if want[c.ID] != c.Status {
			t.Fatalf("%d: got %s want %s", c.ID, c.Status, want[c.ID])
		}
	}
	if got[0].Name != "Anim" {
		t.Fatalf("name %+v", got[0])
	}
}

func TestResultsFailedIDs(t *testing.T) {
	f := newFake()
	f.anim(110000000000030, 110000000000031)
	f.create = func(r roblox.CreateRequest) (roblox.Operation, error) { return roblox.Operation{}, errors.New("boom") }
	r := Start(context.Background(), f, openStore(t), cfg(110000000000030, 110000000000031))
	wait(t, r)
	if ids := r.FailedIDs(); len(ids) != 2 {
		t.Fatalf("failed %v", ids)
	}
}

func TestRunKeepsActiveFileUntilItFinishes(t *testing.T) {
	f := newFake()
	release := make(chan struct{})
	for _, id := range []int64{1000000001, 1000000002} {
		f.info[id] = roblox.AssetInfo{ID: id, Name: "a", TypeID: 24, CreatorType: "User", CreatorID: 77}
	}
	f.create = func(roblox.CreateRequest) (roblox.Operation, error) {
		<-release
		return roblox.Operation{}, roblox.ErrQuota
	}
	st := openStore(t)
	c := cfg(1000000001, 1000000002)
	c.UserID = 5
	r := Start(context.Background(), f, st, c)

	a, ok := st.LoadActive()
	if !ok || a.ID != r.ID || len(a.Remaining) != 2 || a.UserID != 5 || a.AssetType != c.AssetType {
		t.Fatalf("active %+v %v", a, ok)
	}
	close(release)
	wait(t, r)
	if _, ok := st.LoadActive(); ok {
		t.Fatal("active file left behind after the run finished")
	}
}

func TestQuotaFailuresWaitForReset(t *testing.T) {
	f := newFake()
	f.info[1000000001] = roblox.AssetInfo{ID: 1000000001, Name: "s", TypeID: 3, CreatorType: "User", CreatorID: 77}
	f.create = func(roblox.CreateRequest) (roblox.Operation, error) { return roblox.Operation{}, roblox.ErrQuota }
	st := openStore(t)
	c := cfg(1000000001)
	c.AssetType = "Sound"
	c.Deferred = []int64{2000000002, 2000000003}
	wait(t, Start(context.Background(), f, st, c))

	a, ok := st.LoadActive()
	if !ok || !a.Waiting || len(a.Remaining) != 3 || a.AssetType != "Sound" {
		t.Fatalf("active %+v ok=%v", a, ok)
	}
}

func TestFinishedRunWithoutQuotaFailuresClearsActive(t *testing.T) {
	f := newFake()
	f.anim(1000000001)
	st := openStore(t)
	wait(t, Start(context.Background(), f, st, cfg(1000000001)))
	if _, ok := st.LoadActive(); ok {
		t.Fatal("active run should be cleared")
	}
}

func TestOnlyDeferredSoundsAreSavedForLater(t *testing.T) {
	st := openStore(t)
	c := cfg()
	c.AssetType = "Sound"
	c.Deferred = []int64{2000000002, 2000000003}
	wait(t, Start(context.Background(), newFake(), st, c))
	if a, ok := st.LoadActive(); !ok || !a.Waiting || len(a.Remaining) != 2 {
		t.Fatalf("active %+v ok=%v", a, ok)
	}
	if runs, _ := st.Runs(); len(runs) != 0 {
		t.Fatalf("a run with nothing to upload shouldn't go in history, got %d", len(runs))
	}
}

func TestSuspendKeepsTheRestForResume(t *testing.T) {
	f := newFake()
	release := make(chan struct{})
	for _, id := range []int64{1000000001, 1000000002, 1000000003} {
		f.info[id] = roblox.AssetInfo{ID: id, Name: "a", TypeID: 24, CreatorType: "User", CreatorID: 77}
	}
	f.create = func(roblox.CreateRequest) (roblox.Operation, error) {
		<-release
		return roblox.Operation{}, roblox.ErrQuota
	}
	st := openStore(t)
	c := cfg(1000000001, 1000000002, 1000000003)
	c.UserID = 5
	r := Start(context.Background(), f, st, c)
	time.Sleep(50 * time.Millisecond)
	r.Suspend()
	close(release)
	wait(t, r)

	a, ok := st.LoadActive()
	if !ok || a.ID != r.ID || len(a.Remaining) != 3 || a.Waiting {
		t.Fatalf("active %+v ok=%v", a, ok)
	}
}

func TestCheckRemembersWhatEachIDIs(t *testing.T) {
	f := newFake()
	f.anim(110000000000020)
	f.info[110000000000022] = roblox.AssetInfo{ID: 110000000000022, Name: "Song", TypeID: 3, CreatorType: "User", CreatorID: 77}
	st := openStore(t)
	api := &strictInfo{fakeAPI: f}
	ids := []int64{110000000000020, 110000000000022, 16777215, 4294967296}

	first, err := Check(context.Background(), api, st, cfg(ids...))
	if err != nil {
		t.Fatal(err)
	}
	if api.calls == 0 {
		t.Fatal("first check should ask Roblox")
	}

	reopened, err := store.Open(st.Dir)
	if err != nil {
		t.Fatal(err)
	}
	api.calls = 0
	second, err := Check(context.Background(), api, reopened, cfg(ids...))
	if err != nil {
		t.Fatal(err)
	}
	if api.calls != 0 {
		t.Fatalf("second check asked Roblox %d times, want 0", api.calls)
	}
	if len(second) != len(first) {
		t.Fatalf("got %+v want %+v", second, first)
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("item %d: got %+v want %+v", i, second[i], first[i])
		}
	}
}

func TestRunUsesWhatCheckLearned(t *testing.T) {
	f := newFake()
	f.anim(110000000000030)
	f.anim(110000000000031)
	st := openStore(t)
	api := &strictInfo{fakeAPI: f}
	ids := []int64{110000000000030, 110000000000031, 16777215, 4294967296}
	if _, err := Check(context.Background(), api, st, cfg(ids...)); err != nil {
		t.Fatal(err)
	}

	api.calls = 0
	snap := wait(t, Start(context.Background(), api, st, cfg(ids...)))
	if api.calls != 0 {
		t.Fatalf("run asked Roblox about known ids %d times", api.calls)
	}
	if snap.Done != 2 {
		t.Fatalf("snap %+v", snap)
	}
}

func TestFailReasonsAreCounted(t *testing.T) {
	f := newFake()
	f.anim(110000000000040)
	f.anim(110000000000041)
	f.create = func(roblox.CreateRequest) (roblox.Operation, error) { return roblox.Operation{}, roblox.ErrQuota }
	r := Start(context.Background(), f, openStore(t), cfg(110000000000040, 110000000000041))
	wait(t, r)
	got := r.FailReasons()
	if len(got) != 1 || got["Out of sound uploads this month"] != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckDropsMissingIDsBeforeLookup(t *testing.T) {
	f := newFake()
	var ids []int64
	for i := int64(0); i < 40; i++ {
		f.anim(110000000000100 + i)
		ids = append(ids, 110000000000100+i, 4294967296+i)
	}
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		out := make([]roblox.Location, len(ids))
		for i, id := range ids {
			out[i] = roblox.Location{AssetID: id, URL: "u"}
			if _, ok := f.info[id]; !ok {
				out[i] = roblox.Location{AssetID: id, Code: 404, Error: "Request asset was not found"}
			}
		}
		return out, nil
	}
	api := &strictInfo{fakeAPI: f}
	c := cfg(ids[:50]...)
	items, err := Check(context.Background(), api, openStore(t), c)
	if err != nil {
		t.Fatal(err)
	}
	if api.calls != 1 {
		t.Fatalf("asked for info %d times, want 1", api.calls)
	}
	missing := 0
	for _, it := range items {
		if it.Status == "notAsset" {
			missing++
		}
	}
	if missing != 25 {
		t.Fatalf("missing %d, want 25", missing)
	}
}

func TestCheckForgetsDeadReuploads(t *testing.T) {
	f := newFake()
	f.anim(110000000000201)
	f.anim(110000000000202)
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		out := make([]roblox.Location, len(ids))
		for i, id := range ids {
			out[i] = roblox.Location{AssetID: id, URL: "u"}
			if id == 777 {
				out[i] = roblox.Location{AssetID: id, Code: 404, Error: "Request asset was not found"}
			}
		}
		return out, nil
	}
	st := openStore(t)
	st.MapPut(110000000000201, "Group:9", 777)
	st.MapPut(110000000000202, "Group:9", 778)

	items, err := Check(context.Background(), f, st, cfg(110000000000201, 110000000000202))
	if err != nil {
		t.Fatal(err)
	}
	if items[0].Status != "upload" || items[1].Status != "reuploaded" {
		t.Fatalf("statuses %s %s", items[0].Status, items[1].Status)
	}
	if _, ok := st.MapGet(110000000000201, "Group:9"); ok {
		t.Fatal("dead mapping kept")
	}
}

type rejectsEmpty struct {
	*fakeAPI
	calls int
}

func (s *rejectsEmpty) AssetsInfo(ctx context.Context, ids []int64) ([]roblox.AssetInfo, error) {
	s.calls++
	if len(ids) == 0 {
		return nil, &roblox.StatusError{Code: 400, Message: "No AssetIds were provided."}
	}
	return s.fakeAPI.AssetsInfo(ctx, ids)
}

func TestCheckFinishesWhenNothingInTheBatchExists(t *testing.T) {
	f := newFake()
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		out := make([]roblox.Location, len(ids))
		for i, id := range ids {
			out[i] = roblox.Location{AssetID: id, Code: 404, Error: "Request asset was not found"}
		}
		return out, nil
	}
	api := &rejectsEmpty{fakeAPI: f}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	items, err := Check(ctx, api, openStore(t), cfg(110000000000301, 110000000000302, 110000000000303))
	if err != nil {
		t.Fatal(err)
	}
	if api.calls != 0 {
		t.Fatalf("asked about nothing %d times", api.calls)
	}
	for _, it := range items {
		if it.Status != "notAsset" {
			t.Fatalf("got %+v", it)
		}
	}
}

func TestCheckForgetsEveryOldIDOfADeadReupload(t *testing.T) {
	f := newFake()
	f.anim(110000000000401, 110000000000402)
	f.locate = func(ids []int64, place int64) ([]roblox.Location, error) {
		out := make([]roblox.Location, len(ids))
		for i, id := range ids {
			out[i] = roblox.Location{AssetID: id, URL: "u"}
			if id == 777 {
				out[i] = roblox.Location{AssetID: id, Code: 404, Error: "Request asset was not found"}
			}
		}
		return out, nil
	}
	st := openStore(t)
	st.MapPut(110000000000401, "Group:9", 777)
	st.MapPut(110000000000402, "Group:9", 777)
	items, err := Check(context.Background(), f, st, cfg(110000000000401, 110000000000402))
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Status != "upload" {
			t.Fatalf("got %+v", it)
		}
	}
}

func TestUploadWithoutANewIDFails(t *testing.T) {
	f := newFake()
	f.anim(110000000000501)
	f.create = func(roblox.CreateRequest) (roblox.Operation, error) { return roblox.Operation{Done: true}, nil }
	snap := wait(t, Start(context.Background(), f, openStore(t), cfg(110000000000501)))
	if snap.Failed != 1 || snap.Done != 0 {
		t.Fatalf("snap %+v", snap)
	}
}
