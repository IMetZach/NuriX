// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"gitlab.com/nurinet/nurix/internal/app"
	"gitlab.com/nurinet/nurix/internal/config"
	"gitlab.com/nurinet/nurix/internal/storage"
	"gitlab.com/nurinet/nurix/internal/ui"
	"gitlab.com/nurinet/nurix/internal/xmpp"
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
	if headless {
		return errors.New("MCP is not in this build, so --headless cannot start")
	}

	cfg, err := config.LoadFile(configPath)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := storage.EnsureDirs(); err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	logFile, logger, err := setupLogger()
	if err != nil {
		return err
	}
	if logFile != nil {
		defer logFile.Close()
	}

	theme, err := ui.LoadTheme(cfg.UI.Theme, cfg.ThemeSearchPaths(app.BuiltinThemesDir()))
	if err != nil && logger != nil {
		logger.Warn("theme", "err", err)
	}

	client := xmppclient.New(logger)
	p := tea.NewProgram(app.New(cfg, theme, client, logger), tea.WithAltScreen())
	_, err = p.Run()
	return err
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
	return f, logger, nil
}
