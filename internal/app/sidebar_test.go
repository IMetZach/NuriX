// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"testing"

	"gitlab.com/nurinet/nurix/internal/xmpp"
)

func TestSidebarBands(t *testing.T) {
	lines := sidebarLines([]xmppclient.RosterItem{
		{JID: "room@muc.example", Name: "Lounge", IsRoom: true},
		{JID: "a@example.com", Name: "Ada"},
	})
	var headers, chats []string
	for _, line := range lines {
		switch line.Kind {
		case sideHeader:
			headers = append(headers, line.Text)
		case sideChat:
			chats = append(chats, line.JID)
		}
	}
	if len(headers) != 2 || headers[0] != "Direct messages" || headers[1] != "Group Chats" {
		t.Fatalf("headers = %v", headers)
	}
	if len(chats) != 2 || chats[0] != "a@example.com" || chats[1] != "room@muc.example" {
		t.Fatalf("chats = %v", chats)
	}
	if got, ok := chatAt(lines, 1); !ok || got.JID != "room@muc.example" {
		t.Fatalf("cursor 1 = %+v ok=%v", got, ok)
	}
	if cursorForJID(lines, "room@muc.example") != 1 {
		t.Fatal("room cursor")
	}
}

func TestSidebarEmpty(t *testing.T) {
	lines := sidebarLines(nil)
	if selectableCount(lines) != 0 {
		t.Fatalf("selectable = %d", selectableCount(lines))
	}
	dims := 0
	for _, line := range lines {
		if line.Kind == sideDim {
			dims++
		}
	}
	if dims != 2 {
		t.Fatalf("placeholders = %d", dims)
	}
}
