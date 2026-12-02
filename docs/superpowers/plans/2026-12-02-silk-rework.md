# Silk Rework Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn the Colossium fork into Silk: a Wails v3 desktop app that reuploads Animation, Sound and Mesh assets through Open Cloud without stalling, plus a rewritten Faye-driven Studio plugin that scans, sends and swaps IDs.

**Architecture:** Go app split into a Roblox HTTP layer (fresh request per attempt), per-endpoint rate buckets, a per-item pipeline with skip/cancel/watchdog, a store in `%AppData%\Silk`, a localhost API for the plugin and a Wails frontend. The plugin is a Rojo project with Scanner / Swapper / Link / Ui modules, Faye for reactive visuals and Trove for cleanup.

**Tech Stack:** Go 1.27, Wails v3.0.0, plain HTML/CSS/JS frontend, Luau, Rojo 7.7.0 via Rokit, Wally (Faye `ouw2204/faye@2.5.4`, Trove `sleitnick/trove`).

**Spec:** `docs/superpowers/specs/2026-12-02-silk-rework-design.md`

## Global Constraints

- Module path `github.com/wokealot/Silk`. `go 1.27` in go.mod.
- Names: toolbar, widget and title "Silk". Rojo project "Silk". Binary `Silk.exe`. No Discord links anywhere.
- Keep `LICENSE` (GPL-3.0). The README credits kartFr's Asset-Reuploader.
- Open Cloud limits: create ≤115/min, get operation ≤280/min, per key owner. Never rotate keys or accounts to dodge limits.
- A 429 pauses only the bucket of the endpoint that returned it.
- Group places upload with that group's API key, user places with the user key.
- Audio uploads use Open Cloud (`assetType` `Audio`). The publish.roblox.com path is deleted.
- Content types: Animation `model/x-rbxm`, Mesh `model/x-file-mesh-data`, Audio uses the downloaded file's type (`audio/ogg` / `audio/mpeg` / `audio/wav` / `audio/flac`, sniffed from the first bytes).
- Watchdog: an item with no state change for 3 minutes fails with "stuck at <state>".
- Data dir `%AppData%\Silk` (`os.UserConfigDir()/Silk`). Secrets are encrypted with DPAPI on Windows.
- Default port 38073. Plugin port range 1024–49151.
- Luau: owner's style is mandatory:
  - PascalCase for everything.
  - Typed params with a space before the colon (`Part : BasePart`), tight return types `): string?`.
  - Guard clauses with a blank line after each.
  - No comments. No `_G`.
  - Backtick interpolation, `vector.create`, plain `for _, Item in List do`.
  - Function modules returned with `table.freeze`. Trove instances named `Cleaner`.
  - UI comes from prefabs, not `Instance.new` spam.
  - Player variable named `Player`.
- Commit messages are plain, not AI-sounding.

## Review Focus

1. **The asset owner has no public places and none were added.** Expect the item to fail at once with "no place to download through, add one under Place ids". It must not hang. Test in Task 6.
2. **The cookie expires mid-run.** Expect the run to go to `Paused` with reason "cookie expired". The other items wait. Saving a valid cookie in Settings resumes the run. Test in Task 6.
3. **The plugin disconnects or Studio closes mid-run.** Expect the app to keep going and the results to land in history. A reconnecting plugin asks `after=<last cursor>` and gets only what it missed. Test in Task 7.
4. **A long number in a script isn't an asset, or the same ID appears in many places.** Expect develop info to drop IDs whose type doesn't match, and duplicates to be sent once. Script swaps replace whole-number tokens only. Tests in Task 6 and Task 10.
5. **A group place has no group key saved.** Expect `POST /runs` to return 401 with "add an API key for group <id> in Silk settings", with nothing uploaded. Test in Task 7.

---

## File Structure

```
cmd/silk/main.go                    Wails app entry, wires store, pipeline, server, frontend
cmd/silk/app.go                     Methods bound to the frontend
cmd/silk/frontend/                  index.html, app.css, app.js (embedded)
internal/roblox/client.go           Client, Do(), errors
internal/roblox/users.go            Authenticated()
internal/roblox/develop.go          AssetsInfo()
internal/roblox/assetdelivery.go    Locate()
internal/roblox/games.go            CreatorPlaces()
internal/roblox/opencloud.go        CreateAsset(), GetOperation(), AudioQuota()
internal/limit/bucket.go            Bucket
internal/store/store.go             Settings, History, IDMap
internal/store/secrets_windows.go   DPAPI Protect/Unprotect
internal/store/secrets_other.go     plain fallback (non-Windows dev and tests)
internal/pipeline/pipeline.go       Run, Item, states, events
internal/pipeline/audio.go          sniffAudioType()
internal/server/server.go           plugin HTTP API
plugin/                             Rojo project (see Task 9)
```

