package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds everything the tool needs to talk to S3 and locate saves.
// It is loaded from and persisted to a config file so the CLI and GUI share
// the same settings.
type Config struct {
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	SaveDir   string `json:"saveDir"`
}

// configPath returns where settings are read from and written to. Order:
//  1. $D2R_BACKUP_CONFIG if set
//  2. ./.env if it exists (convenient during development)
//  3. the per-user config dir (used by the packaged, double-clicked app,
//     whose working directory is unpredictable)
func configPath() string {
	if p := os.Getenv("D2R_BACKUP_CONFIG"); p != "" {
		return p
	}
	if _, err := os.Stat(".env"); err == nil {
		return ".env"
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "d2r-backup", "config.env")
	}
	return ".env"
}

// LoadConfig reads settings from .env (if present) falling back to the
// process environment. It never fails on a missing file — an unconfigured
// tool is a valid starting state for the GUI.
func LoadConfig() Config {
	values, _ := godotenv.Read(configPath()) // ignore error: file may not exist yet
	get := func(key string) string {
		if v, ok := values[key]; ok && v != "" {
			return v
		}
		return os.Getenv(key)
	}

	c := Config{
		AccessKey: get("AWS_ACCESS_KEY_ID"),
		SecretKey: get("AWS_SECRET_ACCESS_KEY"),
		Region:    get("AWS_REGION"),
		Bucket:    get("S3_BUCKET"),
		Prefix:    get("S3_PREFIX"),
		SaveDir:   get("SAVE_DIR"),
	}
	if c.Prefix == "" {
		c.Prefix = "saves"
	}
	return c
}

// Save writes the config back to .env, preserving the familiar key names.
func (c Config) Save() error {
	values := map[string]string{
		"AWS_ACCESS_KEY_ID":     c.AccessKey,
		"AWS_SECRET_ACCESS_KEY": c.SecretKey,
		"AWS_REGION":            c.Region,
		"S3_BUCKET":             c.Bucket,
		"S3_PREFIX":             c.Prefix,
		"SAVE_DIR":              c.SaveDir,
	}
	path := configPath()
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("creating config dir: %w", err)
		}
	}
	if err := godotenv.Write(values, path); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// Validate checks that the fields required to reach S3 are present.
func (c Config) Validate() error {
	var missing []string
	if c.Bucket == "" {
		missing = append(missing, "S3_BUCKET")
	}
	if c.Region == "" {
		missing = append(missing, "AWS_REGION")
	}
	if c.AccessKey == "" {
		missing = append(missing, "AWS_ACCESS_KEY_ID")
	}
	if c.SecretKey == "" {
		missing = append(missing, "AWS_SECRET_ACCESS_KEY")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required setting(s): %s", strings.Join(missing, ", "))
	}
	return nil
}

// ResolveSaveDir returns the effective save directory, honoring an explicit
// override before falling back to auto-detection.
func (c Config) ResolveSaveDir() (string, error) {
	if c.SaveDir != "" {
		if info, err := os.Stat(c.SaveDir); err == nil && info.IsDir() {
			return c.SaveDir, nil
		}
		return "", fmt.Errorf("SAVE_DIR %q does not exist or is not a directory", c.SaveDir)
	}
	return detectSaveDir()
}

// detectSaveDir looks in the well-known Steam/Proton locations.
func detectSaveDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home directory: %w", err)
	}

	candidates := []string{
		filepath.Join(home, ".var/app/com.valvesoftware.Steam/.local/share/Steam/steamapps/compatdata/2536520/pfx/drive_c/users/steamuser/Saved Games/Diablo II Resurrected"),
		filepath.Join(home, ".local/share/Steam/steamapps/compatdata/2536520/pfx/drive_c/users/steamuser/Saved Games/Diablo II Resurrected"),
	}

	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, nil
		}
	}

	return "", fmt.Errorf("D2R save directory not found — set SAVE_DIR")
}

// isGameRunning reports whether D2R is currently active. Backing up mid-game
// can corrupt saves, so callers refuse to run while it is true.
func isGameRunning() bool {
	out, err := exec.Command("pgrep", "-fi", "d2r.exe").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) != ""
}
