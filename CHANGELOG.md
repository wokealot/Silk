# 2.3.1

- The plugin only talks to Silk while its panel is open. With the panel closed it doesn't connect, scan the place or print anything. A run you already started keeps going.
- Opening the panel shows "Connecting" instead of "Silk isn't running" until Silk answers.
- Fixed the misplaced dot next to "skipped" in the app.

# 2.3.0

- Fixed checks getting stuck near the end. A batch where none of the ids were real assets made Silk ask Roblox the same thing until it timed out.
- Cancel stops a check right away, in the plugin and in Silk.
- Checks look up several batches at once, so first checks of a place finish sooner.
- Silk answers the plugin as soon as it opens instead of signing in to Roblox first. If the internet is down when it starts, it keeps retrying the sign-in instead of needing a restart.
- When another plugin is clogging Studio's local requests, the plugin says so instead of claiming Silk isn't running, and connects by itself once they get through.
- A slow answer from Silk no longer shows as "Silk isn't running", and the request isn't sent twice.
- Changing the port in Settings updates the plugin too.
- Pictures upload directly as images instead of going through a decal first, which saves several requests per picture.
- Large uploads and downloads get more time before Silk gives up on them.
- One rate limit from Roblox no longer slows a run down many times over.
- Saving a new API key during a run uses it for the rest of that run.
- An upload that finishes without a new id counts as failed instead of swapping in id 0.
- Swapping ids in scripts can't replace an id that was just swapped in.
- Settings that can't be read are no longer overwritten, so saved accounts aren't lost.
- Fixed the Resume button, a wrong total on the dashboard, and profile pictures that never loaded after one failure.

# 2.2.4

- Big runs are faster: Silk saves its id list about once a second instead of after every asset.
- The dashboard no longer re-reads every past run from disk each time it refreshes.
- Silk forgets finished runs it no longer needs instead of keeping them in memory.
- The plugin no longer rescans the place over and over while a run is swapping ids.

# 2.2.3

- Fixed the plugin saying "Silk isn't running" on newer Studio versions. Studio now refuses requests to 127.0.0.1, so the plugin talks to Silk over localhost instead.
- Fixed "Undo an earlier run" failing with a version mismatch message.
- When Studio blocks the plugin from reaching Silk, the plugin says so and prints the real reason in the Output window.

# 2.2.2

- Fixed the Silk window and Silk.exe still showing the old black icon after updating.
- The window icon is sharp in the taskbar instead of blurry.

# 2.2.1

- The plugin shows its version next to the name, and warns when Silk is on a different version.
- Clearer message when Silk and the plugin don't match.
- Buttons and cards no longer turn blurry when you hover them, in the app and the plugin.
- The audio quota bar in Settings no longer looks like a warning, and its numbers have commas.
- New red icon.
- Pick an accent color in Settings: red (default), mono, blue, purple or pink. The plugin follows it.

# 2.2.0

- Silk can keep more than one Roblox account. Click your name in the bottom left to switch or add one.
- Undo works for earlier runs too, even after closing Studio. Press "Undo an earlier run" in the plugin and pick one.
- Fixed MeshParts losing their texture when their mesh was reuploaded. Size and double-sided are kept too.
- If a mesh swap ever changes a part's texture or size, the run stops and the plugin shows that part so you can see it.
- The toggles in the plugin no longer grow when you hover them.
- Images now also cover SurfaceAppearance, MaterialVariant, ScrollingFrame, clothing templates and tool icons.
- Numbers in scripts on lines about user, place, group, badge, gamepass or product ids are left alone.
- If an asset Silk uploaded before was deleted, it is uploaded again instead of reusing the dead id.
- The plugin says how many instances it couldn't change, and warns when the upload target doesn't own the place.
- Image uploads waiting on Roblox no longer hold up the rest of the queue.

# 2.1.0

- Added a Cancel button to the plugin. It stops a check or a running reupload.
- Removed the review step. Reupload now checks and uploads straight away.
- Removed "Retry failed" and "Show swapped" from the plugin. Pressing Reupload again retries anything that failed.

# 2.0.4

- The first check of a place is much faster. Numbers that are not real asset ids are dropped in one request instead of being hunted down one by one, and lookups no longer wait between requests.

# 2.0.3

- Fixed the plugin erroring on load ("table index is nil") in 2.0.1 and 2.0.2, which broke the panel.

# 2.0.2

- Fixed the update popup saying "Silk undefined is out", and the What's new button not opening.
- Silk no longer offers an update while that version is still being built, which caused "this release has no Silk.exe".

# 2.0.1

