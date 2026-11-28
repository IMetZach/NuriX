// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IMetZach/NuriX/internal/storage"
)

func TestExtractURLs(t *testing.T) {
	got := ExtractURLs("see https://example.org/a, and http://example.org/b).")
	if len(got) != 2 || got[0] != "https://example.org/a" || got[1] != "http://example.org/b" {
		t.Fatalf("urls: %#v", got)
	}
	if ExtractURLs("no links") != nil {
		t.Fatal("expected none")
	}
}

func TestChooseStemCollision(t *testing.T) {
	owned := map[string]string{"Lounge": "other@muc.example"}
	got := ChooseStem("Lounge", "lounge@muc.example", owned, func(string) bool { return false })
	if got == "Lounge" || got == "" {
		t.Fatalf("stem: %q", got)
	}
	again := ChooseStem("Lounge", "lounge@muc.example", map[string]string{got: "lounge@muc.example"}, nil)
	if again != got {
		t.Fatalf("owned stem changed: %q", again)
	}
}

func openDB(t *testing.T) *storage.DB {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "nurix.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestGrabbingOverride(t *testing.T) {
	c := New(nil)
	c.UseDB(openDB(t))
	c.UseURLGrabber(false)
	conv := "ada@example.com"
	if c.Grabbing(conv) {
		t.Fatal("default off")
	}
	if _, err := c.ToggleURLGrab(conv); err != nil {
		t.Fatal(err)
	}
	if !c.Grabbing(conv) {
		t.Fatal("explicit on should beat the default")
	}
	c.UseURLGrabber(true)
	if _, err := c.ToggleURLGrab(conv); err != nil {
		t.Fatal(err)
	}
	if c.Grabbing(conv) {
		t.Fatal("explicit off should beat a default of on")
	}
}

func TestAppendNewURLs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Ada.txt")
	if err := appendNewURLs(path, []string{"https://example.org/a"}); err != nil {
		t.Fatal(err)
	}
	if err := appendNewURLs(path, []string{"https://example.org/a", "https://example.org/b"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "https://example.org/a\nhttps://example.org/b\n" {
		t.Fatalf("file: %q", raw)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode: %o", info.Mode().Perm())
	}
}

func TestIncomingMessageIsGrabbedIntoChatFile(t *testing.T) {
	dir := t.TempDir()
	db := openDB(t)
	_ = db.SetChatName("ada@example.com", "Ada", false)
	c := New(nil)
	c.UseDB(db)
	c.UseURLGrabber(true)
	c.UseSaveDirs(dir, "")
	c.emit(Event{Type: EventMessage, Chat: ChatMessage{ID: "1", ConvJID: "ada@example.com", From: "ada@example.com", Body: "look https://example.org/ada", Time: time.Now()}})
	c.emit(Event{Type: EventMessage, Chat: ChatMessage{ID: "1", ConvJID: "ada@example.com", From: "ada@example.com", Body: "look https://example.org/ada", Time: time.Now()}})
	raw, err := os.ReadFile(filepath.Join(dir, "Ada.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "https://example.org/ada\n" {
		t.Fatalf("file = %q", raw)
	}
}

func TestMentions(t *testing.T) {
	if !Mentions("hey alice, look", "alice") || !Mentions("ALICE!", "alice") {
		t.Fatal("expected a mention")
	}
	if Mentions("malice aforethought", "alice") || Mentions("", "alice") {
		t.Fatal("not a mention")
	}
}
