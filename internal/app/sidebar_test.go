// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/IMetZach/NuriX/internal/config"
	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/ui"
	"github.com/IMetZach/NuriX/internal/xmpp"
)

func TestSidebarBandsAndOrder(t *testing.T) {
	roster := []xmppclient.RosterItem{
		{JID: "room@muc.example", Name: "Lounge", IsRoom: true},
		{JID: "ada@example.com", Name: "Ada"},
		{JID: "bob@example.com", Name: "Bob"},
		{JID: "me@example.com", Name: "Me"},
	}
	stored := []storage.Chat{
		{JID: "bob@example.com", LastActivity: 20},
		{JID: "ada@example.com", LastActivity: 10, Tag: tagFavourite},
		{JID: "gone@example.com", Name: "Gone", LastActivity: 5},
		{JID: "old@muc.example", Room: true, LastActivity: 50},
	}
	chats := buildChats(roster, stored, "me@example.com")
	lines := sidebarLines(chats)
	var headers, order []string
	for _, l := range lines {
		switch l.Kind {
		case lineHeader:
			headers = append(headers, l.Text)
		case lineChat:
			order = append(order, l.JID)
		}
	}
	if strings.Join(headers, "|") != "Direct messages|Group Chats" {
		t.Fatalf("headers = %v", headers)
	}
	want := "ada@example.com bob@example.com gone@example.com room@muc.example"
	if strings.Join(order, " ") != want {
		t.Fatalf("order = %v", order)
	}
}

func TestSidebarEmpty(t *testing.T) {
	dims := 0
	for _, l := range sidebarLines(nil) {
		if l.Kind == lineDim {
			dims++
		}
	}
	if dims != 2 {
		t.Fatalf("placeholders = %d", dims)
	}
}

func TestLabels(t *testing.T) {
	if chatLabel(Chat{JID: "ada@example.com"}) != "ada" {
		t.Fatal("localpart")
	}
	if displayLabel(Chat{JID: "a@b", Name: "Ada", Tag: tagLow}) != "low Ada" {
		t.Fatal("low priority word")
	}
}

func TestFilterChatsRecencyThenFuzzy(t *testing.T) {
	chats := []Chat{{JID: "a@x", Name: "Ada", LastActivity: 1}, {JID: "b@x", Name: "Bob", LastActivity: 2}}
	got := filterChats(chats, "")
	if got[0].JID != "b@x" {
		t.Fatalf("recency = %+v", got)
	}
	if got := filterChats(chats, "ad"); len(got) != 1 || got[0].JID != "a@x" {
		t.Fatalf("fuzzy = %+v", got)
	}
}

func TestColumnsMatchNuriMat(t *testing.T) {
	m := Model{cfg: config.Default(), width: 150, height: 42}
	l, c, r, h := m.columns()
	if l != 30 || r != 24 || c != 96 || h != 41 {
		t.Fatalf("columns = %d %d %d %d", l, c, r, h)
	}
	m.cfg.UI.ShowMembers = false
	if _, c, r, _ := m.columns(); r != 0 || c != 120 {
		t.Fatalf("hidden right = %d %d", c, r)
	}
}

func TestViewDrawsThreeColumnsAndStatus(t *testing.T) {
	cfg := config.Default()
	cfg.Path = t.TempDir() + "/config.toml"
	m := New(cfg, ui.MonokaiNeon(), xmppclient.New(nil), nil)
	m.width, m.height = 120, 30
	view := ansi.Strip(m.View())
	rows := strings.Split(view, "\n")
	if len(rows) != 30 {
		t.Fatalf("rows = %d", len(rows))
	}
	for _, want := range []string{"Direct messages", "Group Chats", "Members", "not connected"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in\n%s", want, view)
		}
	}
	if !strings.HasPrefix(rows[0], "┌") {
		t.Fatalf("top border missing: %q", rows[0])
	}
}