- Fixed the plugin sitting on "Checking" for minutes. Silk now remembers what each id is, so a place is only looked up once, and runs reuse it too.
- Checking shows progress ("Checking animations 50 / 125") and no longer gives up on very large places.
- Each type only lists its own ids. Numbers from scripts that aren't animations (or sounds, meshes, images) are left out instead of showing as "Wrong type", and the count tiles stop counting them once Silk knows what they are.
- Problems show in red and say what to do. Failed uploads say why right in the plugin, like "3 failed: 2× roblox moderated it".
- The review list shows at most 300 rows so huge places don't lag Studio.
- Silk keeps its log between starts.

# 2.0.0

A big rework of the app and the plugin.

App
- New dashboard: uploads per type, a 30 day chart, your sound quota with the reset date, recent runs and all time totals.
- Warns you when you're close to the monthly sound cap.
- Runs that got cut off can be resumed from the dashboard.
- Sounds that don't fit in your monthly quota wait on the dashboard, ready to upload once it resets.
- Retry failed uploads straight from the app.
- Windows notification when a run finishes while you're in another window.
- One click updates from the button under the logo, and the version shows next to the name.
- Closing the window during a run puts Silk in the tray until the run finishes, then it quits. Click the icon to reopen it, or right click to stop and quit (the run can be resumed later). With no run going, closing just closes.
- Shows time left, and progress on the taskbar icon.
- Failures say why in plain words, and when retrying won't help.
- Search the log, expand history runs to see their ids, export and import id memory.
- Settings moved to the gear next to your name.

Plugin
- Reupload everything does animations, sounds, meshes and images in one go.
- Pick who the uploads go to: the place owner, you, or one of your groups.
- Asks before a run would go over your sound uploads, uploads what fits, and saves the rest in Silk for after the reset.
- Undo reverts everything from the last reupload, including all four types from Reupload everything.
- The panel's tab shows progress, so you can see it while it's docked behind another tab.
- Shows time left while reuploading.
- Show swapped lists every instance that got a new id. Click one to select it.

# 1.1.3

- Updating no longer leaves the old window open. The same window reloads into the new version.
- What's new opens the release page in your browser.

# 1.1.2

- Fixed getting rate limited over and over. Silk now slows down after a limit instead of retrying at full speed.
- Checks for updates more often, and whenever you open Silk or Settings.

# 1.1.1

- Reupload all now goes straight to uploading. Assets you already own, wrong types and broken ids are skipped for you.
- Turn on "Review before uploading" in the plugin if you want to pick ids by hand first.
- Fixed tags getting cut off in the review list.

# 1.1.0

Renamed to Silk and rebuilt both halves.

App
- New desktop window replaces the console. Dashboard shows every asset's step, rate limit waits, and lets you pause, cancel or skip a stuck asset.
- Setup page walks you through the cookie, API key and plugin install, and ticks each step off when it works.
- Uploads stay under Open Cloud's limits instead of hitting 429 over and over, which is what made runs look stuck.
- Sounds now upload through Open Cloud. Animations and meshes already did.
- Images and decals can be reuploaded now.
- One user API key covers your account and the groups you can create items in.
- Invalid ids no longer fail the whole batch around them.
- Cookie and key are saved encrypted. Past runs are kept in History, which you can search by id, export or clear.
- Assets that were already reuploaded are swapped instantly on later runs.
- Click a row in the log to copy the new id. A Windows notification shows when a run finishes in the background.
- Updates itself: when a new version is out, click Update now and Silk downloads it, checks it, restarts and refreshes the Studio plugin. Opening a newer Silk also replaces one that's already running.
- Fixed retries sending empty bodies, the censored audio retry uploading nothing, a crash in the sound path, creator games only reading the first page, and the timer running after a run ended.

Plugin
- Rewritten from scratch with a new panel. Follows Studio light and dark.
- Image tab has filters for decals, UI images, particles, mesh textures and skies, so you only reupload the kinds you want.
- Shows what it found before uploading. Ids you own, or of the wrong type, start unchecked.
- Retry failed and Undo last run buttons.
- Scans the place once in the background, so switching tabs is instant.
- Clear messages when something's wrong, like HTTP requests being off or Silk not running, with details in the Output window.
- Reads and writes Roblox's new Content properties (ImageContent, MeshContent and others), falling back to the old Id properties.
- Mesh parts are swapped in place with ApplyMesh, so children, joints and properties are kept.
- Removed the old theme system and the Discord links.

---

Everything below is from kartFr's Asset-Reuploader, which Silk is based on.

# [1.4.1](https://github.com/kartFr/Asset-Reuploader/releases/tag/1.4.1) - September 15th, 2025
- Got rid of atomic writing (very naive to put that in lmaooo)
- (actually) Fixed mesh changing colors.
- Fixed case in animations where if the owner had a place it wouldn't look at the place list. (oops)

