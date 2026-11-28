// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/charmbracelet/lipgloss"
	"github.com/knadh/koanf/parsers/toml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Theme holds lipgloss-ready colors for the TUI.
type Theme struct {
	Name string

	Background      lipgloss.Color
	Foreground      lipgloss.Color
	Comment         lipgloss.Color
	Cyan            lipgloss.Color
	Magenta         lipgloss.Color
	Green           lipgloss.Color
	Orange          lipgloss.Color
	Yellow          lipgloss.Color
	Purple          lipgloss.Color
	Selection       lipgloss.Color
	Border          lipgloss.Color
	StatusBG        lipgloss.Color
	StatusFG        lipgloss.Color
	RosterActive    lipgloss.Color
	RosterAway      lipgloss.Color
	RosterOffline   lipgloss.Color
	Accent          lipgloss.Color
	PaletteBG       lipgloss.Color
	PaletteSelected lipgloss.Color
}

type themeFile struct {
	Name   string `koanf:"name"`
	Colors struct {
		Background      string `koanf:"background"`
		Foreground      string `koanf:"foreground"`
		Comment         string `koanf:"comment"`
		Cyan            string `koanf:"cyan"`
		Magenta         string `koanf:"magenta"`
		Green           string `koanf:"green"`
		Orange          string `koanf:"orange"`
		Yellow          string `koanf:"yellow"`
		Purple          string `koanf:"purple"`
		Selection       string `koanf:"selection"`
		Border          string `koanf:"border"`
		StatusBG        string `koanf:"status_bg"`
		StatusFG        string `koanf:"status_fg"`
		RosterActive    string `koanf:"roster_active"`
		RosterAway      string `koanf:"roster_away"`
		RosterOffline   string `koanf:"roster_offline"`
		Accent          string `koanf:"accent"`
		PaletteBG       string `koanf:"palette_bg"`
		PaletteSelected string `koanf:"palette_selected"`
	} `koanf:"colors"`
}

// MonokaiNeon returns the built-in default theme.
func MonokaiNeon() Theme {
	return Theme{
		Name:            "monokai-neon",
		Background:      "#272822",
		Foreground:      "#F8F8F2",
		Comment:         "#75715E",
		Cyan:            "#66D9EF",
		Magenta:         "#F92672",
		Green:           "#A6E22E",
		Orange:          "#FD971F",
		Yellow:          "#E6DB74",
		Purple:          "#AE81FF",
		Selection:       "#3E3D32",
		Border:          "#66D9EF",
		StatusBG:        "#1B1C18",
		StatusFG:        "#F8F8F2",
		RosterActive:    "#A6E22E",
		RosterAway:      "#FD971F",
		RosterOffline:   "#75715E",
		Accent:          "#F92672",
		PaletteBG:       "#1B1C18",
		PaletteSelected: "#66D9EF",
	}
}

// LoadTheme searches dirs for name.toml, falling back to MonokaiNeon.
func LoadTheme(name string, searchDirs []string) (Theme, error) {
	if name == "" || name == "monokai-neon" {
		if t, err := loadThemeFile(name, searchDirs); err == nil {
			return t, nil
		}
		return MonokaiNeon(), nil
	}
	t, err := loadThemeFile(name, searchDirs)
	if err != nil {
		return MonokaiNeon(), fmt.Errorf("theme %q: %w (using monokai-neon)", name, err)
	}
	return t, nil
}

func loadThemeFile(name string, searchDirs []string) (Theme, error) {
	if name == "" {
		name = "monokai-neon"
	}
	filename := name + ".toml"
	var lastErr error
	for _, dir := range searchDirs {
		path := filepath.Join(dir, filename)
		if _, err := os.Stat(path); err != nil {
			lastErr = err
			continue
		}
		k := koanf.New(".")
		if err := k.Load(file.Provider(path), toml.Parser()); err != nil {
			return Theme{}, err
		}
		var tf themeFile
		if err := k.Unmarshal("", &tf); err != nil {
			return Theme{}, err
		}
		return themeFromFile(tf), nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("not found")
	}
	return Theme{}, lastErr
}

func themeFromFile(tf themeFile) Theme {
	c := tf.Colors
	t := MonokaiNeon()
	if tf.Name != "" {
		t.Name = tf.Name
	}
	set := func(dst *lipgloss.Color, v string) {
		if v != "" {
			*dst = lipgloss.Color(v)
		}
	}
	set(&t.Background, c.Background)
	set(&t.Foreground, c.Foreground)
	set(&t.Comment, c.Comment)
	set(&t.Cyan, c.Cyan)
	set(&t.Magenta, c.Magenta)
	set(&t.Green, c.Green)
	set(&t.Orange, c.Orange)
	set(&t.Yellow, c.Yellow)
	set(&t.Purple, c.Purple)
	set(&t.Selection, c.Selection)
	set(&t.Border, c.Border)
	set(&t.StatusBG, c.StatusBG)
	set(&t.StatusFG, c.StatusFG)
	set(&t.RosterActive, c.RosterActive)
	set(&t.RosterAway, c.RosterAway)
	set(&t.RosterOffline, c.RosterOffline)
	set(&t.Accent, c.Accent)
	set(&t.PaletteBG, c.PaletteBG)
	set(&t.PaletteSelected, c.PaletteSelected)
	return t
}
