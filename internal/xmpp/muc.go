package xmppclient

import (
	"context"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/muc"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/ping"
	"mellium.im/xmpp/stanza"
)

const nsOccupantID = "urn:xmpp:occupant-id:0"

func (c *Client) occupantMuxOpts() []mux.Option {
	return []mux.Option{
		mux.MessageFunc(stanza.GroupChatMessage, xml.Name{Space: nsOccupantID, Local: "occupant-id"}, c.handleOccupantIDMessage),
	}
}

func parseOccupantID(start xml.StartElement) string {
	if start.Name.Space != nsOccupantID || start.Name.Local != "occupant-id" {
		return ""
	}
	for _, a := range start.Attr {
		if a.Name.Local == "id" {
			return a.Value
		}
	}
	return ""
}

func (c *Client) trackOccupantID(room, nick, oid string) {
	var nickChange string
	c.mu.Lock()
	if c.occupantIDs == nil {
		c.occupantIDs = make(map[string]map[string]string)
	}
	if c.occupantNicks == nil {
		c.occupantNicks = make(map[string]map[string]string)
	}
	if c.occupantIDs[room] == nil {
		c.occupantIDs[room] = make(map[string]string)
	}
	if c.occupantNicks[room] == nil {
		c.occupantNicks[room] = make(map[string]string)
	}
	if oid == "" {
		if old := c.occupantIDs[room][nick]; old != "" {
			delete(c.occupantNicks[room], old)
		}
		delete(c.occupantIDs[room], nick)
		c.mu.Unlock()
		return
	}
	if prevNick, ok := c.occupantNicks[room][oid]; ok && prevNick != "" && prevNick != nick {
		delete(c.occupantIDs[room], prevNick)
		nickChange = fmt.Sprintf("nick change in %s: %s → %s", room, prevNick, nick)
	}
	c.occupantIDs[room][nick] = oid
	c.occupantNicks[room][oid] = nick
	c.mu.Unlock()
	if nickChange != "" {
		c.emit(Event{Type: EventStatus, Message: nickChange})
	}
}

func (c *Client) occupantIDForNick(room, nick string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupantIDs == nil {
		return ""
	}
	return c.occupantIDs[room][nick]
}

func (c *Client) handleOccupantIDMessage(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return nil
	}
	oid := parseOccupantID(start)
	_ = xml.NewTokenDecoder(t).Skip()
	if oid == "" || msg.Type != stanza.GroupChatMessage {
		return nil
	}
	room := msg.From.Bare().String()
	nick := msg.From.Resourcepart()
	if nick != "" {
		c.trackOccupantID(room, nick, oid)
	}
	if msg.ID != "" {
		c.mu.Lock()
		if c.pendingOccupant == nil {
			c.pendingOccupant = make(map[string]string)
		}
		c.pendingOccupant[msg.ID] = oid
		c.mu.Unlock()
	}
	return nil
}

func (c *Client) roomOccupantBares(room string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := c.occupants[room]
	out := make([]string, 0, len(m))
	seen := map[string]bool{}
	for _, bare := range m {
		if bare == "" || seen[bare] || bare == c.jid.Bare().String() {
			continue
		}
		seen[bare] = true
		out = append(out, bare)
	}
	return out
}

func (c *Client) trackOccupant(room, nick, realBare string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupants == nil {
		c.occupants = make(map[string]map[string]string)
	}
	if c.occupants[room] == nil {
		c.occupants[room] = make(map[string]string)
	}
	if nick == "" {
		return
	}
	// Empty realBare with existing key: leave (caller deletes by clearing via unavailable path).
	// Convention: realBare "" and delete flag — use removeOccupant for leave.
	c.occupants[room][nick] = realBare
}

func (c *Client) removeOccupant(room, nick string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupants != nil && c.occupants[room] != nil {
		delete(c.occupants[room], nick)
	}
}

func (c *Client) occupantRealJID(room, nick string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupants == nil {
		return ""
	}
	return c.occupants[room][nick]
}

func (c *Client) startMUCSelfPing(ctx context.Context) {
	go func() {
		t := time.NewTicker(90 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.mu.Lock()
				session := c.session
				rooms := make([]string, 0, len(c.rooms))
				for r := range c.rooms {
					rooms = append(rooms, r)
				}
				c.mu.Unlock()
				if session == nil {
					continue
				}
				for _, room := range rooms {
					to, err := jid.Parse(room)
					if err != nil {
						continue
					}
					pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
					err = ping.Send(pingCtx, session, to.Bare())
					cancel()
					if err != nil {
						c.emit(Event{Type: EventStatus, Message: fmt.Sprintf("muc self-ping failed for %s — try rejoin", room)})
					}
				}
			}
		}
	}()
}

func parseMUCUserItem(d *xml.Decoder, start xml.StartElement) (realJID string) {
	// Decode nested item within x muc#user
	if start.Name.Space != "http://jabber.org/protocol/muc#user" {
		_ = d.Skip()
		return ""
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return ""
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "item" {
				for _, a := range el.Attr {
					if a.Name.Local == "jid" {
						if j, err := jid.Parse(a.Value); err == nil {
							realJID = j.Bare().String()
						}
					}
				}
				_ = d.Skip()
			} else {
				_ = d.Skip()
			}
		case xml.EndElement:
			if el.Name.Local == start.Name.Local {
				return realJID
			}
		}
	}
}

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

// InviteToRoom sends a direct MUC invitation (XEP-0249) to inviteeBare.
func (c *Client) InviteToRoom(ctx context.Context, roomBare, inviteeBare, reason string) error {
	c.mu.Lock()
	session := c.session
	_, joined := c.rooms[roomBare]
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	if !joined {
		return fmt.Errorf("not in room %s", roomBare)
	}
	room, err := jid.Parse(roomBare)
	if err != nil {
		return err
	}
	to, err := jid.Parse(inviteeBare)
	if err != nil {
		return err
	}
	inv := muc.Invitation{JID: room.Bare(), Reason: reason}
	if err := muc.Invite(ctx, to.Bare(), inv, session); err != nil {
		return err
	}
	c.emit(Event{Type: EventStatus, Message: fmt.Sprintf("invited %s to %s", to.Bare().String(), room.Bare().String())})
	return nil
}
