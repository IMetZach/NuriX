// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"sort"
	"strings"

	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/xmpp"
)

// Tags stored locally for a chat. XMPP has no room tag.
const (
	tagFavourite = "favourite"
	tagLow       = "low"
)

// Chat is one row of the left sidebar: a contact or a joined room.
type Chat struct {
	JID          string
	Name         string
	Room         bool
	Presence     string
	Status       string
	Subject      string
	Encrypted    bool
	Tag          string
	LastActivity int64
}

// buildChats merges the live roster with chats the store knows. A contact
// with stored messages stays listed after it leaves the roster. A room is
// listed only while it is joined. Your own JID is never a direct message.
func buildChats(roster []xmppclient.RosterItem, stored []storage.Chat, self string) []Chat {
	byJID := map[string]storage.Chat{}
	for _, c := range stored {
		byJID[c.JID] = c
	}
	seen := map[string]bool{}
	var out []Chat
	for _, item := range roster {
		if item.JID == "" || item.JID == self || seen[item.JID] {
			continue
		}
		seen[item.JID] = true
		st := byJID[item.JID]
		out = append(out, Chat{
			JID:          item.JID,
			Name:         rosterName(item),
			Room:         item.IsRoom,
			Presence:     item.Presence,
			Status:       item.Status,
			Subject:      item.Subject,
			Tag:          st.Tag,
			LastActivity: st.LastActivity,
		})
	}
	for _, st := range stored {
		if st.JID == "" || st.JID == self || seen[st.JID] || st.Room || st.LastActivity == 0 {
			continue
		}
		seen[st.JID] = true
		out = append(out, Chat{JID: st.JID, Name: st.Name, Presence: "unavailable", Tag: st.Tag, LastActivity: st.LastActivity})
	}
	return out
}

func rosterName(item xmppclient.RosterItem) string {
	name := strings.TrimSpace(item.Name)
	if name != "" && name != item.JID {
		return name
	}
	return ""
}

// chatLabel is the name shown for a chat: the roster or room name, else the
// localpart of the JID.
func chatLabel(c Chat) string {
	if name := strings.TrimSpace(c.Name); name != "" && name != c.JID {
		return name
	}
	if at := strings.IndexByte(c.JID, '@'); at > 0 {
		return c.JID[:at]
	}
	return c.JID
}

// displayLabel adds the low-priority word, as NuriMat does. The favourite
// mark is drawn by the view.
func displayLabel(c Chat) string {
	label := chatLabel(c)
	if c.Tag == tagLow {
		label = "low " + label
	}
	return label
}

func tagRank(tag string) int {
	switch tag {
	case tagFavourite:
		return 2
	case tagLow:
		return 0
	default:
		return 1
	}
}

func sortBand(chats []Chat) {
	sort.SliceStable(chats, func(i, j int) bool {
		if ri, rj := tagRank(chats[i].Tag), tagRank(chats[j].Tag); ri != rj {
			return ri > rj
		}
		if chats[i].LastActivity != chats[j].LastActivity {
			return chats[i].LastActivity > chats[j].LastActivity
		}
		return strings.ToLower(chatLabel(chats[i])) < strings.ToLower(chatLabel(chats[j]))
	})
}

// lineKind distinguishes headers, gaps, and selectable chats.
type lineKind int

const (
	lineHeader lineKind = iota
	lineGap
	lineDim
	lineChat
)

// sideLine is one row of the left sidebar.
type sideLine struct {
	Kind lineKind
	JID  string
	Text string
}

func (l sideLine) selectable() bool { return l.Kind == lineChat }

// sidebarLines draws direct messages, then group chats, each band ordered by
// tag and then by the latest message.
func sidebarLines(chats []Chat) []sideLine {
	var dms, rooms []Chat
	for _, c := range chats {
		if c.Room {
			rooms = append(rooms, c)
		} else {
			dms = append(dms, c)
		}
	}
	sortBand(dms)
	sortBand(rooms)
	lines := []sideLine{{Kind: lineHeader, Text: "Direct messages"}}
	if len(dms) == 0 {
		lines = append(lines, sideLine{Kind: lineDim, Text: "  —"})
	}
	for _, c := range dms {
		lines = append(lines, sideLine{Kind: lineChat, JID: c.JID, Text: "  " + displayLabel(c)})
	}
	lines = append(lines, sideLine{Kind: lineGap}, sideLine{Kind: lineHeader, Text: "Group Chats"})
	if len(rooms) == 0 {
		lines = append(lines, sideLine{Kind: lineDim, Text: "  —"})
	}
	for _, c := range rooms {
		lines = append(lines, sideLine{Kind: lineChat, JID: c.JID, Text: "  " + displayLabel(c)})
	}
	return lines
}
