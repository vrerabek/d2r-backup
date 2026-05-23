# d2r-backup

Lightweight CLI tool that backs up Diablo II Resurrected save files to AWS S3. Linux only (Flatpak and native Steam).

- Auto-detects Flatpak and native Steam save directories
- Skips unchanged files (MD5/ETag comparison)
- Refuses to run while the game is active
- S3 versioning friendly — flat upload, history managed by the bucket

## Setup

1. Install [Go](https://go.dev/dl/)
2. Clone and build:
   ```bash
   git clone git@github.com:vrerabek/d2r-backup.git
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

### Shell alias

Add this to your `~/.zshrc` or `~/.bashrc`:

```bash
alias d2backup='cd /home/vrerabek/code/d2r-backup && ./d2r-backup'
```

Then run from anywhere:

```bash
d2backup
```
