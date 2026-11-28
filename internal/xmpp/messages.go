// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"

	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/xmpp/ox"
)

// UseDB makes the client write messages, edits, receipts, and markers to db
// before each event reaches the UI. The UI and the MCP server read from it.
func (c *Client) UseDB(db *storage.DB) {
	c.db.Store(db)
}

// DB returns the store set with UseDB.
func (c *Client) DB() *storage.DB {
	return c.db.Load()
}

// selfBare is this account's bare JID. It takes no lock, because emit can
// run while the client mutex is held.
func (c *Client) selfBare() string {
	s, _ := c.self.Load().(string)
	return s
}

// SenderOf is the stored sender of a message: room/nick in a room, a bare
// JID in a direct chat.
func (c *Client) SenderOf(cm ChatMessage) string {
	if cm.IsMUC {
		return cm.ConvJID + "/" + cm.Nick
	}
	if cm.Out {
		return c.selfBare()
	}
	return cm.From
}

// record writes one event to the store. It runs before the event is sent to
// the UI, so a redraw sees the change.
func (c *Client) record(e Event) {
	db := c.DB()
	if db == nil {
		return
	}
	switch e.Type {
	case EventMessage:
		c.recordMessage(db, e.Chat)
	case EventMessageUpdate:
		c.recordUpdate(db, e.Chat)
	case EventReaction:
		cm := e.Chat
		_ = db.SetReactions(cm.ConvJID, cm.Target, c.SenderOf(cm), cm.Reactions)
	case EventRetract:
		cm := e.Chat
		sender := c.SenderOf(cm)
		if cm.ModeratedBy != "" {
			sender = ""
		}
		_, _ = db.RetractMessage(cm.ConvJID, cm.Target, sender)
	case EventRoom:
		if e.Item.JID != "" && e.Item.IsRoom {
			_ = db.TouchChat(e.Item.JID, true, 0)
		}
	case EventRoster:
		for _, item := range e.Roster {
			if item.Name != "" && item.Name != item.JID {
				_ = db.SetChatName(item.JID, item.Name, item.IsRoom)
			}
		}
	case EventBookmarks:
		for _, b := range e.Bookmarks {
			if b.Name != "" {
				_ = db.SetChatName(b.JID, b.Name, true)
			}
		}
	}
}

func (c *Client) recordMessage(db *storage.DB, cm ChatMessage) {
	conv := cm.ConvJID
	if conv == "" {
		conv = cm.From
		if cm.Out {
			conv = cm.To
		}
	}
	if conv == "" {
		return
	}
	cm.ConvJID = conv
	ts := cm.Time
	if ts.IsZero() {
		ts = time.Now()
	}
	id := cm.ID
	if id == "" {
		id = cm.StanzaID
	}
	if id == "" {
		id = syntheticID(conv, c.SenderOf(cm), cm.Body, ts)
	}
	enc := ""
	if cm.Encrypted {
		enc = "omemo"
	}
	if cm.OX {
		enc = "ox"
	}
	url := cm.URL
	if url == "" && cm.IsURL {
		url = strings.TrimSpace(cm.Body)
	}
	fresh := !db.HasMessage(conv, id)
	msg := storage.Message{
		Conv:          conv,
		ID:            id,
		StanzaID:      cm.StanzaID,
		Sender:        c.SenderOf(cm),
		Nick:          cm.Nick,
		Body:          cm.Body,
		Out:           cm.Out,
		MUC:           cm.IsMUC,
		Timestamp:     ts.UnixMilli(),
		ReplyTo:       cm.ReplyTo,
		Receipt:       cm.Receipt,
		Encrypted:     enc,
		Undecryptable: cm.Undecryptable,
		URL:           url,
		Mention:       cm.Mention,
	}
	if err := db.UpsertMessage(msg); err != nil {
		c.log.Warn("store message", "err", err)
		return
	}
	_ = db.TouchChat(conv, cm.IsMUC, ts.UnixMilli())
	if fresh && !cm.Out && !cm.IsHistory && !cm.Carbon {
		_ = db.AddUnread(conv, cm.Mention || !cm.IsMUC)
	}
	if fresh && !cm.Undecryptable {
		c.grabURLs(conv, db.ChatName(conv), cm.Body)
	}
}

