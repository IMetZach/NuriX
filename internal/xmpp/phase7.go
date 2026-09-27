package xmppclient

import (
	"context"
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"strings"

	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/disco"
	xmppcrypto "mellium.im/xmpp/crypto"
	"mellium.im/xmpp/disco/info"
	"mellium.im/xmpp/history"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/muc"
	"mellium.im/xmpp/pubsub"
	"mellium.im/xmpp/stanza"
)

const nsMood = "http://jabber.org/protocol/mood"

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

// InviteToRoom sends a direct MUC invitation (XEP-0249) to inviteeBare.
func (c *Client) InviteToRoom(ctx context.Context, roomBare, inviteeBare, reason string) error {
	c.mu.Lock()
	session := c.session
	_, joined := c.rooms[roomBare]
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	if !joined {
		return fmt.Errorf("not in room %s", roomBare)
	}
	room, err := jid.Parse(roomBare)
	if err != nil {
		return err
	}
	to, err := jid.Parse(inviteeBare)
	if err != nil {
		return err
	}
	inv := muc.Invitation{JID: room.Bare(), Reason: reason}
	if err := muc.Invite(ctx, to.Bare(), inv, session); err != nil {
		return err
	}
	c.emit(Event{Type: EventStatus, Message: fmt.Sprintf("invited %s to %s", to.Bare().String(), room.Bare().String())})
	return nil
}

// SetMood publishes a PEP User Mood (XEP-0107). Empty mood clears.
func (c *Client) SetMood(ctx context.Context, mood, text string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	mood = strings.ToLower(strings.TrimSpace(mood))
	text = strings.TrimSpace(text)
	var inner xml.TokenReader
	if mood == "" || mood == "clear" || mood == "none" {
		inner = nil // empty mood element = clear
	} else {
		if !validMood(mood) {
			return fmt.Errorf("unknown mood %q", mood)
		}
		parts := []xml.TokenReader{
			xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Local: mood}}),
		}
		if text != "" {
			parts = append(parts, xmlstream.Wrap(
				xmlstream.Token(xml.CharData(text)),
				xml.StartElement{Name: xml.Name{Local: "text"}},
			))
		}
		inner = xmlstream.MultiReader(parts...)
	}
	item := xmlstream.Wrap(inner, xml.StartElement{Name: xml.Name{Space: nsMood, Local: "mood"}})
	if _, err := pubsub.Publish(ctx, session, nsMood, "current", item); err != nil {
		return err
	}
	msg := "mood cleared"
	if mood != "" && mood != "clear" && mood != "none" {
		msg = "mood: " + mood
		if text != "" {
			msg += " — " + text
		}
	}
	c.emit(Event{Type: EventStatus, Message: msg})
	return nil
}

// FetchMood retrieves a contact's PEP mood.
func (c *Client) FetchMood(ctx context.Context, bare string) (mood, text string, err error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return "", "", fmt.Errorf("not connected")
	}
	to, err := jid.Parse(bare)
	if err != nil {
		return "", "", err
	}
	iq := stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}
	iter := pubsub.FetchIQ(ctx, iq, session, pubsub.Query{Node: nsMood, MaxItems: 1})
	defer iter.Close()
	if !iter.Next() {
		if err := iter.Err(); err != nil {
			return "", "", err
		}
		return "", "", fmt.Errorf("no mood for %s", bare)
	}
	_, r := iter.Item()
	return parseMoodElement(r)
}

func parseMoodElement(r xml.TokenReader) (mood, text string, err error) {
	d := xml.NewTokenDecoder(r)
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Space == nsMood && start.Name.Local == "mood" {
			for {
				tok, err := d.Token()
				if err != nil {
					break
				}
				switch el := tok.(type) {
				case xml.StartElement:
					if el.Name.Local == "text" {
						var t struct {
							Data string `xml:",chardata"`
						}
						_ = d.DecodeElement(&t, &el)
						text = strings.TrimSpace(t.Data)
					} else if el.Name.Local != "mood" {
						mood = el.Name.Local
						_ = d.Skip()
					}
				case xml.EndElement:
					if el.Name.Local == "mood" {
						return mood, text, nil
					}
				}
			}
		} else {
			_ = d.Skip()
		}
	}
	if mood == "" && text == "" {
		return "", "", fmt.Errorf("empty mood")
	}
	return mood, text, nil
}

func validMood(m string) bool {
	switch m {
	case "afraid", "amazed", "amorous", "angry", "annoyed", "anxious", "aroused",
		"ashamed", "bored", "brave", "calm", "cautious", "cold", "confident",
		"confused", "contemplative", "contented", "cranky", "crazy", "creative",
		"curious", "dejected", "depressed", "disappointed", "disgusted",
		"dismayed", "distracted", "embarrassed", "envious", "excited",
		"flirtatious", "frustrated", "grateful", "grieving", "grumpy", "guilty",
		"happy", "hopeful", "hot", "humbled", "humiliated", "hungry", "hurt",
		"impressed", "in_awe", "in_love", "indignant", "interested",
		"intoxicated", "invincible", "jealous", "lonely", "lost", "lucky", "mean",
		"moody", "nervous", "neutral", "offended", "outraged", "playful",
		"proud", "relaxed", "relieved", "remorseful", "restless", "sad",
		"sarcastic", "satisfied", "serious", "shocked", "shy", "sick", "sleepy",
		"spontaneous", "stressed", "strong", "surprised", "thankful", "thirsty",
		"tired", "undefined", "weak", "worried":
		return true
	}
	return false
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