Deleted: `internal/app`, `internal/atomicarray`, `internal/color`, `internal/console`, `internal/files`, `internal/retry`, `internal/shardedmap`, `internal/taskqueue`, `internal/roblox/*` (old), `cmd/colossium`, `plugin/src/*` (old), `aftman.toml`, `rsrc_*.syso`, `winres/`, `build/`, `config.ini` handling.

---

### Task 1: Clean slate and rename

**Files:**
- Delete: everything in the "Deleted" list above.
- Modify: `go.mod`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md`, `.gitignore`.
- Create: `rokit.toml`, `selene.toml` (keep `std = "roblox"`).

- [ ] **Step 1:** Delete the old code. Set `module github.com/wokealot/Silk`, `go 1.27`, and drop the go-tty/go-colorable requirements.
- [ ] **Step 2:** Rewrite the README:
  - Silk name and one paragraph on what it does.
  - Supported types: Animation, Sound, Mesh.
  - Setup: install `Silk.exe` and the plugin, then add cookie and keys in Settings.
  - Credit line: "Based on kartFr's Asset-Reuploader (GPL-3.0)."
  - No Discord links and no badges pointing at kartFr's repo.
- [ ] **Step 3:** CONTRIBUTING keeps the build requirements (Go 1.27, Wails v3, Rokit) with no Discord. CHANGELOG gets a new top entry "2.0.0 - Silk", written plainly.
- [ ] **Step 4:** `rokit.toml`: `rojo = "rojo-rbx/rojo@7.7.0"`, `selene = "Kampfkarren/selene@0.28.0"`, `wally = "UpliftGames/wally@0.3.2"`.
- [ ] **Step 5:** Run `grep -rniE "discord|colossium" --exclude-dir=docs .`. Expected: no matches outside `LICENSE` and the README credit line.
- [ ] **Step 6:** Commit `Start Silk: drop old exe and plugin, rename`.

### Task 2: Roblox HTTP client

**Files:** Create `internal/roblox/client.go`, `internal/roblox/users.go`, test `internal/roblox/client_test.go`.

**Interfaces (produces):**
```go
type Client struct { HTTP *http.Client; Hosts Hosts; mu sync.RWMutex; cookie, csrf string; User User }
type Hosts struct { Users, Develop, AssetDelivery, Games, Groups, APIs string } // DefaultHosts() returns real https hosts; tests point them at httptest
type User struct { ID int64; Name, DisplayName string }
type Request struct { Method, URL, ContentType string; Body func() (io.Reader, error); Header http.Header; APIKey string; Cookie bool }
type StatusError struct { Code int; Message string }          // non-2xx, Message from Roblox error JSON when present
type RateLimitError struct { RetryAfter time.Duration }        // 429; Retry-After parsed, default 2s, clamp 1s..2m
var ErrCookieInvalid, ErrAPIKeyInvalid error                   // 401 with Cookie / with APIKey
func New(h Hosts) *Client
func (c *Client) SetCookie(ctx context.Context, cookie string) (User, error) // requires the .ROBLOSECURITY warning prefix, calls Authenticated
func (c *Client) Do(ctx context.Context, r Request) ([]byte, error)          // fresh *http.Request per attempt; one transparent retry on 403 with x-csrf-token
func (c *Client) Authenticated(ctx context.Context, cookie string) (User, error)
```

- [ ] **Step 1: Write failing tests**
  - `TestDoRebuildsBodyOnCSRFRetry`: the server returns 403 + `x-csrf-token: T` once, then 200. Assert the second request body equals the first, has header `x-csrf-token: T`, and has exactly one `.ROBLOSECURITY` cookie.
  - `TestDoRateLimit`: 429 with `Retry-After: 7`. Assert `errors.As` gives `*RateLimitError{RetryAfter: 7s}`.
  - `TestDo401`: with `APIKey` → `ErrAPIKeyInvalid`, with `Cookie` → `ErrCookieInvalid`.
  - `TestStatusErrorMessage`: 400 body `{"errors":[{"message":"bad"}]}` → `StatusError{400,"bad"}`. Also `{"message":"bad2"}` → `"bad2"`.
  - `TestSetCookieNeedsWarning`: a cookie without the warning prefix → error, no request made.
- [ ] **Step 2:** `go test ./internal/roblox/...`. Expected: FAIL (undefined).
- [ ] **Step 3:** Implement. `Do` never reuses an `*http.Request`. Set `User-Agent: RobloxStudio/WinInet` and `x-api-key` when `APIKey != ""`. `HTTP.Timeout` is 30s.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit `Roblox client with per-attempt requests`.

### Task 3: Rate buckets

**Files:** Create `internal/limit/bucket.go`, test `internal/limit/bucket_test.go`.

**Interfaces (produces):**
```go
type Bucket struct { /* evenly spaced tokens, Pause support */ }
func NewBucket(perMinute int) *Bucket
func (b *Bucket) Wait(ctx context.Context) error   // blocks until next slot or ctx done; does NOT hold a lock while sleeping
func (b *Bucket) Pause(d time.Duration)            // pushes next slot to max(next, now+d); repeated pauses do not stack
func (b *Bucket) PausedUntil() time.Time
```

- [ ] **Step 1: Write failing tests**
  - `TestBucketSpacing`: `NewBucket(600)`, 5 waits take ≥ 400ms and < 600ms.
  - `TestPauseDoesNotStack`: `Pause(1s)` called 24 times concurrently. `PausedUntil` is within 1.1s of now.
  - `TestWaitCancel`: a cancelled ctx returns `ctx.Err()` immediately while paused.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement with a mutex that only guards computing the reserved slot. Sleep outside the lock using `time.NewTimer` + `select` on ctx.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `Per-endpoint rate buckets`.

### Task 4: Legacy Roblox endpoints

**Files:** Create `internal/roblox/develop.go`, `assetdelivery.go`, `games.go`, test `internal/roblox/endpoints_test.go`.

**Interfaces (produces):**
```go
type AssetInfo struct { ID int64; Name string; TypeID int32; CreatorType string; CreatorID int64 }
func (c *Client) AssetsInfo(ctx context.Context, ids []int64) ([]AssetInfo, error)         // develop /v1/assets?assetIds=, ≤50 ids, Cookie
type Location struct { AssetID int64; URL string; Error string }
func (c *Client) Locate(ctx context.Context, ids []int64, placeID int64) ([]Location, error) // assetdelivery /v2/assets/batch, ≤50, Roblox-Place-Id header when placeID>0, requestId = strconv(assetID), Cookie
func (c *Client) CreatorPlaces(ctx context.Context, creatorType string, creatorID int64) ([]int64, error) // games v2 users/{id}/games limit=50 or groups/{id}/gamesV2 limit=100, follows nextPageCursor, returns root place ids
func (c *Client) Download(ctx context.Context, url string) ([]byte, error)                   // CDN GET, no cookie
```

- [ ] **Step 1: Write failing tests**
  - `TestLocateMapsByRequestID`: the server returns locations out of order. Assert the result is ordered like the input ids, matched on `requestId`. An entry with errors gets `Error = errors[0].Message`.
  - `TestLocateNoPlaceHeader`: `placeID == 0` sends no `Roblox-Place-Id`.
  - `TestCreatorPlacesPaginates`: two pages via cursor → 3 root place ids.
  - `TestAssetsInfoRejectsOver50`: 51 ids → error, no request.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement each on top of `Do`.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `Asset info, delivery and places endpoints`.

### Task 5: Open Cloud assets

**Files:** Create `internal/roblox/opencloud.go`, test `internal/roblox/opencloud_test.go`.

**Interfaces (produces):**
```go
type CreateRequest struct { AssetType, Name, Description, ContentType string; UserID, GroupID int64; Data []byte }
type Operation struct { Path string; Done bool; AssetID int64; Error string }
func (c *Client) CreateAsset(ctx context.Context, key string, r CreateRequest) (Operation, error) // POST {APIs}/assets/v1/assets multipart: "request" JSON + "fileContent"; body built fresh per attempt from r.Data (no io.Pipe)
func (c *Client) GetOperation(ctx context.Context, key, path string) (Operation, error)        // GET {APIs}/assets/v1/{path}
func (c *Client) AudioQuota(ctx context.Context, key string, userID int64) (used, limit int, err error) // GET {APIs}/cloud/v2/users/{id}/asset-quotas, entry where assetType=="Audio"
var ErrModerated error // operation/create error message contains "moderat" or "inappropriate"
var ErrQuota error     // message contains "quota"
```

- [ ] **Step 1: Write failing tests**
  - `TestCreateAssetMultipart`: the server parses the multipart form. Assert `request` JSON has `assetType`, `displayName`, `creationContext.creator.groupId` (group case) / `userId` (user case), and `fileContent` bytes equal `Data`. The response `{"path":"operations/abc","done":false}` → `Operation{Path:"operations/abc"}`.
  - `TestOperationDoneAssetID`: `{"done":true,"response":{"assetId":"123"}}` → `AssetID 123`. A `response.path` of `"assets/456"` with no assetId → `456`.
  - `TestCreateModerated`: 400 message "Asset name is moderated" → `errors.Is(err, ErrModerated)`.
  - `TestAudioQuota`: a fixture with Audio usage 64 / capacity 100 → `64, 100`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement on `Do` with `APIKey`, `Cookie: false`.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit `Open Cloud create, operations and audio quota`.

### Task 6: Store and pipeline

**Files:** Create `internal/store/store.go`, `secrets_windows.go`, `secrets_other.go`, `internal/pipeline/pipeline.go`, `internal/pipeline/audio.go`. Tests `internal/store/store_test.go`, `internal/pipeline/pipeline_test.go`.

**Interfaces (produces):**
```go
// store
type Settings struct { Port int; Cookie, UserKey string; GroupKeys map[int64]string } // secrets encrypted on disk
type Store struct { Dir string }
func Open(dir string) (*Store, error)
func (s *Store) LoadSettings() (Settings, error); func (s *Store) SaveSettings(Settings) error
func (s *Store) MapGet(oldID int64, target string) (int64, bool)      // target "User:123" / "Group:456"
func (s *Store) MapPut(oldID int64, target string, newID int64) error
func (s *Store) SaveRun(r RunRecord) error; func (s *Store) Runs() ([]RunRecord, error)
type RunRecord struct { ID string; AssetType string; PlaceID int64; Started, Ended time.Time; Pairs []Pair; Failed []Failure }
type Pair struct { OldID, NewID int64 }; type Failure struct { ID int64; Name, Reason string }

