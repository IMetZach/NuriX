// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"encoding/xml"
	"errors"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/stanza"
)

const (
	nsBlocking  = "urn:xmpp:blocking"
	nsReporting = "urn:xmpp:reporting:1"
	reportSpam  = "urn:xmpp:reporting:spam"
)

// Report blocks who and reports them to your server as spam (XEP-0377),
// pointing at the message by its stanza id when there is one. text is an
// optional note for the server operator.
func (c *Client) Report(ctx context.Context, who, stanzaID, by, text string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return errors.New("not connected")
	}
	if who == "" {
		return errors.New("nobody to report")
	}
	var inner []xml.TokenReader
	if stanzaID != "" {
		inner = append(inner, xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Space: nsSID, Local: "stanza-id"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: stanzaID}, {Name: xml.Name{Local: "by"}, Value: by}},
		}))
	}
	if text != "" {
		inner = append(inner, xmlstream.Wrap(xmlstream.Token(xml.CharData(text)), xml.StartElement{Name: xml.Name{Local: "text"}}))
	}
	report := xmlstream.Wrap(xmlstream.MultiReader(inner...), xml.StartElement{
		Name: xml.Name{Space: nsReporting, Local: "report"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "reason"}, Value: reportSpam}},
	})
	item := xmlstream.Wrap(report, xml.StartElement{Name: xml.Name{Local: "item"}, Attr: []xml.Attr{{Name: xml.Name{Local: "jid"}, Value: who}}})
	block := xmlstream.Wrap(item, xml.StartElement{Name: xml.Name{Space: nsBlocking, Local: "block"}})
	return session.UnmarshalIQElement(ctx, block, stanza.IQ{Type: stanza.SetIQ}, nil)
}
