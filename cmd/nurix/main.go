// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/IMetZach/NuriX/internal/app"
	"github.com/IMetZach/NuriX/internal/command"
	"github.com/IMetZach/NuriX/internal/config"
	"github.com/IMetZach/NuriX/internal/mcp"
	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/ui"
	xmppclient "github.com/IMetZach/NuriX/internal/xmpp"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "nurix: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	headless, configPath, err := parseArgs(args)
	if err != nil {
		return err
	}
	cfg, err := config.LoadFile(configPath)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	cfg.UseCommandIDs(command.IDs)
	if headless {
		if err := mcp.Check(cfg.MCP.Enabled); err != nil {
			return err
		}
	}

	stateDir, err := cfg.StateDir()
	if err != nil {
		return fmt.Errorf("state path: %w", err)
	}
	cacheDir, err := cfg.CacheDir()
	if err != nil {
		return fmt.Errorf("cache path: %w", err)
	}
	storage.UseDirs(stateDir, cacheDir)
	if err := storage.EnsureDirs(); err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	unlock, err := storage.Lock(stateDir)
	if err != nil {
		return err
	}
	defer unlock()

	logFile, logger, err := setupLogger()
	if err != nil {
		return err
	}
	if logFile != nil {
		defer logFile.Close()
	}

	theme, err := ui.LoadTheme(cfg.UI.Theme, cfg.ThemeSearchPaths())
	if err != nil && logger != nil {
		logger.Warn("theme", "err", err)
	}

	db, err := storage.Open(storage.DBPath())
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()

	client := xmppclient.New(logger)
	client.SetVersion(app.Version())
	client.UseDB(db)
	client.SetOMEMOEnabled(cfg.Features.OMEMO)
	client.SetOXEnabled(cfg.Features.OX)
	client.UseURLGrabber(cfg.Features.URLGrabber)
	grabDir, err := xmppclient.ResolveDir(cfg.Paths.URLGrabber)
	if err != nil {
		return fmt.Errorf("url grabber path: %w", err)
	}
	messageDir := grabDir
	if strings.TrimSpace(cfg.Paths.Messages) != "" {
		messageDir, err = xmppclient.ResolveDir(cfg.Paths.Messages)
		if err != nil {
			return fmt.Errorf("message path: %w", err)
		}
	}
	client.UseSaveDirs(grabDir, messageDir)
	defer client.Disconnect()

	if headless {
		return serveHeadless(client, cfg, logger)
	}
	p := tea.NewProgram(app.New(cfg, theme, client, logger), tea.WithAltScreen())
	_, err = p.Run()
	return err
}

// serveHeadless runs the MCP server. It connects at once when NURIX_PASSWORD
// is set; otherwise the login tool connects.
func serveHeadless(client *xmppclient.Client, cfg config.Config, logger *slog.Logger) error {
	go func() {
		for range client.Events() {
		}
	}()
	acct, _ := cfg.PrimaryAccount()
	if pass := os.Getenv("NURIX_PASSWORD"); pass != "" && acct.JID != "" {
		if err := client.Connect(context.Background(), acct.JID, pass, acct.Resource); err != nil && logger != nil {
			logger.Info("connect", "err", err)
		}
	}
	return mcp.Serve(context.Background(), client, acct, app.Version(), logger)
}

func parseArgs(args []string) (bool, string, error) {
	fs := flag.NewFlagSet("nurix", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var headless bool
	var configPath string
	fs.BoolVar(&headless, "headless", false, "speak MCP on stdin and stdout instead of the terminal UI")
	fs.StringVar(&configPath, "config", "", "path to config.toml")
	fs.StringVar(&configPath, "c", "", "path to config.toml")
	if err := fs.Parse(args); err != nil {
		return false, "", err
	}
	if fs.NArg() != 0 {
		return false, "", fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return headless, configPath, nil
}

func setupLogger() (*os.File, *slog.Logger, error) {
	path := storage.LogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, err
	}
	logger := slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(logger)
	return f, logger, nil
}
