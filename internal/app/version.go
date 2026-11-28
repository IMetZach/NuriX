// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"strings"
)

// Version reads the VERSION file. It looks beside the executable, then in the
// working directory, then in the parent of the working directory. A missing
// file is "unknown". The version is not hard-coded.
func Version() string {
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
