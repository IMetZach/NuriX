package xmppclient

import (
	"context"
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"strings"

	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	xmppcrypto "mellium.im/xmpp/crypto"
	"mellium.im/xmpp/disco"
	"mellium.im/xmpp/disco/info"
	"mellium.im/xmpp/stanza"
)

// NormalizePresenceShow maps user input to a valid XMPP show value ("" = available).
func NormalizePresenceShow(show string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(show))
	switch s {
	case "", "available", "chat", "online":
		return "", nil
	case "away":
		return "away", nil
	case "xa", "extended", "extended away":
		return "xa", nil
	case "dnd", "busy":
		return "dnd", nil
	default:
		return "", fmt.Errorf("unknown presence show %q (use available|away|xa|dnd)", show)
	}
}

// PresenceLabel returns a short status-bar label for a show value.
func PresenceLabel(show string) string {
	switch show {
	case "away":
		return "away"
	case "xa":
		return "xa"
	case "dnd":
		return "dnd"
	default:
		return "online"
	}
}

// SetPresence publishes available presence with optional show/status and entity caps.
func (c *Client) SetPresence(ctx context.Context, show, status string) error {
	norm, err := NormalizePresenceShow(show)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.presenceShow = norm
	c.presenceStatus = strings.TrimSpace(status)
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	if err := c.sendPresenceWithCaps(ctx, session); err != nil {
		return err
	}
	c.emit(Event{Type: EventStatus, Message: "presence: " + PresenceLabel(norm)})
	return nil
}

// CurrentPresence returns the last set show and status text.
func (c *Client) CurrentPresence() (show, status string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.presenceShow, c.presenceStatus
}

func (c *Client) sendPresenceWithCaps(ctx context.Context, session *xmpp.Session) error {
	c.mu.Lock()
	omemoOn, oxOn := c.omemoWanted, c.oxWanted
	show, statusText := c.presenceShow, c.presenceStatus
	c.mu.Unlock()
	nf := nurixFeatures{omemo: omemoOn, ox: oxOn}
	var features []info.Feature
	_ = nf.ForFeatures("", func(f info.Feature) error {
		features = append(features, f)
		return nil
	})
	var idents []info.Identity
	_ = nf.ForIdentities("", func(i info.Identity) error {
		idents = append(idents, i)
		return nil
	})
	di := disco.Info{Identity: idents, Features: features}
	ver := di.Hash(sha1.New())
	caps := disco.Caps{Hash: xmppcrypto.SHA1, Node: capsNode, Ver: ver}

	var parts []xml.TokenReader
	if show != "" {
		parts = append(parts, xmlstream.Wrap(
			xmlstream.Token(xml.CharData(show)),
			xml.StartElement{Name: xml.Name{Local: "show"}},
		))
	}
	if statusText != "" {
		parts = append(parts, xmlstream.Wrap(
			xmlstream.Token(xml.CharData(statusText)),
			xml.StartElement{Name: xml.Name{Local: "status"}},
		))
	}
	parts = append(parts, caps.TokenReader())
	return session.Send(ctx, stanza.Presence{Type: stanza.AvailablePresence}.Wrap(xmlstream.MultiReader(parts...)))
}
