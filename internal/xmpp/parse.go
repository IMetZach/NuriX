// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	omemolib "github.com/jim-ww/omemo-go"
	"mellium.im/xmlstream"
	"mellium.im/xmpp/delay"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"

	nxomemo "github.com/IMetZach/NuriX/internal/xmpp/omemo"
	"github.com/IMetZach/NuriX/internal/xmpp/ox"
)

const (
	nsChatStates = "http://jabber.org/protocol/chatstates"
	nsReplace    = "urn:xmpp:message-correct:0"
	nsMarkers    = "urn:xmpp:chat-markers:0"
	nsReceipts   = "urn:xmpp:receipts"
	nsForward    = "urn:xmpp:forward:0"
	nsSID        = "urn:xmpp:sid:0"
	nsReply      = "urn:xmpp:reply:0"
	nsFallback   = "urn:xmpp:fallback:0"
	nsReactions  = "urn:xmpp:reactions:0"
	nsRetract    = "urn:xmpp:message-retract:1"
	nsModerate   = "urn:xmpp:message-moderate:1"
	nsCarbons    = "urn:xmpp:carbons:2"
	nsMAM        = "urn:xmpp:mam:2"
	nsOOB        = "jabber:x:oob"
	nsHints      = "urn:xmpp:hints"
)

type omemoPayload struct {
	SID     uint32
	Keys    map[string][]omemolib.RecipientKey
	Payload []byte
}

type stanzaID struct {
	ID string
	By string
}

// fallback marks text in <body> that exists only for clients without the
// named feature (XEP-0428). No ranges means the whole body.
type fallback struct {
	For    string
	Ranges [][2]int
}

// parsedMessage is everything NuriX reads from one <message>, so a body, a
// correction, a reply, and a reaction are seen together.
type parsedMessage struct {
	Msg            stanza.Message
	Body           string
	HasBody        bool
	Subject        string
	HasSubject     bool
	OriginID       string
	StanzaIDs      []stanzaID
	ReplaceID      string
	ReplyID        string
	ReplyTo        string
	Fallbacks      []fallback
	ReactionsTo    string
	Reactions      []string
	HasReactions   bool
	RetractID      string
	ModeratedBy    string
	ChatState      string
	RequestReceipt bool
	ReceivedID     string
	Markable       bool
	DisplayedID    string
	Delay          time.Time
	OOBURL         string
	OccupantID     string
	OMEMO          *omemoPayload
	OpenPGP        string
	Carbon         *parsedMessage
	CarbonSent     bool
	ResultID       string
	ResultQuery    string
	Forwarded      *parsedMessage
}

// stanzaIDBy returns the XEP-0359 id assigned by by, or "".
func (p parsedMessage) stanzaIDBy(by string) string {
	for _, s := range p.StanzaIDs {
		if s.By == by {
			return s.ID
		}
	}
	return ""
}

// tokenSlice replays buffered tokens.
type tokenSlice struct {
	toks []xml.Token
	i    int
}

func (s *tokenSlice) Token() (xml.Token, error) {
	if s.i >= len(s.toks) {
		return nil, io.EOF
	}
	t := s.toks[s.i]
	s.i++
	return t, nil
}

