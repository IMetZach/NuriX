// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"strings"
)

// version is stamped from the VERSION file at build time with
// -ldflags "-X <module>/internal/app.version=$(cat VERSION)". A packaged
// binary in /usr/bin has no VERSION file beside it.
var version string

// Version returns the stamped version. Without one it reads the VERSION file
// beside the executable, then in the working directory, then in the parent of
// the working directory. A missing file is "unknown". The version is not
// hard-coded.
func Version() string {
	if v := strings.TrimSpace(version); v != "" {
		return v
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "VERSION"))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "VERSION"), filepath.Join(filepath.Dir(cwd), "VERSION"))
	}
	for _, path := range candidates {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		version := strings.TrimSpace(string(raw))
		if version != "" {
			return version
		}
	}
	return "unknown"
}