Okay pls read this...
Spoofing has to be different now, due to roblox updates its no longer as simple as getting it from thin air.
We now HAVE to provide a place id with the animation, which in some cases is fine if its from a public game.
If its from a private game you guys will have to provide the ID under filter. 
Keep in mind that asset permission is based off universe the universe. But the api itself is based off places, so you only have to provide 1 place from that universe.

# [1.4.0](https://github.com/kartFr/Asset-Reuploader/releases/tag/1.4.0) - August 6th, 2025

- Changed it so writing to files is now atomic. ([#58](https://github.com/kartFr/Asset-Reuploader/pull/58))
- Fixed saving cookie for mac users. ([#27](https://github.com/kartFr/Asset-Reuploader/pull/27))
- Fixed reupload filter not taking into account whether it was reuploading to a group or user. ([#51](https://github.com/kartFr/Asset-Reuploader/pull/51))
- Fixed rate limit window going into the negatives when resetting. ([#53](https://github.com/kartFr/Asset-Reuploader/pull/53))
- Fixed default config not getting set if it failed to read the config file. ([#57](https://github.com/kartFr/Asset-Reuploader/pull/57))
- Fixed mesh changing colors. ([#71](https://github.com/kartFr/Asset-Reuploader/pull/71))
- Fixed animation spoofing and made place id input a global setting. ([#73](https://github.com/kartFr/Asset-Reuploader/pull/73))

Place ids do not affect mesh ids yet, hopefully this is fine.

### Accessibility changes ([#46](https://github.com/kartFr/Asset-Reuploader/pull/46))

- Added port to startup message.
- Added message to tell user you can rerun without restarting when finished reuploading.
- Added a + button to text input to make it more accessible.
- Changed default port from `61048` to `38073`
- Changed valid port range from `2049-65535` to `1024-49151`
- Fixed stats displaying on failure to start reuploading.
- Fixed notification header being tiny.

### Mesh fixes ([#55](https://github.com/kartFr/Asset-Reuploader/pull/55))

- Changed error handling, should properly handle errors for transferring attributes, tags, and children.
- Fixed sandbox not enabled error message.
- Fixed reuploading meshes not changing joints. (this will be laggy for now, performance improvements will come in v2.0.0 as code needs a big revamp in some areas for this)
- Fixed reuploading trying to reparent touch interests.

# [1.3.1](https://github.com/kartFr/Asset-Reuploader/releases/tag/1.3.1) - April 27th, 2025

- Changed client timeout from `15s` to `30s` ([#24](https://github.com/kartFr/Asset-Reuploader/pull/24))

# [1.3.0](https://github.com/kartFr/Asset-Reuploader/releases/tag/1.3.0) - April 27th, 2025

- Added a changelog. Adds changelog to releases ([#16](https://github.com/kartFr/Asset-Reuploader/pull/16))

## Executable

- Added fixed window limiter instead of naively sleeping. (big change very good for reuploading 😇) ([#18](https://github.com/kartFr/Asset-Reuploader/pull/18))
- Fixed `ErrNoCreateItemPermission` saying `permissios` instead of `permission`. ([#19](https://github.com/kartFr/Asset-Reuploader/pull/19))
- Fixed blank error messages ([#21](https://github.com/kartFr/Asset-Reuploader/pull/21))

## Plugin 1.2.1

- Changed audio tip to be more clear ([#10](https://github.com/kartFr/Asset-Reuploader/pull/10))
- Fixed tip bar theme not updating

# [1.2.0](https://github.com/kartFr/Asset-Reuploader/releases/tag/1.2.0) - April 18th, 2025

## Executable

- Changed client context timeout from `10s` to `15s`
- Added ratelimit to reuploading animations. ([#5](https://github.com/kartFr/Asset-Reuploader/pull/5))
- Added micro optimizations that nobody will ever notice.

## Plugin 1.2.0

- Added notification border
- Some other stuff nobody will ever care about (me fr)
- lmk if you read this :p

### Theme changes

- Changed `Foreground` to `MainBackground`
- Added Background image
- Added Text size

# [1.1.0](https://github.com/kartFr/Asset-Reuploader/releases/tag/1.1.0) - April 16th, 2025

## Executable

- Added `Unauthorized` status on sound and mesh reupload requests to provide proper warnings for the plugin.
- Added an editable configuration file.
- Changed client context timeout increased `5s-10s`
- Changed group error messages to be clearer.
- Fixed issue where reuploading wasn't happening in goroutines.

## Plugin 1.1.0

- Changed IDs to replace on new threads.
- Changed Input element to it's own class.
- Added preloading for theme assets.
- Fixed reuploaded selected using filter options. ([#3](https://github.com/kartFr/Asset-Reuploader/pull/3))

# [1.0.0](https://github.com/kartFr/Asset-Reuploader/releases/tag/1.0.0) - April 12th, 2025

Initial release