// readTokens copies every token of r.
func readTokens(r xml.TokenReader) ([]xml.Token, error) {
	var out []xml.Token
	for {
		tok, err := r.Token()
		if tok != nil {
			out = append(out, xml.CopyToken(tok))
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

// parseMessageTokens reads one <message> from buffered tokens.
func parseMessageTokens(toks []xml.Token) (parsedMessage, error) {
	d := xml.NewTokenDecoder(&tokenSlice{toks: toks})
	for {
		tok, err := d.Token()
		if err != nil {
			return parsedMessage{}, err
		}
		if start, ok := tok.(xml.StartElement); ok {
			if start.Name.Local != "message" {
				return parsedMessage{}, errors.New("not a message")
			}
			return parseMessageElement(d, start)
		}
	}
}

func isClientNS(space string) bool {
	return space == "" || space == stanza.NSClient
}

func attr(start xml.StartElement, name string) string {
	for _, a := range start.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func chardata(d *xml.Decoder, start xml.StartElement) string {
	var v struct {
		Data string `xml:",chardata"`
	}
	_ = d.DecodeElement(&v, &start)
	return v.Data
}

func parseMessageElement(d *xml.Decoder, start xml.StartElement) (parsedMessage, error) {
	msg, err := stanza.NewMessage(start)
	if err != nil {
		return parsedMessage{}, err
	}
	p := parsedMessage{Msg: msg}
	for {
		tok, err := d.Token()
		if err != nil {
			return p, nil
		}
		if _, ok := tok.(xml.EndElement); ok {
			return p, nil
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		n := el.Name
		switch {
		case n.Local == "body" && isClientNS(n.Space):
			p.Body = strings.TrimSpace(chardata(d, el))
			p.HasBody = true
		case n.Local == "subject" && isClientNS(n.Space):
			p.Subject = strings.TrimSpace(chardata(d, el))
			p.HasSubject = true
		case n.Space == nsSID && n.Local == "origin-id":
			p.OriginID = attr(el, "id")
			_ = d.Skip()
		case n.Space == nsSID && n.Local == "stanza-id":
			p.StanzaIDs = append(p.StanzaIDs, stanzaID{ID: attr(el, "id"), By: attr(el, "by")})
			_ = d.Skip()
		case n.Space == nsReplace && n.Local == "replace":
			p.ReplaceID = attr(el, "id")
			_ = d.Skip()
		case n.Space == nsReply && n.Local == "reply":
			p.ReplyID = attr(el, "id")
			p.ReplyTo = attr(el, "to")
			_ = d.Skip()
		case n.Space == nsFallback && n.Local == "fallback":
			p.Fallbacks = append(p.Fallbacks, parseFallback(d, el))
		case n.Space == nsReactions && n.Local == "reactions":
			p.ReactionsTo = attr(el, "id")
			p.HasReactions = true
			p.Reactions = parseReactions(d, el)
		case n.Space == nsRetract && n.Local == "retract":
			p.RetractID = attr(el, "id")
			p.ModeratedBy = parseModerated(d, el)
		case n.Space == nsChatStates:
			p.ChatState = n.Local
			_ = d.Skip()
		case n.Space == nsReceipts && n.Local == "request":
			p.RequestReceipt = true
			_ = d.Skip()
		case n.Space == nsReceipts && n.Local == "received":
			p.ReceivedID = attr(el, "id")
			_ = d.Skip()
		case n.Space == nsMarkers && n.Local == "markable":
			p.Markable = true
			_ = d.Skip()
		case n.Space == nsMarkers && n.Local == "displayed":
			p.DisplayedID = attr(el, "id")
			_ = d.Skip()
		case n.Space == delay.NS && n.Local == "delay":
			var del delay.Delay
			if err := d.DecodeElement(&del, &el); err == nil {
				p.Delay = del.Time
			}
		case n.Space == nsOOB && n.Local == "x":
			p.OOBURL = parseOOB(d, el)
		case n.Space == nsOccupantID && n.Local == "occupant-id":
			p.OccupantID = attr(el, "id")
			_ = d.Skip()
		case n.Space == nxomemo.NS && n.Local == "encrypted":
			if sid, keys, payload, err := nxomemo.ParseEncryptedStart(d, el); err == nil {
				p.OMEMO = &omemoPayload{SID: sid, Keys: keys, Payload: payload}
			}
		case n.Space == ox.NS && n.Local == "openpgp":
			if b64, err := ox.ParseOpenPGPStart(d, el); err == nil {
				p.OpenPGP = b64
			}
		case n.Space == nsCarbons && (n.Local == "sent" || n.Local == "received"):
			p.Carbon = parseWrapped(d, el)
			p.CarbonSent = n.Local == "sent"
		case n.Space == nsMAM && n.Local == "result":
			p.ResultID = attr(el, "id")
			p.ResultQuery = attr(el, "queryid")
			p.Forwarded = parseWrapped(d, el)
		default:
			_ = d.Skip()
		}
	}
}

// parseWrapped reads <sent>, <received>, or <result>, each holding a <forwarded>.
func parseWrapped(d *xml.Decoder, start xml.StartElement) *parsedMessage {
	var inner *parsedMessage
	for {
		tok, err := d.Token()
		if err != nil {
			return inner
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == start.Name.Local {
			return inner
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Space == nsForward && el.Name.Local == "forwarded" {
			inner = parseForwarded(d, el)
			continue
		}
		_ = d.Skip()
	}
}

func parseForwarded(d *xml.Decoder, start xml.StartElement) *parsedMessage {
	var inner *parsedMessage
	var stamp time.Time
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == start.Name.Local {
			break
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch {
		case el.Name.Local == "message":
			if p, err := parseMessageElement(d, el); err == nil {
				inner = &p
			}
		case el.Name.Space == delay.NS && el.Name.Local == "delay":
			var del delay.Delay
			if err := d.DecodeElement(&del, &el); err == nil {
				stamp = del.Time
			}
		default:
			_ = d.Skip()
		}
	}
	if inner != nil && inner.Delay.IsZero() {
		inner.Delay = stamp
	}
	return inner
}

func parseFallback(d *xml.Decoder, start xml.StartElement) fallback {
	fb := fallback{For: attr(start, "for")}
	for {
		tok, err := d.Token()
		if err != nil {
			return fb
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == start.Name.Local {
			return fb
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Local == "body" {
			s, errS := strconv.Atoi(attr(el, "start"))
			e, errE := strconv.Atoi(attr(el, "end"))
			if errS == nil && errE == nil && s >= 0 && e >= s {
				fb.Ranges = append(fb.Ranges, [2]int{s, e})
			}
		}
		_ = d.Skip()
	}
}

func parseReactions(d *xml.Decoder, start xml.StartElement) []string {
	var out []string
	for {
		tok, err := d.Token()
		if err != nil {
			return out
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == start.Name.Local {
			return out
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Local == "reaction" {
			if r := strings.TrimSpace(chardata(d, el)); r != "" {
				out = append(out, r)
			}
			continue
		}
		_ = d.Skip()
	}
}

func parseModerated(d *xml.Decoder, start xml.StartElement) string {
	by := ""
	for {
		tok, err := d.Token()
		if err != nil {
			return by
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == start.Name.Local {
			return by
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Space == nsModerate && el.Name.Local == "moderated" {
			by = attr(el, "by")
			if by == "" {
				by = "moderator"
			}
		}
		_ = d.Skip()
	}
}

func parseOOB(d *xml.Decoder, start xml.StartElement) string {
	url := ""
	for {
		tok, err := d.Token()
		if err != nil {
			return url
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == start.Name.Local {
			return url
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Local == "url" {
			url = strings.TrimSpace(chardata(d, el))
			continue
		}
		_ = d.Skip()
	}
}

// stripFallback removes the body ranges marked as a fallback for feature.
// Offsets count Unicode code points (XEP-0428).
func stripFallback(body string, fbs []fallback, feature string) string {
	runes := []rune(body)
	keep := make([]bool, len(runes))
	for i := range keep {
		keep[i] = true
	}
	found := false
	for _, fb := range fbs {
		if fb.For != feature {
			continue
		}
		found = true
		if len(fb.Ranges) == 0 {
			return ""
		}
		for _, r := range fb.Ranges {
			for i := r[0]; i < r[1] && i < len(runes); i++ {
				keep[i] = false
			}
		}
	}
	if !found {
		return body
	}
	var b strings.Builder
	for i, r := range runes {
		if keep[i] {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// stanzaTap gives the client each whole <message> before the mux sees it.
// The mux still gets an identical copy for archive queries and invites.
type stanzaTap struct {
	c    *Client
	next interface {
		HandleXMPP(xmlstream.TokenReadEncoder, *xml.StartElement) error
	}
}

func (h stanzaTap) HandleXMPP(t xmlstream.TokenReadEncoder, start *xml.StartElement) error {
	if start.Name.Local == "presence" {
		inner, err := readTokens(xmlstream.Inner(t))
		if err != nil {
			return err
		}
		inner = append(inner, xml.EndElement{Name: start.Name})
		if pp, err := parsePresenceTokens(append([]xml.Token{start.Copy()}, inner...)); err == nil {
			h.c.handlePresence(pp)
		}
		replay := struct {
			xml.TokenReader
			xmlstream.Encoder
		}{TokenReader: &tokenSlice{toks: inner}, Encoder: t}
		return h.next.HandleXMPP(replay, start)
	}
	if start.Name.Local != "message" {
		return h.next.HandleXMPP(t, start)
	}
	inner, err := readTokens(xmlstream.Inner(t))
	if err != nil {
		return err
	}
	inner = append(inner, xml.EndElement{Name: start.Name})
	full := append([]xml.Token{start.Copy()}, inner...)
	if p, err := parseMessageTokens(full); err == nil {
		if p.ResultQuery != "" {
			h.c.collectMAM(p)
		} else {
			h.c.handleMessage(p)
		}
	}
	replay := struct {
		xml.TokenReader
		xmlstream.Encoder
	}{TokenReader: &tokenSlice{toks: inner}, Encoder: t}
	return h.next.HandleXMPP(replay, start)
}

// parsedPresence is what NuriX reads from one <presence>.
type parsedPresence struct {
	P           stanza.Presence
	Show        string
	Status      string
	MUC         bool
	RealJID     string
	Role        string
	Affiliation string
	OccupantID  string
}

func parsePresenceTokens(toks []xml.Token) (parsedPresence, error) {
	d := xml.NewTokenDecoder(&tokenSlice{toks: toks})
	tok, err := d.Token()
	if err != nil {
		return parsedPresence{}, err
	}
	start, ok := tok.(xml.StartElement)
	if !ok || start.Name.Local != "presence" {
		return parsedPresence{}, errors.New("not a presence")
	}
	p, err := stanza.NewPresence(start)
	if err != nil {
		return parsedPresence{}, err
	}
	pp := parsedPresence{P: p}
	for {
		tok, err := d.Token()
		if err != nil {
			return pp, nil
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch {
		case el.Name.Local == "show" && isClientNS(el.Name.Space):
			pp.Show = strings.TrimSpace(chardata(d, el))
		case el.Name.Local == "status" && isClientNS(el.Name.Space):
			pp.Status = strings.TrimSpace(chardata(d, el))
		case el.Name.Space == "http://jabber.org/protocol/muc#user" && el.Name.Local == "x":
			pp.MUC = true
			pp.RealJID, pp.Role, pp.Affiliation = parseMUCUserItem(d, el)
		case el.Name.Space == nsOccupantID && el.Name.Local == "occupant-id":
			pp.OccupantID = attr(el, "id")
			_ = d.Skip()
		default:
			_ = d.Skip()
		}
	}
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
