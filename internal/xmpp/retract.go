// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"encoding/xml"
	"errors"
	"time"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"

	"github.com/IMetZach/NuriX/internal/storage"
)

const retractFallback = "This person attempted to retract a previous message, but it's unsupported by your client."

// Retract withdraws one of your own messages (XEP-0424). In a room the
// target is the room's stanza id, so a room that assigns none cannot be used.
func (c *Client) Retract(ctx context.Context, conv string, target storage.Message) error {
	if !target.Out {
		return errors.New("only your own message can be retracted")
	}
	ref := refFor(target)
	if target.MUC && target.StanzaID == "" {
		return errors.New("this room did not give the message an id to retract")
	}
	session, msg, isRoom, err := c.outgoing(conv)
	if err != nil {
		return err
	}
	payload := xmlstream.MultiReader(
		xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Space: nsRetract, Local: "retract"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: ref}},
		}),
		xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Space: nsFallback, Local: "fallback"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "for"}, Value: nsRetract}},
		}),
		bodyElement(retractFallback),
		originID(msg.ID),
		storeHint(),
	)
	if err := session.Send(ctx, msg.Wrap(payload)); err != nil {
		return err
	}
	cm := ChatMessage{ID: msg.ID, ConvJID: conv, From: c.selfBare(), Out: true, IsMUC: isRoom, Target: ref, Time: time.Now()}
	if isRoom {
		cm.Nick = c.roomNick(conv)
	}
	c.emit(Event{Type: EventRetract, Chat: cm})
	return nil
}

// Moderate asks a room to retract someone else's message (XEP-0425). The
// room announces the retraction to everyone, this client included.
func (c *Client) Moderate(ctx context.Context, room string, target storage.Message, reason string) error {
	if target.StanzaID == "" {
		return errors.New("this room did not give the message an id to moderate")
	}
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
	inner := []xml.TokenReader{xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsRetract, Local: "retract"}})}
	if reason != "" {
		inner = append(inner, xmlstream.Wrap(xmlstream.Token(xml.CharData(reason)), xml.StartElement{Name: xml.Name{Local: "reason"}}))
	}
	payload := xmlstream.Wrap(xmlstream.MultiReader(inner...), xml.StartElement{
		Name: xml.Name{Space: nsModerate, Local: "moderate"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: target.StanzaID}},
	})
	return session.UnmarshalIQElement(ctx, payload, stanza.IQ{Type: stanza.SetIQ, To: to.Bare()}, nil)
}
