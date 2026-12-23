package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wokealot/Silk/internal/limit"
	"github.com/wokealot/Silk/internal/roblox"
	"github.com/wokealot/Silk/internal/store"
)

type State string

const (
	StateQueued     State = "Queued"
	StateInfo       State = "Info"
	StateLocate     State = "Locate"
	StateDownload   State = "Download"
	StateUpload     State = "Upload"
	StateProcessing State = "Processing"
	StateDone       State = "Done"
	StateFailed     State = "Failed"
	StateSkipped    State = "Skipped"
)

type RunState string

const (
	StateRunning   RunState = "Running"
	StatePaused    RunState = "Paused"
	StateFinished  RunState = "Finished"
	StateCancelled RunState = "Cancelled"
)

var (
	watchdog   = 3 * time.Minute
	imageTries = 40
	imageRetry = 3 * time.Second
)

const (
	creatorWorkers = 4
	downloadSlots  = 8
	uploadSlots    = 16
	censoredName   = "[Censored]"
	noPlaceReason  = "no place to download through, add one under Place ids"
	KeyRejected    = "API key was rejected, check it in Settings"
)

type Limits struct {
	Create, Poll, Locate, Info int
}

func (l Limits) withDefaults() Limits {
	if l.Create == 0 {
		l.Create = 115
	}
	if l.Poll == 0 {
		l.Poll = 280
	}
	if l.Locate == 0 {
		l.Locate = 120
	}
	if l.Info == 0 {
		l.Info = 100
	}
	return l
}

type keyBuckets struct {
	create, poll *limit.Bucket
}

var (
	bucketMu     sync.Mutex
	keyed        = map[string]*keyBuckets{}
	locateBucket *limit.Bucket
	infoBucket   *limit.Bucket
)

func bucketsFor(key string, l Limits) *keyBuckets {
	l = l.withDefaults()
	bucketMu.Lock()
	defer bucketMu.Unlock()
	b, ok := keyed[key]
	if !ok {
		b = &keyBuckets{create: limit.NewBucket(l.Create), poll: limit.NewBucket(l.Poll)}
		keyed[key] = b
	}
	if locateBucket == nil {
		locateBucket, infoBucket = limit.NewBurstBucket(l.Locate, 20), limit.NewBurstBucket(l.Info, 20)
	}
	return b
}

type assetSpec struct {
	TypeIDs     []int32
	CloudType   string
	ContentType string
	Label       string
}

const decalType int32 = 13

var assetTypes = map[string]assetSpec{
	"Animation": {[]int32{24}, "Animation", "model/x-rbxm", "animation"},
	"Sound":     {[]int32{3}, "Audio", "", "sound"},
	"Mesh":      {[]int32{4}, "Mesh", "model/x-file-mesh-data", "mesh"},
	"Image":     {[]int32{1, decalType}, "Image", "", "image"},
}

type API interface {
	AssetsInfo(ctx context.Context, ids []int64) ([]roblox.AssetInfo, error)
	Locate(ctx context.Context, ids []int64, placeID int64) ([]roblox.Location, error)
	CreatorPlaces(ctx context.Context, creatorType string, creatorID int64) ([]int64, error)
	Download(ctx context.Context, url string) ([]byte, error)
	CreateAsset(ctx context.Context, key string, r roblox.CreateRequest) (roblox.Operation, error)
	GetOperation(ctx context.Context, key, path string) (roblox.Operation, error)
}

type Config struct {
	AssetType   string
	IDs         []int64
	PlaceID     int64
	PlaceIDs    []int64
	CreatorType string
	CreatorID   int64
	UserID      int64
	Key         string
	Limits      Limits
	Deferred    []int64
}

type Item struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	State     State     `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	NewID     int64     `json:"newId,omitempty"`
	Retry     bool      `json:"retry"`
	WaitUntil time.Time `json:"waitUntil"`
}

type RunSnapshot struct {
	ID        string    `json:"id"`
	AssetType string    `json:"assetType"`
	State     RunState  `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	Total     int       `json:"total"`
	Done      int       `json:"done"`
	Failed    int       `json:"failed"`
	Skipped   int       `json:"skipped"`
	Started   time.Time `json:"started"`
	Ended     time.Time `json:"ended"`
}

