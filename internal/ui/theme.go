// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import "github.com/IMetZach/LibNuri/theme"

// Theme is the shared NuriNet theme from LibNuri.
type Theme = theme.Theme

// MonokaiNeon returns the built-in default theme.
func MonokaiNeon() Theme { return theme.MonokaiNeon() }

// LoadTheme searches dirs for name.toml, then the built-in themes, falling
// back to MonokaiNeon.
func LoadTheme(name string, searchDirs []string) (Theme, error) {
	return theme.Load(name, searchDirs)
}
