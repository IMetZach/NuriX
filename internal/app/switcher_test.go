// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"testing"
	"time"

	"gitlab.com/nurinet/nurix/internal/xmpp"
)

func TestFilterChatsRecentThenFuzzy(t *testing.T) {
	roster := []xmppclient.RosterItem{
		{JID: "old@example.com", Name: "Old"},
		{JID: "ada@example.com", Name: "Ada"},
		{JID: "room@muc.example", Name: "Lounge", IsRoom: true},
	}
	recent := map[string]time.Time{
		"ada@example.com":  time.Unix(20, 0),
		"room@muc.example": time.Unix(10, 0),
		"old@example.com":  time.Unix(1, 0),
	}
	all := filterChats(roster, "", recent)
	if all[0].JID != "ada@example.com" || all[1].JID != "room@muc.example" {
		t.Fatalf("order = %+v", all)
	}
	got := filterChats(roster, "lou", recent)
	if len(got) != 1 || got[0].Name != "Lounge" {
		t.Fatalf("filter = %+v", got)
	}
}
