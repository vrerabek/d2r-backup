# d2r-backup — Diablo II Resurrected Save File Backup to AWS S3

100% vibe coded.

A lightweight CLI tool for backing up Diablo II Resurrected (D2R) save files to Amazon S3 on Linux. Supports both Flatpak Steam and native Steam installations. Built with Go.

## Features

- **Auto-detects save directory** — works with Flatpak Steam and native Steam (Arch, Ubuntu, Fedora, Pop!_OS, Steam Deck)
- **Incremental uploads** — compares MD5 checksums against S3 ETags, only uploads changed files
- **Game-aware** — refuses to run while D2R is active to prevent corrupted saves
- **S3 versioning friendly** — flat upload structure, version history managed by the bucket
- **Backs up all save data** — character files (.d2s), shared stash, settings, loot filters, hotkeys

## What gets backed up

| File | Description |
|------|-------------|
| `*.d2s` | Character saves and shared stash |
| `*.key` | Hotkey bindings |
| `*.fltr` | Loot filter presets |
| `Settings.json` | Video, audio, gameplay preferences |
| `lootfilter.json` | Custom item display rules |

Temporary files (`.map`, `.ma0`, `.ctlo`) are automatically skipped.

## Setup

1. Install [Go](https://go.dev/dl/)
2. Clone and build:
   ```bash
   git clone <repo-url>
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

## Requirements

- Linux (tested on Pop!_OS 24.04)
- Go 1.24+
- AWS S3 bucket with versioning enabled
- Steam with Proton (Flatpak or native)
