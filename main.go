package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Headless CLI mode: `d2r-backup backup` / `d2r-backup restore`.
	// With no arguments (the double-click case) the GUI launches instead.
	if len(os.Args) > 1 {
		if err := runCLI(os.Args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := runGUI(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runGUI() error {
	app := NewApp()
	return wails.Run(&options.App{
		Title:            "D2R Save Backup",
		Width:            820,
		Height:           760,
		MinWidth:         640,
		MinHeight:        560,
		BackgroundColour: &options.RGBA{R: 13, G: 11, B: 9, A: 1},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		Bind:             []any{app},
	})
}

func runCLI(mode string) error {
	cfg := LoadConfig()
	if err := cfg.Validate(); err != nil {
		return err
	}
	if isGameRunning() {
		return fmt.Errorf("D2R is currently running — close the game first")
	}

	saveDir, err := cfg.ResolveSaveDir()
	if err != nil {
		return err
	}
	fmt.Printf("Save directory: %s\n", saveDir)

	ctx := context.Background()
	client, err := newS3Client(ctx, cfg.Region, cfg.AccessKey, cfg.SecretKey)
	if err != nil {
		return fmt.Errorf("creating S3 client: %w", err)
	}

	stdout := func(format string, args ...any) { fmt.Printf(format+"\n", args...) }

	switch mode {
	case "backup":
		_, err := backup(ctx, client, cfg.Bucket, cfg.Prefix, saveDir, stdout)
		return err
	case "restore":
		_, err := restore(ctx, client, cfg.Bucket, cfg.Prefix, saveDir, stdout)
		return err
	default:
		return fmt.Errorf("unknown command: %s (use 'backup' or 'restore', or run with no arguments for the GUI)", mode)
	}
}
