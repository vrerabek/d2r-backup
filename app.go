package main

import (
	"context"
	"fmt"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the Wails-bound backend. Its exported methods are callable from the
// frontend as window.go.main.App.<Method>().
type App struct {
	ctx context.Context
}

func NewApp() *App { return &App{} }

// startup stores the Wails runtime context used to emit events.
func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// Status is the snapshot the UI renders.
type Status struct {
	AccessKey    string `json:"accessKey"`
	SecretKey    string `json:"secretKey"`
	Region       string `json:"region"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix"`
	SaveDir      string `json:"saveDir"`
	ResolvedDir  string `json:"resolvedDir"`
	SaveDirError string `json:"saveDirError"`
	GameRunning  bool   `json:"gameRunning"`
	ConfigError  string `json:"configError"`
	Ready        bool   `json:"ready"`
}

// GetStatus reports current config, save-directory resolution, and game state.
func (a *App) GetStatus() Status {
	cfg := LoadConfig()
	s := Status{
		AccessKey:   cfg.AccessKey,
		SecretKey:   cfg.SecretKey,
		Region:      cfg.Region,
		Bucket:      cfg.Bucket,
		Prefix:      cfg.Prefix,
		SaveDir:     cfg.SaveDir,
		GameRunning: isGameRunning(),
	}
	if err := cfg.Validate(); err != nil {
		s.ConfigError = err.Error()
	}
	if dir, err := cfg.ResolveSaveDir(); err != nil {
		s.SaveDirError = err.Error()
	} else {
		s.ResolvedDir = dir
	}
	s.Ready = s.ConfigError == "" && s.SaveDirError == "" && !s.GameRunning
	return s
}

// SaveConfig persists settings. Returns an empty string on success, otherwise
// an error message for the UI to display.
func (a *App) SaveConfig(cfg Config) string {
	if cfg.Prefix == "" {
		cfg.Prefix = "saves"
	}
	if err := cfg.Save(); err != nil {
		return err.Error()
	}
	return ""
}

// Backup runs a backup, streaming progress via "log" events.
func (a *App) Backup() Result { return a.runOp("backup") }

// Restore runs a restore, streaming progress via "log" events.
func (a *App) Restore() Result { return a.runOp("restore") }

// logf emits a single progress line to the frontend.
func (a *App) logf(format string, args ...any) {
	if a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "log", fmt.Sprintf(format, args...))
	}
}

func (a *App) runOp(mode string) Result {
	log := a.logf

	cfg := LoadConfig()
	if err := cfg.Validate(); err != nil {
		log("error: %v", err)
		return Result{Errors: []string{err.Error()}}
	}
	if isGameRunning() {
		msg := "D2R is currently running — close the game first"
		log("error: %s", msg)
		return Result{Errors: []string{msg}}
	}
	saveDir, err := cfg.ResolveSaveDir()
	if err != nil {
		log("error: %v", err)
		return Result{Errors: []string{err.Error()}}
	}
	log("Save directory: %s", saveDir)

	ctx := context.Background()
	client, err := newS3Client(ctx, cfg.Region, cfg.AccessKey, cfg.SecretKey)
	if err != nil {
		log("error: creating S3 client: %v", err)
		return Result{Errors: []string{err.Error()}}
	}

	var res Result
	if mode == "backup" {
		log("Starting backup...")
		res, _ = backup(ctx, client, cfg.Bucket, cfg.Prefix, saveDir, log)
	} else {
		log("Starting restore...")
		res, _ = restore(ctx, client, cfg.Bucket, cfg.Prefix, saveDir, log)
	}
	return res
}