// pipeline
type State string // Queued, Info, Locate, Download, Upload, Processing, Done, Failed, Skipped
type Item struct { ID int64; Name string; State State; Reason string; NewID int64; WaitUntil time.Time }
type Event struct { Kind string; Item *Item; Run *RunSnapshot; Log string } // Kind: "item", "run", "log"
type Config struct { AssetType string; IDs []int64; PlaceID int64; CreatorType string; CreatorID int64; PlaceIDs []int64; Key string }
type API interface { // satisfied by *roblox.Client; faked in tests
  AssetsInfo(ctx, []int64) ([]roblox.AssetInfo, error); Locate(ctx, []int64, int64) ([]roblox.Location, error)
  CreatorPlaces(ctx, string, int64) ([]int64, error); Download(ctx, string) ([]byte, error)
  CreateAsset(ctx, string, roblox.CreateRequest) (roblox.Operation, error); GetOperation(ctx, string, string) (roblox.Operation, error) }
type Run struct { ID string; Events <-chan Event /* … */ }
func Start(ctx context.Context, api API, st *store.Store, cfg Config) *Run
func (r *Run) Skip(id int64); func (r *Run) Pause(reason string); func (r *Run) Resume(); func (r *Run) Cancel()
func (r *Run) Results(after int) (pairs []store.Pair, next int, done bool) // cursor over successful pairs
func sniffAudioType(b []byte) string // "audio/ogg" OggS, "audio/flac" fLaC, "audio/wav" RIFF..WAVE, else "audio/mpeg"
```

Flow per run:
1. Dedupe IDs.
2. Map-cache hits become Done immediately.
3. AssetsInfo in chunks of 50. Drop IDs whose `TypeID` isn't the asset type (Animation 24, Audio 3, Mesh 4) and IDs owned by the target creator or by creator ID 1.
4. Group by creator. Place list = request `PlaceID` + `PlaceIDs` + `CreatorPlaces`, tried in order. A place that resolves something moves to the front.
5. Download, then upload.
6. Poll the operation with delays of 1s, 2s, 3s, then every 3s.
7. On a moderated name, retry once as "[Censored]".
8. Buckets: create 115/min, poll 280/min, locate 120/min, info 100/min.
9. At most 16 items in Upload/Processing at a time.

- [ ] **Step 1: Write failing tests** (fake `API`, `t.TempDir()` store)
  - `TestStoreRoundTrip`: settings round-trip. The secrets file on disk doesn't contain the cookie text.
  - `TestHappyPath`: 3 animations upload → 3 Done, `Results(0)` has 3 pairs, map cache filled.
  - `TestCacheHitSkipsAPI`: a pre-filled map → Done with zero CreateAsset calls.
  - `TestDropsWrongTypeAndDupes`: ids `[5,5,6]` where 6 is TypeID 3 on an Animation run → one Locate call with `[5]`.
  - `TestNoPlaceFailsFast` (Review Focus 1): CreatorPlaces empty, Locate errors → Failed within 1s, reason contains "no place to download through".
  - `TestCookieExpiredPauses` (Review Focus 2): Locate returns `ErrCookieInvalid` → run state Paused, reason "cookie expired". After `Resume()` the item completes.
  - `TestRateLimitPausesOnlyCreate`: CreateAsset returns `RateLimitError{3s}` once. Assert the poll bucket isn't paused and the item finishes.
  - `TestSkip`: an item whose GetOperation never finishes. `Skip(id)` → Skipped, run completes.
  - `TestWatchdog`: watchdog duration overridable in tests (unexported var). Set to 200ms → a stuck item fails "stuck at Processing".
  - `TestModeratedRetriesCensored`: first create `ErrModerated`, second request name `"[Censored]"`.
  - `TestSniffAudio`: magic bytes for all four types.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement store, then pipeline. DPAPI via `golang.org/x/sys/windows` `CryptProtectData`/`CryptUnprotectData`. `secrets_other.go` base64-wraps with build tag `!windows`.
- [ ] **Step 4:** Run `go test -race ./internal/...`. Expected: PASS with no race reports.
- [ ] **Step 5:** Commit `Store and reupload pipeline`.

### Task 7: Plugin HTTP API

**Files:** Create `internal/server/server.go`, test `internal/server/server_test.go`.

**Interfaces:**
- Consumes: `pipeline.Start`, `Run.Results`, `store.Settings`.
- Produces:
```go
type Server struct { /* holds current run under a mutex */ }
func New(st *store.Store, api pipeline.API, version string, onRun func(*pipeline.Run)) *Server
func (s *Server) Handler() http.Handler
// GET  /status                      -> {"version","user":{"id","name"},"ready":bool,"reason":string,"run":{"id","state"}|null}
// POST /runs  {assetType,ids,placeId,creatorId,isGroup,placeIds,pluginVersion} -> 200 {"id"} | 409 version | 503 busy | 401 {"reason"}
// GET  /runs/{id}/results?after=N   -> {"pairs":[{"oldId","newId"}],"next":N,"done":bool,"state":string}
```

- [ ] **Step 1: Write failing tests**
  - `TestStartAndPollCursor` (Review Focus 3): start a run on a fake API. Poll `after=0`, then `after=next`. The second poll returns only new pairs, and polling the same cursor twice returns the same pairs.
  - `TestBusy`: a second POST while running → 503.
  - `TestVersionMismatch`: a different `pluginVersion` → 409.
  - `TestGroupKeyMissing` (Review Focus 5): `isGroup` true with no key for that group → 401 with reason `"add an API key for group 456 in Silk settings"`, and the fake API saw zero calls.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement with `http.ServeMux` method patterns. Listen only on `127.0.0.1`.
- [ ] **Step 4:** Run `go test -race ./internal/server/`. Expected: PASS.
- [ ] **Step 5:** Commit `Localhost API for the plugin`.

### Task 8: Wails app and frontend

**Files:** Create `cmd/silk/main.go`, `cmd/silk/app.go`, `cmd/silk/frontend/index.html`, `app.css`, `app.js`, `build/` (generated by `wails3 init`, trimmed). Modify `.github/workflows/release.yml`.

**Interfaces:**
- Consumes: everything above.
- Produces (bound to JS):
```go
type App struct{ /* store, client, server, current run */ }
func (a *App) GetSettings() SettingsView            // keys masked except last 4
func (a *App) SaveCookie(c string) (roblox.User, error)
func (a *App) SaveUserKey(k string) error           // validated with AudioQuota
func (a *App) SaveGroupKey(groupID int64, k string) error
func (a *App) RemoveGroupKey(groupID int64) error
func (a *App) SetPort(p int) error                  // 1024..49151, restarts listener
func (a *App) Skip(id int64); func (a *App) Pause(); func (a *App) Resume(); func (a *App) Cancel()
func (a *App) Runs() []store.RunRecord
func (a *App) ExportRun(id string) (string, error)  // save dialog, writes [{"oldId","newId"}]
// events emitted: "silk:item", "silk:run", "silk:log"
```

- [ ] **Step 1:** Scaffold with `wails3 init -n silk -t vanilla`, then move into `cmd/silk`. Pin `github.com/wailsapp/wails/v3 v3.0.0`.
- [ ] **Step 2:** Build the views from the approved mockup:
  - Sidebar with Run / History / Settings, account, and audio quota.
  - Run view: progress bar, counts, rate-limit pill driven by `WaitUntil`, in-flight list with Skip, colored log capped at 2000 lines, Pause / Cancel.
  - Light/dark via `prefers-color-scheme`.
  - The window title is "Silk".
- [ ] **Step 3:** Run `GOOS=windows GOARCH=amd64 wails3 build`. Expected: `bin/silk.exe` exists. Rename the output to `Silk.exe` in the Taskfile.
- [ ] **Step 4:** Smoke test on the owner's PC:
  - Launch, save cookie and key.
  - `curl http://127.0.0.1:38073/status` shows `ready: true`.
