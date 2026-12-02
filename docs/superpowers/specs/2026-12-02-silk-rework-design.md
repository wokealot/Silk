# Silk rework design

Date: 2026-12-02

## Why

Silk is a fork of kartFr's Asset-Reuploader (Colossium): a Go executable plus a Roblox Studio plugin that reuploads animations, sounds and meshes a place uses but doesn't own, then swaps the new IDs back into the place. Nothing is outright broken, but the code hasn't been touched in months, several Roblox APIs have moved on, and runs sometimes sit "stuck" on one animation. The owner wants it renamed to Silk, rid of the Discord invites, brought fully up to date, turned into a nicer desktop app, and the plugin remade with good visuals.

Intended use: assets the user has the rights to use (their own old uploads, games they've taken over, work made for projects they're on).

## Goals

- Rename everything to Silk, remove every Discord invite.
- Replace the console exe with a small desktop app (Wails v3) that shows exactly what each asset is doing.
- Fix the hang: stay under Roblox's Open Cloud limits instead of fighting them, and never let one asset stall a run.
- Fix the real bugs found in review (listed below).
- Move Sound uploads to Open Cloud. Animation and Mesh stay on Open Cloud.
- Remake the plugin from scratch in the owner's Luau style, with Faye for visuals, following the app's look and Studio light/dark.

## Non-goals (this round)

