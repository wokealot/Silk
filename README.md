<p align="center"><img src="docs/images/logo.png" width="96" alt=""></p>

<h1 align="center">Silk</h1>

<p align="center">Reupload animations, sounds, meshes and images in Roblox.</p>

<p align="center"><a href="https://github.com/wokealot/Silk/releases/latest"><b>Download Silk.exe</b></a></p>

---

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/dashboard-light.png">
  <img src="docs/images/dashboard-dark.png" alt="Silk dashboard">
</picture>

## How to use

1. Open **Silk.exe** and follow the Setup page. It takes about two minutes.
   Windows may say it protected your PC because Silk isn't signed. Click **More info**, then **Run anyway**.
2. In Studio, open **Silk** from the Plugins tab.
3. Pick a type and click **Reupload all**, or click **Reupload everything** to do every type at once.

That's it. Silk uploads everything and swaps the new ids into your place as they finish.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/run-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/run-light.png">
  <img src="docs/images/run-dark.png" alt="A run in progress in Silk">
</picture>

## Features

- Animations, sounds, meshes and images, or all of them at once with **Reupload everything**
- Choose which image kinds to grab (decals, UI, particles, mesh textures, skies)
- Checks what every id is before uploading, several batches at once, and remembers it for next time
- Skips assets you already own, and reuses earlier uploads instead of uploading them again
- Upload to you, the place owner, or one of your groups
- Keep several Roblox accounts saved and switch between them from your name in the sidebar
- Dashboard with your uploads, your monthly sound quota and recent runs
- Warns you before a run goes over your sound quota, and keeps the rest for after it resets
- Cancel a check or a run at any time, resume runs that got cut off, and undo any earlier run, even after closing Studio
- Keeps your textures safe: if a mesh swap ever changes a part, the run stops and shows you which one
- Time left and taskbar progress, plus a Windows notification when a run finishes
- History with search, the old and new ids of every run, and export
- Pick an accent color, shared by the app and the plugin
- Updates itself and the plugin in one click

Only reupload assets you have the rights to.

## Good to know

- **Which account to use:** new uploads only work in a place when the place's owner owns them. For a place owned by you, Silk has to be on that account. For a group place, any account that can create items in the group works.
- **"Silk and the plugin are different versions":** update Silk, then restart Studio. Studio only loads plugin updates when it starts.
- **"Turn on HTTP requests":** in Studio, open Game Settings, then Security, and turn on Allow HTTP Requests.
- **"Studio is backed up":** another Studio plugin keeps calling an app that isn't open, and Silk has to wait behind it. Turn that plugin off or open its app, then restart Studio.
- **Changed the port?** Restart Silk, then Studio. Silk updates the plugin to match.
- **Sounds:** Roblox limits how many sounds you can upload each month. Silk shows how many you have left and saves the rest for after the reset.

## Building

```sh
go generate ./cmd/silk
go build -ldflags="-H windowsgui" -o Silk.exe ./cmd/silk
```

Needs Go 1.27 or newer. Releases are built with the latest stable Go.

## Credits

Based on [kartFr's Asset-Reuploader](https://github.com/kartFr/Asset-Reuploader). The plugin uses [Faye](https://github.com/ouw2204/Faye) and [Trove](https://github.com/Sleitnick/RbxUtil). Licensed under GPL-3.0.