- [ ] **Step 5:** Update `release.yml`:
  - Go 1.27, install `wails3@v3.0.0`, `wails3 build` on windows-latest, upload `Silk-<version>-windows-x86_64.zip`.
  - The plugin job runs Rokit + `wally install` + `rojo build plugin -o Silk.rbxm`.
- [ ] **Step 6:** Commit `Silk desktop app`.

### Task 9: Plugin scaffold

**Files:** Create `plugin/default.project.json`, `plugin/wally.toml`, `plugin/src/init.server.luau`, `plugin/src/Version.txt` (`2.0.0`), `development.project.json` (rename the tree to Silk).

- [ ] **Step 1:** Add `wally.toml` dependencies `Faye = "ouw2204/faye@2.5.4"` and `Trove = "sleitnick/trove@1.5.1"` (use the latest Trove version at install time). Run `wally install` and map `Packages` into the project tree beside `src`.
- [ ] **Step 2:** In `init.server.luau`:
  - Return early unless `RunService:IsEdit()`.
  - Create toolbar "Silk", button "Silk", and widget id `"Silk"` titled "Silk".
  - Make the `Cleaner` and `Plugin.Unloading:Once` destroy it.
  - Require `Ui` and pass `Plugin`, `Widget`, `Cleaner`, and Faye's `Thread`.
