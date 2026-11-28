// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"unicode"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"
)

const (
	nsMUCAdmin = "http://jabber.org/protocol/muc#admin"
	nsMUCOwner = "http://jabber.org/protocol/muc#owner"
)

// adminItem changes one occupant's role or affiliation (XEP-0045 §8, §9).
func (c *Client) adminItem(ctx context.Context, room string, attrs []xml.Attr, reason string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return errors.New("not connected")
	}
	to, err := jid.Parse(room)
	if err != nil {
		return err
	}
	var inner xml.TokenReader
	if reason != "" {
		inner = xmlstream.Wrap(xmlstream.Token(xml.CharData(reason)), xml.StartElement{Name: xml.Name{Local: "reason"}})
	}
	item := xmlstream.Wrap(inner, xml.StartElement{Name: xml.Name{Local: "item"}, Attr: attrs})
	query := xmlstream.Wrap(item, xml.StartElement{Name: xml.Name{Space: nsMUCAdmin, Local: "query"}})
	return session.UnmarshalIQElement(ctx, query, stanza.IQ{Type: stanza.SetIQ, To: to.Bare()}, nil)
}

// Kick removes an occupant from a room by giving them the role none.
func (c *Client) Kick(ctx context.Context, room, nick, reason string) error {
	return c.adminItem(ctx, room, []xml.Attr{
		{Name: xml.Name{Local: "nick"}, Value: nick},
		{Name: xml.Name{Local: "role"}, Value: "none"},
	}, reason)
}

// Ban bars a bare JID from a room by making it an outcast.
func (c *Client) Ban(ctx context.Context, room, bare, reason string) error {
	if bare == "" {
		return errors.New("this room hides that person's JID")
	}
	return c.adminItem(ctx, room, []xml.Attr{
		{Name: xml.Name{Local: "jid"}, Value: bare},
		{Name: xml.Name{Local: "affiliation"}, Value: "outcast"},
	}, reason)
}

// MUCService is the account server's group chat service, once discovered.
func (c *Client) MUCService() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mucService.String()
}

// RoomJIDFor turns a room name into a JID on the account's MUC service.
// A name that is already a JID is kept.
func (c *Client) RoomJIDFor(name string) (string, error) {
	name = strings.TrimSpace(name)
	if strings.Contains(name, "@") {
		return name, nil
	}
	service := c.MUCService()
	if service == "" {
		return "", errors.New("no group chat service found on this server")
	}
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '.':
			b.WriteByte('-')
		}
	}
	local := strings.Trim(b.String(), "-")
	if local == "" {
		return "", errors.New("the room name has no letters or digits")
	}
	return local + "@" + service, nil
}

// CreateRoom joins a new room, accepts the server's default configuration as
// an instant room, and bookmarks it under name so it comes back next time.
func (c *Client) CreateRoom(ctx context.Context, name string) (string, error) {
	room, err := c.RoomJIDFor(name)
	if err != nil {
		return "", err
	}
	if err := c.JoinRoom(ctx, room, ""); err != nil {
		return "", err
	}
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session != nil {
		form := xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Space: nsDataForm, Local: "x"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "type"}, Value: "submit"}},
		})
		query := xmlstream.Wrap(form, xml.StartElement{Name: xml.Name{Space: nsMUCOwner, Local: "query"}})
		to, _ := jid.Parse(room)
		_ = session.UnmarshalIQElement(ctx, query, stanza.IQ{Type: stanza.SetIQ, To: to.Bare()}, nil)
	}
	label := strings.TrimSpace(name)
	if strings.Contains(label, "@") {
		label = ""
	}
	if err := c.PublishBookmark(ctx, room, label, c.roomNick(room), true); err != nil {
		c.log.Warn("bookmark new room", "err", err)
	}
	if label != "" {
		c.setRoomName(room, label)
	}
	return room, nil
}

// ForgetRoom leaves a room, removes its bookmark, and drops its stored history.
func (c *Client) ForgetRoom(ctx context.Context, room string) error {
	if c.IsJoinedRoom(room) {
		if err := c.LeaveRoom(ctx, room); err != nil {
			return err
		}
	}
	if err := c.DeleteBookmark(ctx, room); err != nil {
		c.log.Info("forget bookmark", "err", err)
	}
	if db := c.DB(); db != nil {
		return db.DeleteChat(room)
	}
	return nil
}

// SharedRooms lists joined rooms where bare is an occupant whose real JID
// the room shows.
func (c *Client) SharedRooms(bare string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for room, nicks := range c.occupants {
		if _, joined := c.rooms[room]; !joined {
			continue
		}
		for _, real := range nicks {
			if real == bare {
				out = append(out, room)
				break
			}
		}
	}
	return out
}
