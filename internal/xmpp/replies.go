// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"encoding/xml"
	"strconv"
	"strings"
	"time"

	"mellium.im/xmlstream"

	"github.com/IMetZach/NuriX/internal/storage"
)

// replyQuote is the XEP-0428 fallback line for clients without XEP-0461.
func replyQuote(parentNick, parentBody string) string {
	snippet := strings.TrimSpace(strings.ReplaceAll(parentBody, "\n", " "))
	if r := []rune(snippet); len(r) > 80 {
		snippet = string(r[:80]) + "…"
	}
	if parentNick != "" {
		return "> " + parentNick + ": " + snippet + "\n"
	}
	return "> " + snippet + "\n"
}

// SendReply answers parent with an XEP-0461 reply and an XEP-0428 fallback
// quote. In a chat that would be encrypted, the quote is sent through
// SendChat so the text stays encrypted.
func (c *Client) SendReply(ctx context.Context, conv string, parent storage.Message, body string) error {
	if c.wouldEncrypt(conv) {
		return c.SendChat(ctx, conv, replyQuote(c.authorNick(parent), parent.Body)+body)
	}
	session, msg, isRoom, err := c.outgoing(conv)
	if err != nil {
		return err
	}
	ref := refFor(parent)
	author := parent.Sender
	if !isRoom {
		author = conv
		if parent.Out {
			author = c.selfBare()
		}
	}
	quote := replyQuote(c.authorNick(parent), parent.Body)
	full := quote + body
	parts := []xml.TokenReader{
		bodyElement(full),
		originID(msg.ID),
		xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Space: nsReply, Local: "reply"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "to"}, Value: author}, {Name: xml.Name{Local: "id"}, Value: ref}},
		}),
		xmlstream.Wrap(
			xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Local: "body"}, Attr: []xml.Attr{
				{Name: xml.Name{Local: "start"}, Value: "0"},
				{Name: xml.Name{Local: "end"}, Value: strconv.Itoa(len([]rune(quote)))},
			}}),
			xml.StartElement{Name: xml.Name{Space: nsFallback, Local: "fallback"}, Attr: []xml.Attr{{Name: xml.Name{Local: "for"}, Value: nsReply}}},
		),
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsChatStates, Local: "active"}}),
	}
	if !isRoom {
		parts = append(parts,
			xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsReceipts, Local: "request"}}),
			xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsMarkers, Local: "markable"}}))
	}
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(parts...))); err != nil {
		return err
	}
	cm := ChatMessage{
		ID: msg.ID, ConvJID: conv, From: c.selfBare(), To: conv, Body: body, Out: true,
		IsMUC: isRoom, IsMe: isMeCommand(body), Time: time.Now(), ReplyTo: ref,
	}
	if isRoom {
		cm.Nick = c.roomNick(conv)
	} else {
		cm.Receipt = "requested"
	}
	c.emit(Event{Type: EventMessage, Chat: cm})
	return nil
}

func (c *Client) authorNick(m storage.Message) string {
	if m.MUC {
		return m.Nick
	}
	if m.Out {
		return localOf(c.selfBare())
	}
	if db := c.DB(); db != nil {
		return db.ChatName(m.Conv)
	}
	return localOf(m.Sender)
}

func localOf(bare string) string {
	if i := strings.IndexByte(bare, '@'); i > 0 {
		return bare[:i]
	}
	return bare
}

// WouldEncrypt reports whether SendChat would encrypt a message to conv:
// OMEMO is on, OX is preferred for it, or the contact requires OMEMO.
func (c *Client) WouldEncrypt(conv string) bool {
	if c.wouldEncrypt(conv) {
		return true
	}
	return c.OMEMOIsRequired(conv)
}

func (c *Client) wouldEncrypt(conv string) bool {
	c.mu.Lock()
	_, isRoom := c.rooms[conv]
	omemoOn := c.omemo != nil && c.omemo.Enabled()
	ox := c.oxStore != nil && c.oxStore.PreferOX(conv)
	c.mu.Unlock()
	return !isRoom && (omemoOn || ox)
}