- [ ] **Step 3:** Run `rojo build plugin -o Silk.rbxm`. Expected: builds with no errors. `selene plugin/src` reports no errors.
- [ ] **Step 4:** Commit `Plugin scaffold with Faye and Trove`.

### Task 10: Scanner and Swapper

**Files:** Create `plugin/src/Scanner.luau`, `plugin/src/Swapper.luau`. Test fixtures in `plugin_tests/` (keep the existing ones, add a MeshPart fixture).

**Interfaces (produces):**
```luau
export type Sources = { Scripts: boolean, Strings: boolean, Numbers: boolean }
export type Found = { [number]: { Instance } }
Scanner.Scan(AssetType : "Animation" | "Sound" | "Mesh", Roots : { Instance }, Sources : Sources): Found
Scanner.Count(Found : Found): number
Swapper.Swap(Found : Found, Pairs : { { OldId: number, NewId: number } }): number   -- returns instances changed; yields across frames
```

Rules:
- An ID is a 7–15 digit whole number.
- Property getters:
  - Animation: `AnimationId`
  - Sound: `SoundId`
  - Mesh: `SpecialMesh.MeshId`, `MeshPart.MeshId`, `CharacterMesh.MeshId`
  - Plus StringValue / NumberValue / IntValue and script source when enabled.
