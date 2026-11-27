package xmppclient

import (
	"context"
	"encoding/xml"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/stanza"
)

const nsJingle = "urn:xmpp:jingle:1"

func (c *Client) jingleMuxOpts() []mux.Option {
	return []mux.Option{
		mux.IQFunc(stanza.SetIQ, xml.Name{Space: nsJingle, Local: "jingle"}, c.handleJingleIQ),
	}
}

func (c *Client) handleJingleIQ(iq stanza.IQ, t xmlstream.TokenReadEncoder, start *xml.StartElement) error {
	action := ""
	sid := ""
	if start != nil {
		for _, a := range start.Attr {
			switch a.Name.Local {
			case "action":
				action = a.Value
			case "sid":
				sid = a.Value
			}
		}
	}
	_ = xml.NewTokenDecoder(t).Skip()
	from := bareString(iq.From)
	if action == "session-initiate" {
		msg := "incoming call (unsupported) from " + from
		if sid != "" {
			msg += " sid=" + sid
		}
		c.emit(Event{Type: EventStatus, Message: msg})
	}
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return nil
	}
	errStanza := iq.Error(stanza.Error{
		Type:      stanza.Cancel,
		Condition: stanza.FeatureNotImplemented,
		Text:      map[string]string{"": "Jingle A/V is not supported by nurix"},
	})
	_ = session.Send(context.Background(), errStanza)
	return nil
}
