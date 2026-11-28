// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import "gitlab.com/nurinet/nurix/internal/xmpp"

// sideKind is one row of the left sidebar.
type sideKind int

const (
	sideHeader sideKind = iota
	sideGap
	sideDim
	sideChat
)

// sideLine is a header, a placeholder, or a selectable chat.
type sideLine struct {
	Kind sideKind
	JID  string
	Text string
}

// sidebarLines draws direct messages, then group chats. Headers are not selectable.
func sidebarLines(roster []xmppclient.RosterItem) []sideLine {
	var dms, rooms []xmppclient.RosterItem
	for _, item := range roster {
		if item.IsRoom {
			rooms = append(rooms, item)
			continue
		}
		dms = append(dms, item)
	}
	lines := []sideLine{{Kind: sideHeader, Text: "Direct messages"}}
	if len(dms) == 0 {
		lines = append(lines, sideLine{Kind: sideDim, Text: "  —"})
	}
	for _, item := range dms {
		lines = append(lines, sideLine{Kind: sideChat, JID: item.JID, Text: displayName(item)})
	}
	lines = append(lines, sideLine{Kind: sideGap}, sideLine{Kind: sideHeader, Text: "Group Chats"})
	if len(rooms) == 0 {
		lines = append(lines, sideLine{Kind: sideDim, Text: "  —"})
	}
	for _, item := range rooms {
		lines = append(lines, sideLine{Kind: sideChat, JID: item.JID, Text: displayName(item)})
	}
	return lines
}

func selectableCount(lines []sideLine) int {
	n := 0
	for _, line := range lines {
		if line.Kind == sideChat {
			n++
		}
	}
	return n
}

func chatAt(lines []sideLine, cursor int) (sideLine, bool) {
	n := 0
	for _, line := range lines {
		if line.Kind != sideChat {
			continue
		}
		if n == cursor {
			return line, true
		}
		n++
	}
	return sideLine{}, false
}

func cursorForJID(lines []sideLine, jid string) int {
	n := 0
	for _, line := range lines {
		if line.Kind != sideChat {
			continue
		}
		if line.JID == jid {
			return n
		}
		n++
	}
	return 0
}
