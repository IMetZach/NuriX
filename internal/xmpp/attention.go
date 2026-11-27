package xmppclient

import (
	"context"
	"encoding/xml"
	"fmt"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/stanza"
)

const nsAttention = "urn:xmpp:attention:0"

func (c *Client) attentionMuxOpts() []mux.Option {
	return []mux.Option{
		mux.MessageFunc(stanza.ChatMessage, xml.Name{Space: nsAttention, Local: "attention"}, c.handleAttention),
		mux.MessageFunc(stanza.NormalMessage, xml.Name{Space: nsAttention, Local: "attention"}, c.handleAttention),
	}
}

func (c *Client) handleAttention(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	_ = xml.NewTokenDecoder(t).Skip()
	from := bareString(msg.From)
	c.emit(Event{Type: EventAttention, Message: "attention from " + from, Item: RosterItem{JID: from}})
	return nil
}

// SendAttention sends an Attention (nudge) to the given bare JID.
func (c *Client) SendAttention(ctx context.Context, bare string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	to, err := jid.Parse(bare)
	if err != nil {
		return err
	}
	id := randomID()
	msg := stanza.Message{ID: id, To: to.Bare(), Type: stanza.ChatMessage}
	payload := xmlstream.MultiReader(
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsAttention, Local: "attention"}}),
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsChatStates, Local: "active"}}),
	)
	if err := session.Send(ctx, msg.Wrap(payload)); err != nil {
		return err
	}
	c.emit(Event{Type: EventStatus, Message: "attention sent to " + to.Bare().String()})
	return nil
}
