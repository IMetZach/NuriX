// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IMetZach/NuriX/internal/storage"
)

func TestMessageFileName(t *testing.T) {
	if got, err := MessageFileName("abc-123"); err != nil || got != "abc-123.txt" {
		t.Fatalf("name = %q %v", got, err)
	}
	for _, bad := range []string{"", "..", "a/b", `a\b`} {
		if _, err := MessageFileName(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestSaveMessageWritesPrivateFile(t *testing.T) {
	grab, messages := t.TempDir(), t.TempDir()
	c := New(nil)
	msg := storage.Message{Conv: "room@muc.example", ID: "m1", Sender: "room@muc.example/ann", Body: "keep this", Timestamp: 1795886518000}
	c.UseSaveDirs(grab, messages)
	path, err := c.SaveMessage(msg)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(messages, "m1.txt") {
		t.Fatalf("path = %q", path)
	}
	raw, _ := os.ReadFile(path)
	want := "From: room@muc.example/ann\nChat: room@muc.example\nMessage: m1\nTime: 2026-11-28T17:21:58Z\n\nkeep this\n"
	if string(raw) != want {
		t.Fatalf("file = %q", raw)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	c.UseSaveDirs(grab, "")
	path, _ = c.SaveMessage(msg)
	if filepath.Dir(path) != grab {
		t.Fatalf("empty messages path should use the grabber directory: %q", path)
	}
}
