// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"sort"
	"strings"

	"github.com/sahilm/fuzzy"
)

// byRecency returns a copy of chats, newest activity first.
func byRecency(chats []Chat) []Chat {
	out := append([]Chat(nil), chats...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].LastActivity != out[j].LastActivity {
			return out[i].LastActivity > out[j].LastActivity
		}
		return strings.ToLower(chatLabel(out[i])) < strings.ToLower(chatLabel(out[j]))
	})
	return out
}

// filterChats fuzzy-filters on the label and JID. An empty query keeps recency order.
func filterChats(chats []Chat, query string) []Chat {
	ordered := byRecency(chats)
	query = strings.TrimSpace(query)
	if query == "" {
		return ordered
	}
	targets := make([]string, len(ordered))
	for i, c := range ordered {
		targets[i] = chatLabel(c) + " " + c.JID
	}
	matches := fuzzy.Find(query, targets)
	out := make([]Chat, 0, len(matches))
	for _, match := range matches {
		out = append(out, ordered[match.Index])
	}
	return out
}
