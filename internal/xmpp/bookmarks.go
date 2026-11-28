// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/bookmarks"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"
)

// Bookmark is a PEP conference bookmark.
type Bookmark struct {
	JID      string
	Name     string
	Nick     string
	Autojoin bool
}

// FetchBookmarks loads PEP native bookmarks.
func (c *Client) FetchBookmarks(ctx context.Context) ([]Bookmark, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return nil, fmt.Errorf("not connected")
	}
	iter := bookmarks.Fetch(ctx, session)
	defer iter.Close()
	var out []Bookmark
	for iter.Next() {
		ch := iter.Bookmark()
		out = append(out, Bookmark{
			JID:      ch.JID.Bare().String(),
			Name:     ch.Name,
			Nick:     ch.Nick,
			Autojoin: ch.Autojoin,
		})
	}
	if err := iter.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// PublishBookmark stores or updates a conference bookmark. XEP-0402 needs
// publish options that keep every item; without them a server keeps one
// bookmark and each publish replaces the list. A node created earlier with
// other settings is reconfigured once and the publish is retried.
func (c *Client) PublishBookmark(ctx context.Context, roomJID, name, nick string, autojoin bool) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	j, err := jid.Parse(roomJID)
	if err != nil {
		return err
	}
	if name == "" {
		name = j.Bare().String()
	}
	if nick == "" {
		nick = c.jid.Localpart()
	}
	ch := bookmarks.Channel{JID: j.Bare(), Name: name, Nick: nick, Autojoin: autojoin}
	err = session.UnmarshalIQElement(ctx, bookmarkPublish(ch), stanza.IQ{Type: stanza.SetIQ}, nil)
	var se stanza.Error
	if errors.As(err, &se) && se.Condition == stanza.Conflict {
		if cerr := session.UnmarshalIQElement(ctx, bookmarkConfigure(), stanza.IQ{Type: stanza.SetIQ}, nil); cerr != nil {
			return fmt.Errorf("bookmark node: %w", cerr)
		}
		err = session.UnmarshalIQElement(ctx, bookmarkPublish(ch), stanza.IQ{Type: stanza.SetIQ}, nil)
	}
	return err
}

const (
	nsPubSub      = "http://jabber.org/protocol/pubsub"
	nsPubSubOwner = "http://jabber.org/protocol/pubsub#owner"
	nsDataForm    = "jabber:x:data"
)

// bookmarkOptions are the node settings XEP-0402 asks for.
func bookmarkOptions(formType string) xml.TokenReader {
	field := func(v, value, typ string) xml.TokenReader {
		attrs := []xml.Attr{{Name: xml.Name{Local: "var"}, Value: v}}
		if typ != "" {
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "type"}, Value: typ})
		}
		return xmlstream.Wrap(
			xmlstream.Wrap(xmlstream.Token(xml.CharData(value)), xml.StartElement{Name: xml.Name{Local: "value"}}),
			xml.StartElement{Name: xml.Name{Local: "field"}, Attr: attrs},
		)
	}
	return xmlstream.Wrap(xmlstream.MultiReader(
		field("FORM_TYPE", formType, "hidden"),
		field("pubsub#persist_items", "true", ""),
		field("pubsub#max_items", "max", ""),
		field("pubsub#send_last_published_item", "never", ""),
		field("pubsub#access_model", "whitelist", ""),
	), xml.StartElement{Name: xml.Name{Space: nsDataForm, Local: "x"}, Attr: []xml.Attr{{Name: xml.Name{Local: "type"}, Value: "submit"}}})
}

func bookmarkPublish(ch bookmarks.Channel) xml.TokenReader {
	item := xmlstream.Wrap(ch.TokenReader(), xml.StartElement{
		Name: xml.Name{Local: "item"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: ch.JID.String()}},
	})
	publish := xmlstream.Wrap(item, xml.StartElement{
		Name: xml.Name{Local: "publish"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "node"}, Value: bookmarks.NS}},
	})
	options := xmlstream.Wrap(bookmarkOptions("http://jabber.org/protocol/pubsub#publish-options"),
		xml.StartElement{Name: xml.Name{Local: "publish-options"}})
	return xmlstream.Wrap(xmlstream.MultiReader(publish, options), xml.StartElement{Name: xml.Name{Space: nsPubSub, Local: "pubsub"}})
}

func bookmarkConfigure() xml.TokenReader {
	configure := xmlstream.Wrap(bookmarkOptions("http://jabber.org/protocol/pubsub#node_config"), xml.StartElement{
		Name: xml.Name{Local: "configure"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "node"}, Value: bookmarks.NS}},
	})
	return xmlstream.Wrap(configure, xml.StartElement{Name: xml.Name{Space: nsPubSubOwner, Local: "pubsub"}})
}

// DeleteBookmark removes a conference bookmark.
func (c *Client) DeleteBookmark(ctx context.Context, roomJID string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	j, err := jid.Parse(roomJID)
	if err != nil {
		return err
	}
	return bookmarks.Delete(ctx, session, j.Bare())
}

// AutoJoinBookmarks joins all bookmarked rooms with autojoin=true.
func (c *Client) AutoJoinBookmarks(ctx context.Context) {
	list, err := c.FetchBookmarks(ctx)
	if err != nil {
		c.log.Warn("bookmarks fetch", "err", err)
		c.emit(Event{Type: EventStatus, Message: "bookmarks unavailable"})
		return
	}
	infos := make([]BookmarkInfo, 0, len(list))
	for _, b := range list {
		infos = append(infos, BookmarkInfo{
			JID: b.JID, Name: b.Name, Nick: b.Nick, Autojoin: b.Autojoin,
		})
	}
	c.emit(Event{Type: EventBookmarks, Bookmarks: infos, Message: fmt.Sprintf("%d bookmarks", len(list))})
	for _, b := range list {
		if !b.Autojoin {
			continue
		}
		if err := c.JoinRoom(ctx, b.JID, b.Nick); err != nil {
			c.log.Warn("autojoin", "room", b.JID, "err", err)
			continue
		}
		if b.Name != "" {
			c.setRoomName(b.JID, b.Name)
		}
	}
}

// setRoomName labels a joined room, usually from its bookmark.
func (c *Client) setRoomName(room, name string) {
	c.mu.Lock()
	meta := c.roomMeta[room]
	if meta == nil {
		c.mu.Unlock()
		return
	}
	meta.Name = name
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventRoster, Roster: snap})
}