- Swaps:
  - Strings swap whole tokens using the `%f[%d]Old%f[%D]` frontier pattern.
  - Scripts swap via `ScriptEditorService:UpdateSourceAsync`.
  - MeshParts swap via `AssetService:CreateMeshPartAsync(Content.fromAssetId(NewId), { CollisionFidelity = Old.CollisionFidelity, RenderFidelity = Old.RenderFidelity })` then `Old:ApplyMesh(Temp)` then `Temp:Destroy()`.
  - `task.wait()` every 50 swaps.

- [ ] **Step 1:** Build a fixture place: sync `development.project.json` into the owner's Studio, or insert the fixtures via the Studio connection.
- [ ] **Step 2:** Write `plugin_tests/Run.luau`, a Studio command-bar script that asserts:
  - Scan finds the Animation fixture id, the StringValue id, and the script id. It doesn't find the 6-digit number in the script.
  - Swap changes `AnimationId` to the new id. In `"local A = 12345678 local B = 123456789"`, a swap of 12345678 leaves 123456789 untouched.
  - After a MeshPart swap, the part is the same instance and its children and Name are unchanged.
- [ ] **Step 3:** Run it through the Studio connection (`execute_luau`). Expected: FAIL (modules missing).
- [ ] **Step 4:** Implement both modules in the owner's style.
- [ ] **Step 5:** Re-run. Expected: all asserts pass and the output prints `Silk tests passed`.
- [ ] **Step 6:** Commit `Scanner and Swapper`.

