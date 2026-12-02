<p align="center"><img src="docs/images/logo.png" width="96" alt=""></p>

<h1 align="center">Silk</h1>

<p align="center">Reupload the animations, sounds, meshes and images a Roblox place uses, then swap the new ids back in.</p>

---

Silk comes in two parts:

- **Silk.exe**, a small Windows app that downloads each asset and uploads it again to your account or group through Open Cloud.
- **The Silk plugin** for Roblox Studio, which finds the ids in your place, shows you what it found, and swaps the new ids in as they come back.

Use it on assets you have the rights to, like your own uploads on an old account, a game you took over, or work made for a project you're on.

![Silk setup screen](docs/images/setup.png)

## Download

Get `Silk.exe` from the [latest release](https://github.com/wokealot/Silk/releases/latest). There's nothing to install, just run it. Silk opens in its own window, and when a new version is out you can update with one click from Settings. The Studio plugin updates along with it.

## Setup

Silk walks you through this on its Setup page. Each step ticks itself off when it works.

1. **Connect your Roblox account.** Paste your `.ROBLOSECURITY` cookie. Silk needs it to download assets.
2. **Add an Open Cloud API key** with Assets read and write. One user key also uploads to groups you can create items in, so you don't need a group key.
3. **Install the plugin.** Click Install on the Setup page, then open Silk from the Plugins tab in Studio.

Your cookie and key stay on your PC, encrypted with Windows.

## Using it

1. Open your place in Studio and open the Silk panel.
2. Pick Animation, Sound, Mesh or Image.
3. Click **Reupload all**, or select some instances and click **Reupload selected**.
4. Check the list. Ids you already own, or that aren't the right type, start unchecked.
5. Click **Reupload** and watch it go in the Silk app.

When a run is done you can **retry the ones that failed** or **undo the whole run** from the plugin. Every run is saved in History, where you can search for any old or new id or export a run as JSON.

## What it covers

| Type | Where Silk looks |
| --- | --- |
| Animations | `Animation` |
| Sounds | `Sound` |
| Meshes | `MeshPart`, `SpecialMesh`, `FileMesh`, `CharacterMesh` |
| Images | `Decal`, `Texture`, `ImageLabel`, `ImageButton`, `ParticleEmitter`, `Beam`, `Trail`, mesh textures, `Sky` |

On the Image tab you can pick which kinds to look for: decals, UI images, particles, mesh textures or skies.

It can also look inside scripts, `StringValue`s and number values. You can turn those on or off in the plugin.

## Good to know

- Uploads stay under Roblox's Open Cloud rate limits, so big runs take a while instead of failing.
- Audio has a monthly upload limit. Silk shows how much you've used.
- Silk remembers every id it reuploaded, so the same asset is never uploaded twice. You can clear that in Settings.
- Silk only talks to Roblox and GitHub (for the update check). Nothing else leaves your PC.

## Building from source

You need Go 1.24 or newer.

```sh
go generate ./cmd/silk
go build -ldflags="-H windowsgui" -o Silk.exe ./cmd/silk
```

`go generate` packs the plugin into `cmd/silk/plugin/Silk.rbxmx` and builds the exe icon. The plugin can also be built with Rojo from `plugin/default.project.json`.

Run `go test ./...` before opening a pull request.

## Credits

Silk started as a fork of [kartFr's Asset-Reuploader](https://github.com/kartFr/Asset-Reuploader). The plugin UI uses [Faye](https://github.com/ouw2204/Faye) and [Trove](https://github.com/Sleitnick/RbxUtil).

## License

GPL-3.0, same as the project it's based on. See [LICENSE](LICENSE).
