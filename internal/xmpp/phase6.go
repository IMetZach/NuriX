package xmppclient

import (
	"sort"
	"strings"
	"unicode"
)

// roomNick returns our nick in a joined room (fallback: account localpart).
func (c *Client) roomNick(roomBare string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if meta := c.roomMeta[roomBare]; meta != nil && meta.Nick != "" {
		return meta.Nick
	}
	if c.jid.Localpart() != "" {
		return c.jid.Localpart()
	}
	return "nurix"
}

// mucDisplayNick picks a human MUC nick for chat attribution.
// Never returns a raw occupant-id as the visible label.
func (c *Client) mucDisplayNick(roomBare, resourceNick, occupantID string, out bool) string {
	if out {
		return c.roomNick(roomBare)
	}
	nick := strings.TrimSpace(resourceNick)
	if nick != "" && !looksLikeOccupantID(nick) {
		return nick
	}
	if occupantID != "" {
		c.mu.Lock()
		mapped := ""
		if c.occupantNicks != nil {
			mapped = c.occupantNicks[roomBare][occupantID]
		}
		c.mu.Unlock()
		if mapped != "" && !looksLikeOccupantID(mapped) {
			return mapped
		}
	}
	if nick != "" {
		// Resource present but looks opaque — still prefer it over "?" if mapped failed.
		if !looksLikeOccupantID(nick) {
			return nick
		}
	}
	return "?"
}

// looksLikeOccupantID heuristically detects opaque XEP-0421 ids mistaken for nicks.
func looksLikeOccupantID(s string) bool {
	if len(s) < 20 {
		return false
	}
	// Occupant ids are typically long hex / base64 without spaces.
	for _, r := range s {
		if unicode.IsSpace(r) {
			return false
		}
	}
	hexish := 0
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			hexish++
		}
	}
	if float64(hexish)/float64(len(s)) > 0.85 {
		return true
	}
	// Long base64-ish blobs
	b64 := 0
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '+' || r == '/' || r == '=' || r == '-' || r == '_' {
			b64++
		}
	}
	return len(s) >= 32 && float64(b64)/float64(len(s)) > 0.95
}

// RoomOccupants returns current participants for a joined room.
func (c *Client) RoomOccupants(roomBare string) []OccupantInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	nicks := map[string]struct{}{}
	if c.occupants != nil {
		for n := range c.occupants[roomBare] {
			nicks[n] = struct{}{}
		}
	}
	if c.occupantIDs != nil {
		for n := range c.occupantIDs[roomBare] {
			nicks[n] = struct{}{}
		}
	}
	out := make([]OccupantInfo, 0, len(nicks))
	for n := range nicks {
		info := OccupantInfo{Nick: n, Available: true}
		if c.occupants != nil {
			info.RealJID = c.occupants[roomBare][n]
		}
		if c.occupantIDs != nil {
			info.OccupantID = c.occupantIDs[roomBare][n]
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Nick) < strings.ToLower(out[j].Nick)
	})
	return out
}

// IsJoinedRoom reports whether bare is a currently joined MUC.
func (c *Client) IsJoinedRoom(bare string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.rooms[bare]
	return ok
}