### Task 11: Link

**Files:** Create `plugin/src/Link.luau`.

**Interfaces (produces):**
```luau
export type Status = { Connected: boolean, Ready: boolean, Reason: string?, User: string? }
Link.new(Port : number, Cleaner : Trove): Link
Link:OnStatus(Callback : (Status) -> ())
Link:Start(Body : { [string]: any }): (boolean, string?)            -- POST /runs; maps 409/503/401 to the server's reason text
Link:Follow(RunId : string, OnPairs : ({ any }) -> (), OnDone : () -> ())  -- polls results?after=Cursor every 1s; survives a missed poll
Link:Stop()                                                         -- task.cancel on its threads
```

- [ ] **Step 1:** Implement with `HttpService:RequestAsync`.
  - Status heartbeat every 1s via `task.delay`.
  - Keep `Cursor` across disconnects so reconnecting resumes (Review Focus 3).
- [ ] **Step 2:** Verify against a running Silk.exe through the Studio connection:
  - `Link:Start` with 3 known animation ids returns true.
  - `Follow` delivers 3 pairs, then OnDone.
  - Stop Silk mid-run and restart it: the status flips to disconnected and back, and polling resumes from the same cursor.
- [ ] **Step 3:** Commit `Link to the Silk app`.

### Task 12: Plugin UI

**Files:** Create `plugin/src/Ui/init.luau`, `plugin/src/Ui/Theme.luau`, `plugin/src/Ui/Prefabs.rbxmx`.

- [ ] **Step 1:** Build the panel prefab in Studio through the Studio connection to match the approved mockup:
  - header with status dot
  - type switch
  - three count tiles
  - "search in" toggles
  - place ID list with input
  - two buttons
  - swap progress
  - Save it as `Prefabs.rbxmx`.
- [ ] **Step 2:** `Theme.luau` holds the light and dark palettes matching the app. It follows `settings().Studio.ThemeChanged`.
- [ ] **Step 3:** In `Ui/init.luau`, wire the state with `Thread:Value` and `Thread:Reactive`:
  - AssetType, Found counts, Status, Progress.
  - Spring the switch highlight, toggles, status dot, and progress fill.
  - Persist the toggles and place IDs with `Plugin:SetSetting`.
  - Place IDs are validated with `MarketplaceService:GetProductInfoAsync` (AssetTypeId 9).
  - Reupload sends `Scanner` results through `Link:Start`, then `Swapper.Swap` on each batch of pairs.
- [ ] **Step 4:** Verify in Studio:
  - The panel opens and the switch animates.
  - Light and dark both read correctly.
  - "Reupload all" on the fixture place swaps IDs and the progress reaches the total.
  - Nothing prints errors.
- [ ] **Step 5:** Commit `Plugin UI`.

### Task 13: Final check

- [ ] **Step 1:** Run `go vet ./... && go test -race ./...`. Expected: all pass.
- [ ] **Step 2:** Run a full run on the owner's PC against a real place with animations, sounds and meshes. Expected: no item sits in one state past the watchdog, and rate-limit pills appear and clear.
- [ ] **Step 3:** Commit `Silk 2.0.0`.
