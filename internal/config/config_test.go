// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsMatchNuriMat(t *testing.T) {
	c := Default()
	k := c.Keybindings
	if c.UI.Theme != "monokai-neon" || c.UI.RoomListWidth != 30 || c.UI.MemberListWidth != 24 || !c.UI.ShowRoomList || !c.UI.ShowMembers {
		t.Fatalf("ui = %+v", c.UI)
	}
	want := []string{k.CommandPalette, k.QuickSwitcher, k.ToggleRoomList, k.ToggleMembers, k.NextRoom, k.PrevMessage, k.NextMessage, k.Reply, k.React, k.Redact, k.Edit}
	got := []string{"ctrl+p", "ctrl+k", "ctrl+b", "ctrl+shift+b", "ctrl+n", "ctrl+[", "ctrl+]", "ctrl+r", "ctrl+y", "ctrl+x", "ctrl+e"}
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("key %d = %q, want %q", i, want[i], got[i])
		}
	}
	if c.MCP.Enabled {
		t.Fatal("mcp must default off")
	}
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Theme != "monokai-neon" || cfg.Path == "" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoadReadsOldKeys(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	dir := filepath.Join(root, "nurix")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `
[ui]
theme = "custom-theme"
roster_width = 40
show_members = false

[keybindings]
next_chat = "ctrl+j"

[[accounts]]
jid = "a@example.com"
resource = "test"
`
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Theme != "custom-theme" || cfg.UI.RoomListWidth != 40 || cfg.UI.ShowMembers || !cfg.UI.ShowRoomList {
		t.Fatalf("ui = %+v", cfg.UI)
	}
	if cfg.Keybindings.NextRoom != "ctrl+j" || cfg.Keybindings.CommandPalette != "ctrl+p" {
		t.Fatalf("keys = %+v", cfg.Keybindings)
	}
	a, ok := cfg.PrimaryAccount()
	if !ok || a.JID != "a@example.com" || a.Resource != "test" {
		t.Fatalf("account = %+v ok=%v", a, ok)
	}
}

func TestLoadFileExplicit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "work.toml")
	if err := os.WriteFile(path, []byte("[ui]\ntheme = \"from-file\"\nroom_list_width = 22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Theme != "from-file" || cfg.UI.RoomListWidth != 22 || cfg.ConfigDir != dir || cfg.Path != path {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.UseCommandIDs([]string{"about", "join"})
	cfg.Keybindings.Commands["about"] = "ctrl+o"
	cfg.SetPrimaryJID("me@example.com")
	cfg.UI.ShowMembers = false
	cfg.Features.URLGrabber = true
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(strings.ToLower(string(raw)), "password =") {
		t.Fatal("a password key was written")
	}
	back, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Keybindings.Commands["about"] != "ctrl+o" || back.UI.ShowMembers || !back.Features.URLGrabber {
		t.Fatalf("back = %+v", back)
	}
	if a, ok := back.PrimaryAccount(); !ok || a.JID != "me@example.com" {
		t.Fatalf("account = %+v", a)
	}
	if !strings.Contains(string(raw), "[mcp]\nenabled = false") {
		t.Fatalf("mcp missing:\n%s", raw)
	}
}

func TestStateDirOverride(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/tmp/xdg-state")
	c := Default()
	if dir, _ := c.StateDir(); dir != "/tmp/xdg-state/nurix" {
		t.Fatalf("state = %q", dir)
	}
	c.Paths.State = "/srv/nurix-work"
	if dir, _ := c.StateDir(); dir != "/srv/nurix-work" {
		t.Fatalf("state = %q", dir)
	}
}
