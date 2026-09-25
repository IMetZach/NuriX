package xmppclient

import (
	"encoding/xml"
	"io"
	"strings"
	"time"

	omemolib "github.com/jim-ww/omemo-go"
	"mellium.im/xmlstream"
	"mellium.im/xmpp/delay"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"

	nxomemo "gitlab.com/nurinet/nurix/internal/xmpp/omemo"
)

const (
	nsChatStates = "http://jabber.org/protocol/chatstates"
	nsReplace    = "urn:xmpp:message-correct:0"
	nsMarkers    = "urn:xmpp:chat-markers:0"
	nsReceipts   = "urn:xmpp:receipts"
	nsForward    = "urn:xmpp:forward:0"
)

// parsedPayload holds common message child data.
type parsedPayload struct {
	Body              string
	ReplaceID         string
	ChatState         string
	HasRequestReceipt bool
	ReceivedID        string
	DisplayedID       string
	Markable          bool
	Delay             time.Time
	OMEMOEncrypted    *omemoPayload
}

type omemoPayload struct {
	SID     uint32
	Keys    map[string][]omemolib.RecipientKey
	Payload []byte
}

func parseMessageChildren(t xml.TokenReader) parsedPayload {
	var p parsedPayload
	d := xml.NewTokenDecoder(t)
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch {
		case start.Name.Local == "body":
			var b struct {
				Data string `xml:",chardata"`
			}
			_ = d.DecodeElement(&b, &start)
			p.Body = strings.TrimSpace(b.Data)
		case start.Name.Space == nsReplace && start.Name.Local == "replace":
			for _, a := range start.Attr {
				if a.Name.Local == "id" {
					p.ReplaceID = a.Value
				}
			}
			_ = d.Skip()
		case start.Name.Space == nsChatStates:
			p.ChatState = start.Name.Local
			_ = d.Skip()
		case start.Name.Space == nsReceipts && start.Name.Local == "request":
			p.HasRequestReceipt = true
			_ = d.Skip()
		case start.Name.Space == nsReceipts && start.Name.Local == "received":
			for _, a := range start.Attr {
				if a.Name.Local == "id" {
					p.ReceivedID = a.Value
				}
			}
			_ = d.Skip()
		case start.Name.Space == nsMarkers && start.Name.Local == "markable":
			p.Markable = true
			_ = d.Skip()
		case start.Name.Space == nsMarkers && start.Name.Local == "displayed":
			for _, a := range start.Attr {
				if a.Name.Local == "id" {
					p.DisplayedID = a.Value
				}
			}
			_ = d.Skip()
		case start.Name.Space == delay.NS && start.Name.Local == "delay":
			var del delay.Delay
			if err := d.DecodeElement(&del, &start); err == nil {
				p.Delay = del.Time
			}
		case start.Name.Space == nxomemo.NS && start.Name.Local == "encrypted":
			sid, keys, payload, err := nxomemo.ParseEncryptedStart(d, start)
			if err == nil {
				p.OMEMOEncrypted = &omemoPayload{SID: sid, Keys: keys, Payload: payload}
			}
		default:
			_ = d.Skip()
		}
	}
	return p
}

func decodeInnerMessage(r xml.TokenReader) (stanza.Message, parsedPayload, error) {
	d := xml.NewTokenDecoder(r)
	tok, err := d.Token()
	if err != nil {
		return stanza.Message{}, parsedPayload{}, err
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return stanza.Message{}, parsedPayload{}, io.EOF
	}
	// May be <forwarded> wrapping delay + message.
	if start.Name.Space == nsForward && start.Name.Local == "forwarded" {
		var msg stanza.Message
		var payload parsedPayload
		for {
			tok, err := d.Token()
			if err != nil {
				break
			}
			el, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			switch {
			case el.Name.Local == "message":
				msg, err = stanza.NewMessage(el)
				if err != nil {
					return stanza.Message{}, parsedPayload{}, err
				}
				payload = parseMessageChildren(xmlstream.Inner(d))
			case el.Name.Space == delay.NS && el.Name.Local == "delay":
				var del delay.Delay
				if err := d.DecodeElement(&del, &el); err == nil {
					payload.Delay = del.Time
				}
			default:
				_ = d.Skip()
			}
		}
		return msg, payload, nil
	}
	if start.Name.Local != "message" {
		_ = d.Skip()
		return stanza.Message{}, parsedPayload{}, io.EOF
	}
	msg, err := stanza.NewMessage(start)
	if err != nil {
		return stanza.Message{}, parsedPayload{}, err
	}
	payload := parseMessageChildren(xmlstream.Inner(d))
	return msg, payload, nil
}

func bareString(j jid.JID) string {
	return j.Bare().String()
}

func isHTTPURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func isMeCommand(body string) bool {
	return strings.HasPrefix(body, "/me ")
}
