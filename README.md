# d2r-backup

> **Disclaimer:** This entire thing was vibe coded.

A desktop app that backs up your Diablo II: Resurrected save files to AWS S3.
Cross-platform (Windows, macOS, Linux), with a simple GUI — plus an optional
command line for power users.

## What it does

- Auto-detects your save directory (Flatpak and native Steam on Linux)
- Compares MD5 checksums against S3 ETags, skips files that haven't changed
- Won't run while D2R is active (backing up mid-game can corrupt saves)
- Flat upload structure, pairs well with S3 bucket versioning

## What gets backed up

| File | What it is |
|------|------------|
| `*.d2s` | Character saves and shared stash |
| `*.key` | Hotkey bindings |
| `*.fltr` | Loot filter presets |
| `Settings.json` | Video, audio, gameplay preferences |
| `lootfilter.json` | Item display rules |

Temporary files (`.map`, `.ma0`, `.ctlo`) are skipped.

## Install (for players)

Download the file for your OS from the [Releases page](https://github.com/vrerabek/d2r-backup/releases)
and double-click it — no terminal required:

| OS | Download | How to run |
|----|----------|-----------|
| **Windows** | `d2r-backup-windows-amd64.exe` | Double-click. (Windows SmartScreen may warn on first run — choose *More info → Run anyway*.) |
| **macOS** | `d2r-backup-macos-universal.zip` | Unzip, drag to Applications, open. (First launch: right-click → *Open* to bypass Gatekeeper.) |
| **Linux** | `d2r-backup-linux-amd64.AppImage` | Make it executable (`chmod +x`) or right-click → *Properties → Allow executing*, then double-click. |

On first run, open **Settings**, paste your AWS credentials + bucket, and hit
**Save**. Then use **Back up to S3** / **Restore from S3**. Settings are stored
in your OS config folder (e.g. `~/.config/d2r-backup/config.env` on Linux), so
you never have to edit a file by hand.

> The unsigned-app warnings above are cosmetic — code signing (Apple Developer
> account / a Windows certificate) removes them but isn't required for the app
> to work.

## Building from source

The app is built with [Wails](https://wails.io) (Go backend + HTML UI).

Prerequisites:
- [Go](https://go.dev/dl/) 1.25+
- The Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- **Linux only:** `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev libsoup-3.0-dev`
  (or the equivalent for your distro)

Then:
```bash
wails dev     # hot-reload development
wails build   # produces build/bin/d2r-backup(.exe/.app)
```

On Linux, if your distro ships WebKitGTK 4.1 (Ubuntu 24.04+, Fedora 40+, Arch,
Pop!_OS 24.04+), add the tag: `wails build -tags webkit2_41`.

Release builds for all three OSes are produced automatically by GitHub Actions
(`.github/workflows/build.yml`) — push a `v*` tag to publish a Release.

## Command line (optional)

The same binary works headlessly for scripting or cron:

```bash
d2r-backup backup    # upload local saves to S3
d2r-backup restore   # download saves from S3
```

Running it with **no arguments** launches the GUI. Both directions compare MD5
checksums and skip files that haven't changed.

## Notes

Save-directory auto-detection is tested with the Flatpak version of Steam on
Linux. If it doesn't find your saves, set the **Save Directory** override in
Settings (or `SAVE_DIR` in the config file) to the full path of your D2R save
folder.

## Requirements

- Windows 10+, macOS 10.13+, or Linux with WebKitGTK 4.1
- AWS S3 bucket with versioning enabled
- Steam with Proton (Linux) or a standard D2R install
