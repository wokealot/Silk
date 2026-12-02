# Silk

Reuploads the animations, sounds and meshes a Roblox place uses but doesn't own, then swaps the new IDs back into the place. Silk is two parts: `Silk.exe`, a small desktop app that does the downloading and uploading, and the Silk plugin for Roblox Studio, which finds the IDs and swaps them.

Use it for assets you have the rights to: your own uploads on an old account, games you've taken over, or work made for a project you're on.

## Supported assets

- Animations
- Sounds
- Meshes

## Setup

1. Run `Silk.exe`. It opens its own window.
2. In Settings, paste your `.ROBLOSECURITY` cookie and an Open Cloud API key with Assets read and write. The same key uploads to groups your account can create items in.
3. Put `Silk.rbxmx` in your Studio plugins folder and open the Silk panel from the Plugins tab.
4. In Studio, enable HTTP requests for the place and allow the plugin's script injection prompt.

Uploads go through Open Cloud and stay under Roblox's rate limits. Audio has a monthly upload quota, shown in the app.

## Building

- App: Go 1.24 or newer. `go build -ldflags="-H windowsgui" -o Silk.exe ./cmd/silk`
- Plugin: `go run ./tools/pack` writes `Silk.rbxmx`, or use Rojo with `plugin/default.project.json`.

## License

Based on kartFr's Asset-Reuploader (GPL-3.0). Silk is licensed under the GPL-3.0 as well; see `LICENSE`.
