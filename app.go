package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/smithy-go"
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

// TestResult is the outcome of a connection check.
type TestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// TestConnection verifies that the given (as-yet-unsaved) settings can actually
// reach the S3 bucket, so the user finds out about a wrong region/bucket/key
// before saving instead of during a backup.
func (a *App) TestConnection(cfg Config) TestResult {
	if cfg.Prefix == "" {
		cfg.Prefix = "saves"
	}
	if err := cfg.Validate(); err != nil {
		return TestResult{false, err.Error()}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client, err := newS3Client(ctx, cfg.Region, cfg.AccessKey, cfg.SecretKey)
	if err != nil {
		return TestResult{false, "could not create S3 client: " + err.Error()}
	}
	existing, err := listExistingObjects(ctx, client, cfg.Bucket, cfg.Prefix)
	if err != nil {
		return TestResult{false, friendlyS3Error(err)}
	}
	return TestResult{true, fmt.Sprintf("Connected — bucket reachable (%d backup file(s) already stored).", len(existing))}
}

// friendlyS3Error turns common AWS error codes into actionable messages.
func friendlyS3Error(err error) string {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchBucket":
			return "Bucket not found — check the S3 Bucket name."
		case "PermanentRedirect", "AuthorizationHeaderMalformed", "BadRequest":
			return "Wrong region for this bucket — check AWS Region. (" + apiErr.ErrorMessage() + ")"
		case "InvalidAccessKeyId":
			return "Invalid Access Key ID."
		case "SignatureDoesNotMatch":
			return "Secret Access Key is incorrect."
		case "AccessDenied":
			return "Access denied — this key lacks permission (needs s3:ListBucket) on the bucket."
		default:
			return apiErr.ErrorCode() + ": " + apiErr.ErrorMessage()
		}
	}
	return err.Error()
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

	// An overall deadline so a stalled network call can't hang the UI forever.
	// The save set is small (a few MB), so this is a generous safety net.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	client, err := newS3Client(ctx, cfg.Region, cfg.AccessKey, cfg.SecretKey)
	if err != nil {
		log("error: creating S3 client: %v", err)
		return Result{Errors: []string{err.Error()}}
	}

	var res Result
	var opErr error
	if mode == "backup" {
		log("Starting backup...")
		res, opErr = backup(ctx, client, cfg.Bucket, cfg.Prefix, saveDir, log)
	} else {
		log("Starting restore...")
		res, opErr = restore(ctx, client, cfg.Bucket, cfg.Prefix, saveDir, log)
	}
	// Surface early-exit errors (e.g. bad bucket/region) that the op returns
	// without logging — otherwise the UI just stops with no explanation.
	if opErr != nil {
		log("error: %v", opErr)
	}
	return res
}
