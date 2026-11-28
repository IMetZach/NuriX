// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"testing"

	"gitlab.com/nurinet/nurix/internal/config"
	"gitlab.com/nurinet/nurix/internal/xmpp"
)

func TestExtractURLs(t *testing.T) {
	got := ExtractURLs("see https://example.com/a, and http://example.com/a again")
	if len(got) != 2 || got[0] != "https://example.com/a" || got[1] != "http://example.com/a" {
		t.Fatalf("urls = %#v", got)
	}
	if ExtractURLs("no links") != nil {
		t.Fatal("expected none")
	}
}

func TestAppendNewURLs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Ada.txt")
	if err := appendNewURLs(path, []string{"https://example.com/a"}); err != nil {
		t.Fatal(err)
	}
	if err := appendNewURLs(path, []string{"https://example.com/a", "https://example.com/b"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "https://example.com/a\nhttps://example.com/b\n" {
		t.Fatalf("file = %q", raw)
	}
}

func TestNoteGrabUsesChatName(t *testing.T) {
	dir := t.TempDir()
	m := Model{
		cfg: config.Config{
			Paths:    config.Paths{URLGrabber: dir},
			Features: config.Features{URLGrabber: true},
		},
		roster: []xmppclient.RosterItem{{JID: "ada@example.com", Name: "Ada"}},
	}
	m.noteGrab("ada@example.com", "see https://example.com/ada")
	m.noteGrab("ada@example.com", "see https://example.com/ada")
	raw, err := os.ReadFile(filepath.Join(dir, "Ada.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "https://example.com/ada\n" {
		t.Fatalf("file = %q", raw)
	}
	off := m
	off.cfg.Features.URLGrabber = false
	off.noteGrab("ada@example.com", "https://example.com/nope")
	raw, err = os.ReadFile(filepath.Join(dir, "Ada.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "https://example.com/ada\n" {
		t.Fatalf("grabber wrote while off: %q", raw)
	}
}