func (c *Client) recordUpdate(db *storage.DB, cm ChatMessage) {
	switch {
	case cm.ReplaceID != "":
		conv := cm.ConvJID
		if conv == "" {
			return
		}
		cm.ConvJID = conv
		_, _ = db.EditMessage(conv, cm.ReplaceID, c.SenderOf(cm), cm.Body)
	case cm.Displayed:
		if cm.ConvJID != "" && cm.From != "" {
			_ = db.SetMarker(cm.ConvJID, cm.From, cm.ID)
		}
		_ = db.SetReceipt(cm.ID, "received")
	case cm.Receipt != "":
		_ = db.SetReceipt(cm.ID, cm.Receipt)
	}
}

func syntheticID(conv, sender, body string, ts time.Time) string {
	h := sha256.Sum256([]byte(conv + "\x00" + sender + "\x00" + body + "\x00" + strconv.FormatInt(ts.Unix(), 10)))
	return "nurix-" + hex.EncodeToString(h[:8])
}

// Mentions reports whether body names nick as a whole word.
func Mentions(body, nick string) bool {
	nick = strings.TrimSpace(nick)
	if nick == "" || body == "" {
		return false
	}
	lb, ln := strings.ToLower(body), strings.ToLower(nick)
	for start := 0; ; {
		i := strings.Index(lb[start:], ln)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(ln)
		before := i == 0 || !isWordRune(rune(lb[i-1]))
		after := end >= len(lb) || !isWordRune(rune(lb[end]))
		if before && after {
			return true
		}
		start = i + 1
	}
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}

// inbound says where a message came from: a carbon, or an archive page.
type inbound struct {
	carbon    bool
	sent      bool
	history   bool
	archiveID string
}

// handleMessage is the single entry for a live <message>.
func (c *Client) handleMessage(p parsedMessage) {
	if p.Msg.Type == stanza.ErrorMessage {
		return
	}
	if p.Carbon != nil {
		// XEP-0280: only this account may deliver a carbon. A stanza with no
		// from comes from the account itself (RFC 6120 §8.1.2.1).
		from := p.Msg.From.String()
		if from != "" && from != c.selfBare() {
			return
		}
		c.handleInbound(*p.Carbon, inbound{carbon: true, sent: p.CarbonSent})
		return
	}
	c.handleInbound(p, inbound{})
}

// handleInbound turns one parsed message into events: receipts, chat states,
// markers, reactions, retractions, corrections, and new messages.
func (c *Client) handleInbound(p parsedMessage, in inbound) {
	msg := p.Msg
	if msg.Type == stanza.ErrorMessage {
		return
	}
	isMUC := msg.Type == stanza.GroupChatMessage
	self := c.selfBare()
	from, to := bareString(msg.From), bareString(msg.To)
	out := in.sent || (!isMUC && from == self)
	conv := from
	if out && !isMUC {
		conv = to
	}
	nick := ""
	fromRoom := false
	if isMUC {
		nick = msg.From.Resourcepart()
		fromRoom = nick == ""
		if p.OccupantID != "" && nick != "" {
			c.trackOccupantID(conv, nick, p.OccupantID)
		}
		if nick != "" && nick == c.roomNick(conv) {
			out = true
		}
		if !fromRoom {
			nick = c.mucDisplayNick(conv, nick, p.OccupantID, out)
		}
	}
	if conv == "" {
		return
	}
	ts := p.Delay
	if ts.IsZero() {
		ts = time.Now()
	}
	history := in.history || (isMUC && !p.Delay.IsZero())
	stanzaID := in.archiveID
	if stanzaID == "" {
		if isMUC {
			stanzaID = p.stanzaIDBy(conv)
		} else {
			stanzaID = p.stanzaIDBy(self)
		}
	}
	id := msg.ID
	if id == "" {
		id = p.OriginID
	}
	base := ChatMessage{
		ID: id, StanzaID: stanzaID, ConvJID: conv, From: from, To: to, Nick: nick,
		OccupantID: p.OccupantID, Out: out, Carbon: in.carbon, IsMUC: isMUC,
		IsHistory: history, Time: ts, URL: p.OOBURL,
	}

	if p.ReceivedID != "" && !out {
		c.emit(Event{Type: EventMessageUpdate, Chat: ChatMessage{ID: p.ReceivedID, Receipt: "received"}})
	}
	if p.RequestReceipt && p.HasBody && !out && !isMUC && !history && msg.ID != "" {
		go c.sendReceipt(msg.From, msg.ID)
	}
	if p.ChatState != "" && !out && !history && !fromRoom {
		who := from
		if isMUC {
			who = nick
		}
		c.emit(Event{Type: EventChatState, ChatState: ChatStateEvent{From: from, Conv: conv, Who: who, State: p.ChatState}})
	}
	if p.DisplayedID != "" && !out && !history {
		who := from
		if isMUC {
			who = conv + "/" + nick
		}
		c.emit(Event{Type: EventMessageUpdate, Chat: ChatMessage{ID: p.DisplayedID, Displayed: true, ConvJID: conv, From: who}})
	}
	if p.HasReactions && p.ReactionsTo != "" && !fromRoom {
		r := base
		r.Target = p.ReactionsTo
		r.Reactions = p.Reactions
		c.emit(Event{Type: EventReaction, Chat: r})
		return
	}
	if p.RetractID != "" {
		r := base
		r.Target = p.RetractID
		if p.ModeratedBy != "" && fromRoom {
			r.ModeratedBy = p.ModeratedBy
		}
		c.emit(Event{Type: EventRetract, Chat: r})
		return
	}
	if isMUC && fromRoom && p.HasSubject && !p.HasBody {
		c.setRoomSubject(conv, p.Subject)
		return
	}
	if p.OMEMO != nil {
		c.deliverOMEMO(p, base)
		return
	}
	if p.OpenPGP != "" {
		c.deliverOX(p, base)
		return
	}
	if !p.HasBody || p.Body == "" || fromRoom {
		return
	}
	if isOMEMOFallbackBody(p.Body) || p.Body == ox.FallbackBody {
		return
	}
	c.emitBody(p, base, p.Body)
}

