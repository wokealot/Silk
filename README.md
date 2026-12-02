<p align="center"><img src="docs/images/logo.png" width="96" alt=""></p>

<h1 align="center">Silk</h1>

<p align="center">Reupload animations, sounds, meshes and images in Roblox.</p>

<p align="center"><a href="https://github.com/wokealot/Silk/releases/latest"><b>Download Silk.exe</b></a></p>

---

![Silk dashboard](docs/images/dashboard.png)

## How to use

1. Open **Silk.exe** and follow the Setup page. It takes about two minutes.
2. In Studio, open **Silk** from the Plugins tab.
3. Pick a type and click **Reupload all**, or click **Reupload everything** to do every type at once.

That's it. Silk uploads everything and swaps the new ids into your place as they finish.

## Features

- Animations, sounds, meshes and images, or all of them at once
- Choose which image kinds to grab (decals, UI, particles, mesh textures, skies)
- Skips assets you already own
- Uploads to you or your group with one API key
- Dashboard with your monthly sound quota, so you know before you hit the cap
- Resume runs that got cut off
- Retry failed uploads, or undo a whole run
- History with search and export
- Updates itself

Only reupload assets you have the rights to.

## Building

```sh
go generate ./cmd/silk
go build -ldflags="-H windowsgui" -o Silk.exe ./cmd/silk
```

Needs Go 1.24 or newer. Releases are built with the latest stable Go.

## Credits

Based on [kartFr's Asset-Reuploader](https://github.com/kartFr/Asset-Reuploader). The plugin uses [Faye](https://github.com/ouw2204/Faye) and [Trove](https://github.com/Sleitnick/RbxUtil). Licensed under GPL-3.0.
