// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"sort"
	"strings"
	"time"

	"github.com/sahilm/fuzzy"

	"gitlab.com/nurinet/nurix/internal/xmpp"
)

// filterChats orders chats by the latest message, then fuzzy-filters name and JID.
func filterChats(roster []xmppclient.RosterItem, query string, recent map[string]time.Time) []xmppclient.RosterItem {
	ordered := append([]xmppclient.RosterItem(nil), roster...)
	sort.SliceStable(ordered, func(i, j int) bool {
		ti := recent[ordered[i].JID]
		tj := recent[ordered[j].JID]
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return strings.ToLower(displayName(ordered[i])) < strings.ToLower(displayName(ordered[j]))
	})
	query = strings.TrimSpace(query)
	if query == "" {
		return ordered
	}
	targets := make([]string, len(ordered))
	for i, item := range ordered {
		targets[i] = displayName(item) + " " + item.JID
	}
	matches := fuzzy.Find(query, targets)
	out := make([]xmppclient.RosterItem, 0, len(matches))
	for _, match := range matches {
		out = append(out, ordered[match.Index])
	}
	return out
}

func (m Model) switcherKey(name string) bool {
	want := m.cfg.Keybindings.QuickSwitcher
	if want == "" {
		want = "ctrl+k"
	}
	return name == want || name == "cmd+k" || name == "super+k"
}