// emitBody sends a decrypted or plain body as a new message or a correction.
func (c *Client) emitBody(p parsedMessage, cm ChatMessage, body string) {
	if p.ReplyID != "" {
		body = stripFallback(body, p.Fallbacks, nsReply)
	}
	cm.Body = body
	cm.ReplyTo = p.ReplyID
	cm.IsMe = isMeCommand(body)
	cm.IsURL = isHTTPURL(body)
	cm.Mention = cm.IsMUC && !cm.Out && Mentions(body, c.roomNick(cm.ConvJID))
	if p.ReplaceID != "" {
		cm.ReplaceID = p.ReplaceID
		c.emit(Event{Type: EventMessageUpdate, Chat: cm})
		return
	}
	c.emit(Event{Type: EventMessage, Chat: cm})
}

// sendReceipt answers an XEP-0184 request.
func (c *Client) sendReceipt(to jid.JID, id string) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return
	}
	msg := stanza.Message{To: to, Type: stanza.ChatMessage}
	_ = session.Send(context.Background(), msg.Wrap(xmlstream.Wrap(nil, xml.StartElement{
		Name: xml.Name{Space: nsReceipts, Local: "received"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: id}},
	})))
}

func (c *Client) setRoomSubject(room, subject string) {
	c.mu.Lock()
	meta := c.roomMeta[room]
	if meta == nil {
		c.mu.Unlock()
		return
	}
	meta.Subject = subject
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventRoom, Roster: snap, Item: RosterItem{JID: room, IsRoom: true, Subject: subject}})
}

// outgoing builds a message to a chat: groupchat for a joined room, chat
// otherwise. Every message carries an XEP-0359 origin id equal to its id.
func (c *Client) outgoing(conv string) (session *xmpp.Session, msg stanza.Message, isRoom bool, err error) {
	c.mu.Lock()
	session = c.session
	_, isRoom = c.rooms[conv]
	c.mu.Unlock()
	if session == nil {
		return nil, msg, false, errors.New("not connected")
	}
	to, err := jid.Parse(conv)
	if err != nil {
		return nil, msg, false, err
	}
	typ := stanza.ChatMessage
	if isRoom {
		typ = stanza.GroupChatMessage
	}
	return session, stanza.Message{ID: randomID(), To: to.Bare(), Type: typ}, isRoom, nil
}

func originID(id string) xml.TokenReader {
	return xmlstream.Wrap(nil, xml.StartElement{
		Name: xml.Name{Space: nsSID, Local: "origin-id"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: id}},
	})
}

func bodyElement(body string) xml.TokenReader {
	return xmlstream.Wrap(xmlstream.Token(xml.CharData(body)), xml.StartElement{Name: xml.Name{Local: "body"}})
}

// storeHint asks the server to archive a message that has no body (XEP-0334).
func storeHint() xml.TokenReader {
	return xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsHints, Local: "store"}})
}

// refFor is the id other clients use to point at msg: the room's stanza id in
// a room, the message id in a direct chat (XEP-0461, XEP-0444, XEP-0424).
func refFor(msg storage.Message) string {
	if msg.MUC && msg.StanzaID != "" {
		return msg.StanzaID
	}
	return msg.ID
}
