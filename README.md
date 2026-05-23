# d2r-backup

> **Disclaimer:** This entire thing was vibe coded.

CLI tool that backs up your Diablo II Resurrected save files to AWS S3. Linux only, works with both Flatpak Steam and native Steam.

## What it does

- Auto-detects your save directory (Flatpak and native Steam)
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

## Setup

1. Install [Go](https://go.dev/dl/)
2. Clone and build:
   ```bash
   git clone https://github.com/vrerabek/d2r-backup.git
   cd d2r-backup
   go build -o d2r-backup .
   ```
3. Copy `.env.example` to `.env` and fill in your AWS credentials:
   ```bash
   cp .env.example .env
   ```

## Usage

```bash
cd /path/to/d2r-backup
./d2r-backup
```

## Notes

Only tested with the Flatpak version of Steam. Native Steam should work but hasn't been verified.

If auto-detection doesn't find your saves, set `SAVE_DIR` in `.env` to the full path of your D2R save directory:
```
SAVE_DIR=/path/to/Saved Games/Diablo II Resurrected
```

## Requirements

- Linux
- Go 1.24+
- AWS S3 bucket with versioning enabled
- Steam with Proton (Flatpak or native)
