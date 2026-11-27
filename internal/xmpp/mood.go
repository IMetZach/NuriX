package xmppclient

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/pubsub"
	"mellium.im/xmpp/stanza"
)

const nsMood = "http://jabber.org/protocol/mood"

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
