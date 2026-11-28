// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVersionReadsFile(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = ""
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("99.01\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if got := Version(); got != "99.01" {
		t.Fatalf("version: %q", got)
	}
}

func TestVersionPrefersStamp(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "26.12\n"
	if got := Version(); got != "26.12" {
		t.Fatalf("version: %q", got)
	}
}