type Event struct {
	Kind  string       `json:"kind"`
	Item  *Item        `json:"item,omitempty"`
	Run   *RunSnapshot `json:"run,omitempty"`
	Log   string       `json:"log,omitempty"`
	Level string       `json:"level,omitempty"`
}

type item struct {
	Item
	quota   bool
	info    roblox.AssetInfo
	changed time.Time
	ctx     context.Context
	cancel  context.CancelFunc
}

func (it *item) terminal() bool {
	return it.State == StateDone || it.State == StateFailed || it.State == StateSkipped
}

type Run struct {
	ID     string
	Events chan Event

	api     API
	st      *store.Store
	cfg     Config
	target  string
	ctx     context.Context
	cancel  context.CancelFunc
	keyB    *keyBuckets
	dlSlots chan struct{}
	upSlots chan struct{}

	watchdog time.Duration

	mu        sync.Mutex
	items     []*item
	byID      map[int64]*item
	pairs     []store.Pair
	state     RunState
	reason    string
	started   time.Time
	ended     time.Time
	gate      chan struct{}
	finished  bool
	suspended bool
	savedAt   time.Time
	done      chan struct{}
}

func Start(ctx context.Context, api API, st *store.Store, cfg Config) *Run {
	ctx, cancel := context.WithCancel(ctx)
	gate := make(chan struct{})
	close(gate)
	r := &Run{
		ID:       strconv.FormatInt(time.Now().UnixNano(), 36),
		Events:   make(chan Event, 4096),
		api:      api,
		st:       st,
		cfg:      cfg,
		target:   fmt.Sprintf("%s:%d", cfg.CreatorType, cfg.CreatorID),
		ctx:      ctx,
		cancel:   cancel,
		keyB:     bucketsFor(cfg.Key, cfg.Limits),
		watchdog: watchdog,
		dlSlots:  make(chan struct{}, downloadSlots),
		upSlots:  make(chan struct{}, uploadSlots),
		byID:     map[int64]*item{},
		state:    StateRunning,
		started:  time.Now(),
		gate:     gate,
		done:     make(chan struct{}),
	}

	for _, id := range cfg.IDs {
		if _, dup := r.byID[id]; dup {
			continue
		}
		ictx, icancel := context.WithCancel(ctx)
		it := &item{Item: Item{ID: id, Name: strconv.FormatInt(id, 10), State: StateQueued}, changed: time.Now(), ctx: ictx, cancel: icancel}
		r.items = append(r.items, it)
		r.byID[id] = it
	}

	r.saveActive(true)
	go r.run()
	return r
}

func (r *Run) saveActive(force bool) {
	r.mu.Lock()
	if r.finished || (!force && time.Since(r.savedAt) < 2*time.Second) {
		r.mu.Unlock()
		return
	}
	r.savedAt = time.Now()
	a := store.ActiveRun{ID: r.ID, AssetType: r.cfg.AssetType, CreatorType: r.cfg.CreatorType, CreatorID: r.cfg.CreatorID, UserID: r.cfg.UserID, PlaceID: r.cfg.PlaceID, PlaceIDs: r.cfg.PlaceIDs, Started: r.started}
	for _, it := range r.items {
		if !it.terminal() {
			a.Remaining = append(a.Remaining, it.ID)
		}
	}
	r.mu.Unlock()

	if len(a.Remaining) == 0 {
		return
	}
	if err := r.st.SaveActive(a); err != nil {
		r.log("warn", "could not save run progress: "+err.Error())
	}
}

func (r *Run) Done() <-chan struct{} { return r.done }

func (r *Run) emit(e Event) {
	select {
	case r.Events <- e:
	default:
	}
}

func (r *Run) snapshotLocked() RunSnapshot {
	s := RunSnapshot{ID: r.ID, AssetType: r.cfg.AssetType, State: r.state, Reason: r.reason, Total: len(r.items), Started: r.started, Ended: r.ended}
	for _, it := range r.items {
		switch it.State {
		case StateDone:
			s.Done++
		case StateFailed:
			s.Failed++
		case StateSkipped:
			s.Skipped++
		}
	}
	return s
}

func (r *Run) Snapshot() RunSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshotLocked()
}

