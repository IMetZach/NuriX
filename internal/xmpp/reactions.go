// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"encoding/xml"
	"errors"
	"time"

	"mellium.im/xmlstream"

	"github.com/IMetZach/NuriX/internal/storage"
)

// ToggleReaction adds emoji to your reactions on target, or removes it when
// it is already there, and sends your full set (XEP-0444).
func (c *Client) ToggleReaction(ctx context.Context, conv string, target storage.Message, emoji string) error {
	db := c.DB()
	if db == nil {
		return errors.New("no message store")
	}
	ref := refFor(target)
	self := c.SenderOf(ChatMessage{ConvJID: conv, Out: true, IsMUC: target.MUC, Nick: c.roomNick(conv)})
	own, err := db.OwnReactions(conv, ref, self)
	if err != nil {
		return err
	}
	var next []string
	removed := false
	for _, e := range own {
		if e == emoji {
			removed = true
			continue
		}
		next = append(next, e)
	}
	if !removed {
		next = append(next, emoji)
	}
	return c.SendReactions(ctx, conv, ref, next)
}

// SendReactions replaces your reactions on the message ref with emojis.
func (c *Client) SendReactions(ctx context.Context, conv, ref string, emojis []string) error {
	session, msg, isRoom, err := c.outgoing(conv)
	if err != nil {
		return err
	}
	var items []xml.TokenReader
	for _, e := range emojis {
		items = append(items, xmlstream.Wrap(xmlstream.Token(xml.CharData(e)), xml.StartElement{Name: xml.Name{Local: "reaction"}}))
	}
	payload := xmlstream.MultiReader(
		xmlstream.Wrap(xmlstream.MultiReader(items...), xml.StartElement{
			Name: xml.Name{Space: nsReactions, Local: "reactions"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: ref}},
		}),
		originID(msg.ID),
		storeHint(),
	)
	if err := session.Send(ctx, msg.Wrap(payload)); err != nil {
		return err
	}
	cm := ChatMessage{ID: msg.ID, ConvJID: conv, From: c.selfBare(), Out: true, IsMUC: isRoom, Target: ref, Reactions: emojis, Time: time.Now()}
	if isRoom {
		cm.Nick = c.roomNick(conv)
	}
	c.emit(Event{Type: EventReaction, Chat: cm})
	return nil
}
