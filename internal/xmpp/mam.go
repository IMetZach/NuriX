package xmppclient

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/history"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"
)

// FetchHistory loads the latest MAM page for a 1:1 conversation or MUC archive.
func (c *Client) FetchHistory(ctx context.Context, withJID string) error {
	c.mu.Lock()
	if c.mamOldest == nil {
		c.mamOldest = make(map[string]string)
	}
	if c.mamComplete == nil {
		c.mamComplete = make(map[string]bool)
	}
	delete(c.mamOldest, withJID)
	delete(c.mamComplete, withJID)
	c.mu.Unlock()
	return c.fetchHistoryPage(ctx, withJID, false)
}

// fetchHistoryPage runs one MAM page and updates RSM cursors.
func (c *Client) fetchHistoryPage(ctx context.Context, withJID string, more bool) error {
	c.mu.Lock()
	session := c.session
	handler := c.histHandler
	domain := c.jid.Domain()
	_, isRoom := c.rooms[withJID]
	oldest := c.mamOldest[withJID]
	complete := c.mamComplete[withJID]
	c.mu.Unlock()
	if session == nil || handler == nil {
		return fmt.Errorf("not connected")
	}
	if more && complete {
		return fmt.Errorf("archive complete for %s", withJID)
	}
	if more && oldest == "" {
		return fmt.Errorf("fetch history first")
	}
	with, err := jid.Parse(withJID)
	if err != nil {
		return err
	}
	archive := domain
	q := history.Query{With: with.Bare(), Limit: 50, Last: true}
	if isRoom {
		archive = with.Bare()
		q = history.Query{Limit: 50, Last: true}
	}
	if more {
		q.PageID = oldest
	}
	iter := handler.Fetch(ctx, q, archive, session)
	defer iter.Close()
	var count int
	for iter.Next() {
		msg, payload, err := decodeInnerMessage(iter.Current())
		if err != nil || payload.Body == "" {
			msg, payload, err = decodeMAMResult(iter.Current())
			if err != nil || payload.Body == "" {
				continue
			}
		}
		cm := c.chatFrom(msg, payload, bareString(msg.From) == bareString(c.jid))
		cm.IsHistory = true
		cm.ConvJID = with.Bare().String()
		if isRoom {
			cm.IsMUC = true
		}
		c.emit(Event{Type: EventMessage, Chat: cm})
		count++
	}
	if err := iter.Err(); err != nil {
		return err
	}
	res := iter.Result()
	c.mu.Lock()
	if c.mamOldest == nil {
		c.mamOldest = make(map[string]string)
	}
	if c.mamComplete == nil {
		c.mamComplete = make(map[string]bool)
	}
	key := with.Bare().String()
	if res.Set.First.ID != "" {
		c.mamOldest[key] = res.Set.First.ID
	}
	c.mamComplete[key] = res.Complete
	done := res.Complete
	c.mu.Unlock()
	msg := fmt.Sprintf("history: %d messages", count)
	if more {
		msg = fmt.Sprintf("history more: %d messages", count)
	}
	if done {
		msg += " (complete)"
	}
	c.emit(Event{Type: EventStatus, Message: msg})
	return nil
}

// FetchMoreHistory loads the next older MAM page for a conversation.
func (c *Client) FetchMoreHistory(ctx context.Context, withJID string) error {
	return c.fetchHistoryPage(ctx, withJID, true)
}

func decodeMAMResult(r xml.TokenReader) (stanza.Message, parsedPayload, error) {
	d := xml.NewTokenDecoder(r)
	tok, err := d.Token()
	if err != nil {
		return stanza.Message{}, parsedPayload{}, err
	}
	start, ok := tok.(xml.StartElement)
	if !ok || start.Name.Local != "message" {
		return stanza.Message{}, parsedPayload{}, io.EOF
	}
	// Walk for result/forwarded/message
	for {
		tok, err := d.Token()
		if err != nil {
			return stanza.Message{}, parsedPayload{}, err
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Local == "result" || (el.Name.Space == history.NS && el.Name.Local == "result") {
			inner := xmlstream.Inner(d)
			return decodeInnerMessage(xmlstream.MultiReader(
				mustFindForwarded(inner),
			))
		}
		if el.Name.Local == "forwarded" {
			return decodeInnerMessage(xmlstream.MultiReader(xmlstream.Token(el), xmlstream.InnerElement(d)))
		}
		_ = d.Skip()
	}
}

func mustFindForwarded(r xml.TokenReader) xml.TokenReader {
	d := xml.NewTokenDecoder(r)
	for {
		tok, err := d.Token()
		if err != nil {
			return eofReader{}
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Local == "forwarded" {
			return xmlstream.MultiReader(xmlstream.Token(el), xmlstream.InnerElement(d))
		}
		_ = d.Skip()
	}
}

type eofReader struct{}

func (eofReader) Token() (xml.Token, error) { return nil, io.EOF }