func (r *Run) emitRunLocked() {
	s := r.snapshotLocked()
	r.emit(Event{Kind: "run", Run: &s})
}

func (r *Run) Items() []Item {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Item, len(r.items))
	for i, it := range r.items {
		out[i] = it.Item
	}
	return out
}

func (r *Run) Results(after int) ([]store.Pair, int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	after = min(max(after, 0), len(r.pairs))
	return append([]store.Pair(nil), r.pairs[after:]...), len(r.pairs), r.finished
}

func (r *Run) Config() Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg
}

func (r *Run) SetKey(key string) {
	b := bucketsFor(key, r.cfg.Limits)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfg.Key, r.keyB = key, b
}

func (r *Run) key() (string, *keyBuckets) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg.Key, r.keyB
}

func (r *Run) FailedIDs() []int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []int64
	for _, it := range r.items {
		if it.State == StateFailed && it.Retry {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

func (r *Run) FailReasons() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]int{}
	for _, it := range r.items {
		if it.State == StateFailed {
			out[it.Reason]++
		}
	}
	return out
}

func (r *Run) log(level, msg string) {
	r.emit(Event{Kind: "log", Level: level, Log: msg})
}

func (r *Run) set(it *item, s State) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if it.terminal() {
		return false
	}
	it.State, it.changed, it.WaitUntil = s, time.Now(), time.Time{}
	cp := it.Item
	r.emit(Event{Kind: "item", Item: &cp})
	return true
}

func (r *Run) end(it *item, s State, reason string, newID int64) bool {
	r.mu.Lock()
	if it.terminal() {
		r.mu.Unlock()
		return false
	}
	it.State, it.Reason, it.NewID, it.changed, it.WaitUntil = s, reason, newID, time.Now(), time.Time{}
	if s == StateDone {
		r.pairs = append(r.pairs, store.Pair{OldID: it.ID, NewID: newID})
	}
	cp := it.Item
	s2 := r.snapshotLocked()
	r.mu.Unlock()

	r.saveActive(false)
	it.cancel()
	r.emit(Event{Kind: "item", Item: &cp})
	r.emit(Event{Kind: "run", Run: &s2})

	n := s2.Done + s2.Failed + s2.Skipped
	switch s {
	case StateDone:
		r.emit(Event{Kind: "log", Level: "success", Item: &cp, Log: fmt.Sprintf("[%d/%d] %s (%d) → %d", n, s2.Total, cp.Name, cp.ID, newID)})
	case StateFailed:
		r.emit(Event{Kind: "log", Level: "error", Item: &cp, Log: fmt.Sprintf("[%d/%d] %s (%d): %s", n, s2.Total, cp.Name, cp.ID, reason)})
	}
	return true
}

func (r *Run) complete(it *item, newID int64) {
	if err := r.st.MapPutLater(it.ID, r.target, newID); err != nil {
		r.log("warn", "could not save id map: "+err.Error())
	}
	r.end(it, StateDone, "", newID)
}

func (r *Run) fail(it *item, reason string) { r.failWith(it, reason, true) }

func (r *Run) failWith(it *item, reason string, retry bool) {
	r.mu.Lock()
	it.Retry = retry
	r.mu.Unlock()
	r.end(it, StateFailed, reason, 0)
}

func (r *Run) failErr(it *item, err error) { r.failBecause(it, err, explain) }

func (r *Run) failBecause(it *item, err error, explain func(error) (string, bool)) {
	if errors.Is(err, roblox.ErrQuota) {
		r.mu.Lock()
		it.quota = true
		r.mu.Unlock()
	}
	reason, retry := explain(err)
	r.failWith(it, reason, retry)
}

func (r *Run) skip(it *item, reason string) { r.end(it, StateSkipped, reason, 0) }

func (r *Run) Skip(id int64) {
	r.mu.Lock()
	it := r.byID[id]
	r.mu.Unlock()
	if it != nil {
		r.skip(it, "skipped")
	}
}

func (r *Run) Pause(reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state != StateRunning {
		if r.state == StatePaused && reason != "" {
			r.reason = reason
		}
		return
	}
	r.state, r.reason = StatePaused, reason
	r.gate = make(chan struct{})
	r.emitRunLocked()
	if reason != "" {
		r.log("warn", "paused: "+reason)
	}
}