- Images/decals, video, and other new asset types. Planned for later, after the app and plugin are done.
- SurfaceAppearance (plugins can't write its maps anyway).
- macOS/Linux builds. Windows first. The Go code stays portable, so other platforms can come later.
- Custom plugin themes. Dropped.

## Anti-goals

- Getting around Roblox rate limits or quotas through account or key rotation. Silk paces itself under the published limits.
- A plugin that freezes Studio while swapping IDs.
- Mid-run console prompts that look like a hang.

## Constraints (checked Dec 2026)

- Open Cloud Assets API: create asset 120/min, get operation 300/min, both per API key owner. API key auth only, no cookie.
- A user-owned API key can't manage group assets. Group places need a group-owned key.
- Open Cloud audio quota: 100 uploads/month if ID-verified, 10 if not. 7 minutes max.
- Open Cloud mesh upload only accepts content downloaded from the asset delivery API.
- Downloads still go through `assetdelivery.roblox.com/v2/assets/batch` with the cookie and a `Roblox-Place-Id` from a place in the asset owner's universe (the existing "place list" method).
- Asset info still comes from `develop.roblox.com/v1/assets?assetIds=` (cookie). Batches of 50.
- License: the original is GPL-3.0. Keep `LICENSE`, credit kartFr in the README, and Silk stays GPL if shared.
- Faye has no license file. Fine for personal use; ask the author before sharing Silk publicly.
- Tooling: Go 1.27, Wails v3.0.0, Rokit + Rojo 7.7.0, Wally (Faye `ouw2204/faye@2.5.4`, Trove).

## Approaches considered

**App shell**
1. Keep the console, clean it up. Least work, but cookie/key prompts stay clunky and hangs stay opaque.
2. **Wails v3 desktop app (picked).** One `Silk.exe` with a real window, live per-asset status, and Pause/Cancel/Skip. Uses WebView2, which ships with Windows 10/11.
3. Exe serves a dashboard to the browser. No framework, but it lives in a tab.

**Plugin**
1. Patch the existing plugin. Keeps the `_G` hacks, the theme system and the old UI library.
2. **Rewrite from scratch with Faye (picked).** Owner's style, Tingv2-style reactive state with springs.

**MeshPart swapping**
1. Old way: build a new MeshPart, copy every property via an API dump, move children, rewire joints by scanning the whole game. Slow and fragile.
2. **`AssetService:CreateMeshPartAsync` + `MeshPart:ApplyMesh` (picked).** Swaps the mesh, texture and collision in place. The instance, its children, joints and properties are never touched.

## Bugs being fixed

- Requests are built once and reused across retries. POST bodies are empty on retry, and `.ROBLOSECURITY` cookies stack up. Fix: build a fresh request per attempt.
- The audio "[Censored]" retry uploads an empty file (buffer drained).
- Sound path dereferences a nil place cache on error, and its leftover-error loop indexes the wrong slice.
- Router state (`busy`, `finished`, `exportJSON`) is shared between goroutines with no lock. Export rewrites the whole file per ID, and a failed write calls `log.Fatal`.
- An Open Cloud 401 means a bad API key, but the old code asks for a new cookie, so it loops.
- The animation queue starts 420 uploads/min against a 120/min limit. Every worker freezes on each 429 (the "stuck" feeling). The poll loop's `i--` on 429 can spin for a very long time.
- `io.Pipe` writer goroutine leaks if the request fails before the body is read.
- Creator game lists only read the first page (groups 100, users 50).
- Plugin: `Connection:Destroy` yields the caller (`coroutine.yield`) instead of cancelling. `_G.getPlaceList` hack. Joint rescan per MeshPart. Version check against kartFr's published asset.

## The app (Go, Wails v3)

Layout (module `github.com/wokealot/Silk`):

- `cmd/silk` - Wails entry point.
- `internal/roblox` - HTTP client. Fresh request per attempt, cookie and CSRF handling, typed errors.
  - `assetdelivery`: batch locate.
  - `develop`: asset info.
  - `games`: paginated creator games.
  - `groups`: membership.
  - `opencloud`: create asset, get operation, asset quotas.
- `internal/limit` - One token bucket per endpoint:
  - create: ~115/min per key owner
  - poll: ~280/min per key owner
  - downloads and info: their own buckets
  - A 429's `Retry-After` pauses only that endpoint's bucket, never every worker.
- `internal/pipeline` - A run is a list of items. Each item moves through: Info → Locate → Download → Upload → Processing → Done | Failed | Skipped.
  - Downloads run ahead of upload slots.
  - Each item has its own `context`, so Skip cancels just it. Cancel stops the run.
  - Watchdog: an item with no progress for 3 minutes fails with the last state as the reason.
- `internal/store` - In `%AppData%\Silk`:
  - `settings.json` (port, defaults)
  - secrets (cookie, user API key, group API keys keyed by group ID) encrypted with Windows DPAPI
  - `history/` one JSON file per run (replaces "export JSON")
  - `map.json`: old→new ID cache keyed by `(oldId, target creator)`. Already-reuploaded IDs are answered instantly with no API calls.
- `internal/server` - Localhost API for the plugin (default port 38073):
  - `GET /status` - app version, signed-in account, ready or not, active run
  - `POST /runs` - start a run (`assetType`, `ids`, `placeId`, `creatorId`, `isGroup`, `placeIds`, `pluginVersion`)
  - `GET /runs/{id}/results?after=N` - pairs past cursor N, plus run state. Not destructive, so polling can't lose results.
  - 409 on version mismatch, 503 when a run is already going, 401 with a reason when keys or cookie are missing.
- Frontend: plain HTML/CSS/JS embedded in the exe, no Node project. Talks to Go through Wails bindings and events. Follows Windows light/dark.
  - **Run**: progress, counts, rate-limit pill, in-flight list with Skip, colored log, Pause/Cancel.
  - **History**: past runs, open the pairs, copy or export them.
  - **Settings**: cookie, user key, group keys, port. Validates each one on save. Shows account and audio quota.

Upload routing: user places use the user key. Group places use that group's key, and the app asks for one if it's missing before the run starts.

## The plugin (Luau)

- Built with Rojo 7.7 (Rokit). Packages through Wally: Faye, Trove.
- Style: the owner's rules.
  - PascalCase everything, typed params with a space before the colon, guard clauses.
  - `Cleaner` (Trove) for cleanup, `table.freeze` on function modules.
  - No comments, no `_G`, backtick strings, `vector.create`.
  - UI from prefabs (`.rbxmx` in the repo, authored in Studio) driven by Faye `Thread:Value` / `Thread:Reactive` with springs.
- Modules:
  - `Scanner` - finds IDs per enabled source. Properties: `AnimationId`, `SoundId`, `MeshId` for SpecialMesh and MeshPart, `CharacterMesh.MeshId`, plus String/Number/Int values and script source (whole-number tokens only).
  - `Swapper` - writes new IDs.
    - Scripts go through `ScriptEditorService:UpdateSourceAsync`.
    - MeshParts use `CreateMeshPartAsync(Content.fromAssetId(NewId))`, then `Old:ApplyMesh(Temp)`, then `Temp:Destroy()`.
    - Swaps are spread across frames so Studio doesn't freeze.
  - `Link` - talks to the app: status heartbeat every 1s, start run, cursor-based result polling, clean stop with `task.cancel`.
  - `Ui` - the panel from the mockup:
    - header with connection dot
    - Animation / Sound / Mesh switch
    - found counts (total, not yours, in scripts)
    - "search in" toggles
    - place ID list with names
    - Reupload all / Reupload selected
    - swap progress bar
    - Follows Studio light/dark (`settings().Studio.Theme`) and matches the app's colors.
- Settings saved per plugin: port, toggles, place IDs.

## Rename and cleanup

- Names: toolbar, widget and title "Silk". Rojo project "Silk". Binary `Silk.exe`.
- Remove Discord lines from the exe, README and CONTRIBUTING. README credits kartFr's original.
- Delete: the old console code, `UiLibrary` and themes, `ApiDump`, aftman.

## Left to the builder

- Exact spring tuning and prefab layout details, within the mockup.
- Frontend file split and CSS details, within the mockup.
- Exact bucket numbers within the stated limits, and retry delays.
- Whether the map cache is one file or split per creator.