func (r *Run) Resume() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state != StatePaused {
		return
	}
	r.state, r.reason = StateRunning, ""
	now := time.Now()
	for _, it := range r.items {
		it.changed = now
	}
	close(r.gate)
	r.emitRunLocked()
}

func (r *Run) Suspend() {
	r.mu.Lock()
	r.suspended = true
	r.mu.Unlock()
	r.Cancel()
}

func (r *Run) Cancel() {
	r.mu.Lock()
	if r.state == StateFinished || r.state == StateCancelled {
		r.mu.Unlock()
		return
	}
	if r.state == StatePaused {
		close(r.gate)
	}
	r.state, r.reason = StateCancelled, ""
	r.mu.Unlock()
	r.cancel()
}

func (r *Run) waitGate(ctx context.Context) error {
	r.mu.Lock()
	g := r.gate
	r.mu.Unlock()
	select {
	case <-g:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func transient(err error) bool {
	var ne net.Error
	var se *roblox.StatusError
	return errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) || (errors.As(err, &se) && se.Code >= 500)
}

func (r *Run) call(ctx context.Context, it *item, b *limit.Bucket, fn func() error) error {
	retries, limited := 0, 0
	for {
		if err := r.waitGate(ctx); err != nil {
			return err
		}
		if b != nil {
			if err := b.Wait(ctx); err != nil {
				return err
			}
		}

		err := fn()
		if err == nil {
			if b != nil {
				b.Success()
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		var rl *roblox.RateLimitError
		switch {
		case errors.As(err, &rl) && limited < 10:
			limited++
			if b == nil {
				if err := sleep(ctx, rl.RetryAfter); err != nil {
					return err
				}
				continue
			}
			b.Pause(rl.RetryAfter)
			if it != nil {
				r.mu.Lock()
				it.WaitUntil, it.changed = b.PausedUntil(), time.Now()
				cp := it.Item
				r.mu.Unlock()
				r.emit(Event{Kind: "item", Item: &cp})
			}
			step := "Roblox"
			if it != nil {
				r.mu.Lock()
				step = strings.ToLower(string(it.State))
				r.mu.Unlock()
			}
			r.log("warn", fmt.Sprintf("Roblox rate limited the %s step, waiting %s and slowing down", step, rl.RetryAfter.Round(time.Second)))
		case errors.Is(err, roblox.ErrCookieInvalid):
			r.Pause("cookie expired")
		case errors.Is(err, roblox.ErrAPIKeyInvalid):
			r.Pause(KeyRejected)
		case transient(err) && retries < 3:
			retries++
			if it != nil {
				r.mu.Lock()
				it.changed = time.Now()
				r.mu.Unlock()
			}
			if err := sleep(ctx, time.Duration(retries)*time.Second); err != nil {
				return err
			}
		default:
			return err
		}
	}
}

func (r *Run) watch() {
	t := time.NewTicker(max(r.watchdog/4, 20*time.Millisecond))
	defer t.Stop()
	for {
		select {
		case <-r.done:
			return
		case <-t.C:
		}

		r.mu.Lock()
		if r.state == StatePaused {
			r.mu.Unlock()
			continue
		}
		stuck := map[*item]State{}
		for _, it := range r.items {
			switch it.State {
			case StateInfo, StateLocate, StateDownload, StateUpload, StateProcessing:
				if time.Since(it.changed) > r.watchdog && time.Now().After(it.WaitUntil) {
					stuck[it] = it.State
				}
			}
		}
		r.mu.Unlock()

		for it, state := range stuck {
			r.fail(it, "stuck at "+string(state))
		}
	}
}

func (r *Run) run() {
	go r.watch()
	defer r.finish()

	spec, ok := assetTypes[r.cfg.AssetType]
	if !ok {
		for _, it := range r.items {
			r.failWith(it, "unsupported asset type "+r.cfg.AssetType, false)
		}
		return
	}

	var todo []*item
	for _, it := range r.items {
		if it.ID < 1000000 {
			r.skip(it, "not an asset")
			continue
		}
		if newID, hit := r.st.MapGet(it.ID, r.target); hit {
			r.end(it, StateDone, "", newID)
			continue
		}
		todo = append(todo, it)
	}

	groups := map[string][]*item{}
	var order []string
	for start := 0; start < len(todo) && r.ctx.Err() == nil; start += 50 {
		chunk := todo[start:min(start+50, len(todo))]
		for _, it := range r.info(chunk, spec.TypeIDs, spec.Label) {
			key := fmt.Sprintf("%s:%d", it.info.CreatorType, it.info.CreatorID)
			if _, seen := groups[key]; !seen {
				order = append(order, key)
			}
			groups[key] = append(groups[key], it)
		}
	}

	var wg sync.WaitGroup
	slots := make(chan struct{}, creatorWorkers)
	for _, key := range order {
		wg.Add(1)
		slots <- struct{}{}
		go func(items []*item) {
			defer wg.Done()
			defer func() { <-slots }()
			r.creator(items)
		}(groups[key])
	}
	wg.Wait()
}

func ids(items []*item) []int64 {
	out := make([]int64, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func invalidIDs(err error) bool {
	var se *roblox.StatusError
	return errors.As(err, &se) && se.Code == 400
}

func (r *Run) lookup(ids []int64) ([]roblox.AssetInfo, []int64, error) {
	var infos []roblox.AssetInfo
	err := r.call(r.ctx, nil, infoBucket, func() (err error) {
		infos, err = r.api.AssetsInfo(r.ctx, ids)
		return err
	})
	if err == nil || !invalidIDs(err) {
		return infos, nil, err
	}
	if len(ids) <= 1 {
		return nil, ids, nil
	}

	half := len(ids) / 2
	left, badLeft, err := r.lookup(ids[:half])
	if err != nil {
		return nil, nil, err
	}
	right, badRight, err := r.lookup(ids[half:])
	if err != nil {
		return nil, nil, err
	}
	return append(left, right...), append(badLeft, badRight...), nil
}

func (r *Run) info(chunk []*item, typeIDs []int32, label string) []*item {
	for _, it := range chunk {
		r.set(it, StateInfo)
	}

	var infos []roblox.AssetInfo
	var bad, unknown []int64
	for _, id := range ids(chunk) {
		n, ok := r.st.Note(id)
		switch {
		case !ok:
			unknown = append(unknown, id)
		case n.Missing:
			bad = append(bad, id)
		default:
			infos = append(infos, roblox.AssetInfo{ID: id, Name: n.Name, TypeID: n.TypeID, CreatorType: n.CreatorType, CreatorID: n.CreatorID})
		}
	}
	if len(unknown) > 0 {
		found, missing, err := r.lookup(unknown)
		if r.ctx.Err() != nil {
			return nil
		}
		if err != nil {
			for _, it := range chunk {
				r.failErr(it, err)
			}
			return nil
		}
		learned := make(map[int64]store.AssetNote, len(unknown))
		for _, id := range missing {
			learned[id] = store.AssetNote{Missing: true}
		}
		for _, in := range found {
			learned[in.ID] = store.AssetNote{Name: in.Name, TypeID: in.TypeID, CreatorType: in.CreatorType, CreatorID: in.CreatorID}
		}
		r.st.SaveNotes(learned)
		infos, bad = append(infos, found...), append(bad, missing...)
	}

	invalid := make(map[int64]bool, len(bad))
	for _, id := range bad {
		invalid[id] = true
	}

	byID := make(map[int64]roblox.AssetInfo, len(infos))
	for _, in := range infos {
		byID[in.ID] = in
	}

	var keep []*item
	for _, it := range chunk {
		in, found := byID[it.ID]
		switch {
		case invalid[it.ID]:
			r.skip(it, "not an asset")
		case !found:
			r.skip(it, "not found")
		case !slices.Contains(typeIDs, in.TypeID):
			r.skip(it, "not a "+label)
		case fmt.Sprintf("%s:%d", in.CreatorType, in.CreatorID) == r.target || in.CreatorID == 1:
			r.skip(it, "already usable")
		default:
			r.mu.Lock()
			it.info, it.Name = in, in.Name
			r.mu.Unlock()
			keep = append(keep, it)
		}
	}
	return keep
}

func (r *Run) placesFor(creatorType string, creatorID int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	add := func(ids ...int64) {
		for _, id := range ids {
			if id > 0 && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	add(r.cfg.PlaceID)
	add(r.cfg.PlaceIDs...)

	var found []int64
	err := r.call(r.ctx, nil, nil, func() (err error) {
		found, err = r.api.CreatorPlaces(r.ctx, creatorType, creatorID)
		return err
	})
	if err != nil {
		r.log("warn", fmt.Sprintf("could not list games for %s %d: %v", creatorType, creatorID, err))
	}
	add(found...)
	return append(out, 0)
}

func (r *Run) creator(items []*item) {
	first := items[0].info
	places := r.placesFor(first.CreatorType, first.CreatorID)

	var wg sync.WaitGroup
	defer wg.Wait()

	for start := 0; start < len(items); start += 50 {
		pending := items[start:min(start+50, len(items))]
		lastErr := map[int64]string{}

		for pi := 0; pi < len(places) && len(pending) > 0; pi++ {
			place := places[pi]
			for _, it := range pending {
				r.set(it, StateLocate)
			}

			var locs []roblox.Location
			err := r.call(r.ctx, nil, locateBucket, func() (err error) {
				locs, err = r.api.Locate(r.ctx, ids(pending), place)
				return err
			})
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				for _, it := range pending {
					lastErr[it.ID] = err.Error()
				}
				continue
			}

			byID := make(map[int64]roblox.Location, len(locs))
			for _, l := range locs {
				byID[l.AssetID] = l
			}

			var next []*item
			for _, it := range pending {
				l := byID[it.ID]
				if l.URL == "" {
					lastErr[it.ID] = l.Error
					next = append(next, it)
					continue
				}
				wg.Add(1)
				go func(it *item, url string) {
					defer wg.Done()
					r.transfer(it, url)
				}(it, l.URL)
			}
			if len(next) < len(pending) && place != 0 && pi > 0 {
				copy(places[1:pi+1], places[:pi])
				places[0] = place
			}
			pending = next
		}

		for _, it := range pending {
			reason := noPlaceReason
			if len(places) > 1 {
				reason = fmt.Sprintf("%s (tried %d places)", lastErr[it.ID], len(places))
			}
			r.fail(it, reason)
		}
	}
}

func acquire(ctx context.Context, slots chan struct{}) error {
	select {
	case slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Run) transfer(it *item, url string) {
	ctx := it.ctx
	spec := assetTypes[r.cfg.AssetType]

	r.set(it, StateQueued)
	if acquire(ctx, r.dlSlots) != nil {
		return
	}
	r.set(it, StateDownload)
	var data []byte
	err := r.call(ctx, it, nil, func() (err error) {
		data, err = r.api.Download(ctx, url)
		return err
	})
	<-r.dlSlots
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		r.failErr(it, err)
		return
	}

	if spec.CloudType == "Image" && it.info.TypeID == decalType {
		if data, err = r.decalImage(ctx, it, data); err != nil {
			if ctx.Err() == nil {
				r.failErr(it, err)
			}
			return
		}
	}

	contentType := spec.ContentType
	switch {
	case spec.CloudType == "Image":
		contentType = sniffImageType(data)
	case contentType == "":
		contentType = sniffAudioType(data)
	}

	r.set(it, StateQueued)
	if acquire(ctx, r.upSlots) != nil {
		return
	}
	var once sync.Once
	release := func() { once.Do(func() { <-r.upSlots }) }
	defer release()
	r.set(it, StateUpload)

	req := roblox.CreateRequest{AssetType: spec.CloudType, Name: it.Name, ContentType: contentType, Data: data}
	if r.cfg.CreatorType == "Group" {
		req.GroupID = r.cfg.CreatorID
	} else {
		req.UserID = r.cfg.UserID
	}

	var op roblox.Operation
	for {
		_, buckets := r.key()
		err = r.call(ctx, it, buckets.create, func() (err error) {
			key, _ := r.key()
			op, err = r.api.CreateAsset(ctx, key, req)
			return err
		})
		if errors.Is(err, roblox.ErrModerated) && req.Name != censoredName {
			req.Name = censoredName
			continue
		}
		break
	}
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		r.failBecause(it, err, explainUpload)
		return
	}

	if !op.Done {
		r.set(it, StateProcessing)
	}
	for wait := 1; !op.Done; wait = min(wait+1, 3) {
		if sleep(ctx, time.Duration(wait)*time.Second) != nil {
			return
		}
		path := op.Path
		_, buckets := r.key()
		err = r.call(ctx, it, buckets.poll, func() (err error) {
			key, _ := r.key()
			op, err = r.api.GetOperation(ctx, key, path)
			return err
		})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			r.failErr(it, err)
			return
		}
	}

	newID := op.AssetID
	if newID <= 0 {
		r.fail(it, "Roblox finished the upload without giving a new id")
		return
	}
	release()

	r.complete(it, newID)
}

func (r *Run) fetch(ctx context.Context, it *item, id int64) ([]byte, error) {
	var locs []roblox.Location
	err := r.call(ctx, it, locateBucket, func() (err error) {
		locs, err = r.api.Locate(ctx, []int64{id}, 0)
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(locs) == 0 || locs[0].URL == "" {
		msg := "no download URL"
		if len(locs) > 0 && locs[0].Error != "" {
			msg = locs[0].Error
		}
		return nil, errors.New(msg)
	}

	var data []byte
	err = r.call(ctx, it, nil, func() (err error) {
		data, err = r.api.Download(ctx, locs[0].URL)
		return err
	})
	return data, err
}

func (r *Run) decalImage(ctx context.Context, it *item, decal []byte) ([]byte, error) {
	imageID, ok := DecalImageID(decal)
	if !ok {
		return nil, errors.New("no image inside the decal")
	}
	return r.fetch(ctx, it, imageID)
}

func (r *Run) finish() {
	r.mu.Lock()
	if r.state != StateCancelled {
		r.state = StateFinished
	}
	r.reason = ""
	var rest []*item
	var restIDs []int64
	for _, it := range r.items {
		if !it.terminal() {
			rest = append(rest, it)
			restIDs = append(restIDs, it.ID)
		}
	}
	suspended := r.suspended
	r.mu.Unlock()

	for _, it := range rest {
		r.skip(it, "cancelled")
	}

	r.mu.Lock()
	r.finished = true
	r.ended = time.Now()
	rec := store.RunRecord{ID: r.ID, AssetType: r.cfg.AssetType, PlaceID: r.cfg.PlaceID, Started: r.started, Ended: time.Now(), Pairs: append([]store.Pair(nil), r.pairs...)}
	waiting := append([]int64(nil), r.cfg.Deferred...)
	for _, it := range r.items {
		if it.quota {
			waiting = append(waiting, it.ID)
		}
		if it.State == StateFailed {
			rec.Failed = append(rec.Failed, store.Failure{ID: it.ID, Name: it.Name, Reason: it.Reason, Retry: it.Retry})
		}
	}
	r.emitRunLocked()
	r.mu.Unlock()

	if err := r.st.Flush(); err != nil {
		r.log("warn", "could not save id map: "+err.Error())
	}
	if len(r.items) > 0 {
		if err := r.st.SaveRun(rec); err != nil {
			r.log("warn", "could not save run history: "+err.Error())
		}
	}
	if suspended && len(restIDs) > 0 {
		a := store.ActiveRun{ID: r.ID, AssetType: r.cfg.AssetType, CreatorType: r.cfg.CreatorType, CreatorID: r.cfg.CreatorID, UserID: r.cfg.UserID, PlaceID: r.cfg.PlaceID, PlaceIDs: r.cfg.PlaceIDs, Remaining: restIDs, Started: r.started}
		if err := r.st.SaveActive(a); err != nil {
			r.log("warn", "could not save the rest of the run: "+err.Error())
		}
	} else if len(waiting) > 0 && r.cfg.AssetType == "Sound" {
		a := store.ActiveRun{ID: r.ID, AssetType: r.cfg.AssetType, CreatorType: r.cfg.CreatorType, CreatorID: r.cfg.CreatorID, UserID: r.cfg.UserID, PlaceID: r.cfg.PlaceID, PlaceIDs: r.cfg.PlaceIDs, Remaining: waiting, Started: r.started, Waiting: true}
		if err := r.st.SaveActive(a); err != nil {
			r.log("warn", "could not save the sounds left for later: "+err.Error())
		}
	} else {
		r.st.ClearActive()
	}
	r.cancel()
	close(r.done)
}
