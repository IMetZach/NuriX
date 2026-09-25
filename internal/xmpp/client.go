package xmppclient

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"

	"mellium.im/sasl"
	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/ping"
	"mellium.im/xmpp/roster"
	"mellium.im/xmpp/stanza"
)

// EventType classifies client events pushed to the TUI.
type EventType int

const (
	EventConnected EventType = iota
	EventDisconnected
	EventError
	EventRoster
	EventPresence
	EventMessage
	EventStatus
)

// RosterItem is a contact shown in the roster pane.
type RosterItem struct {
	JID          string
	Name         string
	Subscription string
	Groups       []string
	Presence     string // available, away, xa, dnd, unavailable, unknown
	Show         string
	Status       string
}

// ChatMessage is an inbound or outbound chat line.
type ChatMessage struct {
	From string
	To   string
	Body string
	Out  bool
}

// Event is pushed on Client.Events for the TUI to consume.
type Event struct {
	Type    EventType
	Message string
	Roster  []RosterItem
	Item    RosterItem
	Chat    ChatMessage
	Err     error
}

// Client wraps a mellium XMPP session for Phase 0.
type Client struct {
	log    *slog.Logger
	events chan Event

	mu      sync.Mutex
	session *xmpp.Session
	cancel  context.CancelFunc
	roster  map[string]*RosterItem
	jid     jid.JID
}

// New creates a client. Events buffer is large enough for bursty presence.
func New(log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	return &Client{
		log:    log,
		events: make(chan Event, 64),
		roster: make(map[string]*RosterItem),
	}
}

// Events returns the read-only event channel.
func (c *Client) Events() <-chan Event {
	return c.events
}

func (c *Client) emit(e Event) {
	select {
	case c.events <- e:
	default:
		c.log.Warn("event dropped", "type", e.Type)
	}
}

// Connect dials, authenticates, fetches roster, sends presence, and serves.
func (c *Client) Connect(parent context.Context, accountJID, password, resource string) error {
	c.mu.Lock()
	if c.session != nil {
		c.mu.Unlock()
		return fmt.Errorf("already connected")
	}
	c.mu.Unlock()

	addr, err := jid.Parse(accountJID)
	if err != nil {
		return fmt.Errorf("parse jid: %w", err)
	}
	if resource == "" {
		resource = "nurix"
	}
	addr, err = addr.WithResource(resource)
	if err != nil {
		return fmt.Errorf("resource: %w", err)
	}

	ctx, cancel := context.WithCancel(parent)
	c.emit(Event{Type: EventStatus, Message: "connecting…"})

	session, err := xmpp.DialClientSession(
		ctx,
		addr,
		xmpp.BindResource(),
		xmpp.StartTLS(&tls.Config{
			ServerName: addr.Domain().String(),
			MinVersion: tls.VersionTLS12,
		}),
		xmpp.SASL("", password, sasl.ScramSha1Plus, sasl.ScramSha1, sasl.ScramSha256Plus, sasl.ScramSha256, sasl.Plain),
	)
	if err != nil {
		cancel()
		c.emit(Event{Type: EventError, Err: err, Message: err.Error()})
		return err
	}

	c.mu.Lock()
	c.session = session
	c.cancel = cancel
	c.jid = addr
	c.roster = make(map[string]*RosterItem)
	c.mu.Unlock()

	m := mux.New(
		stanza.NSClient,
		ping.Handle(),
		mux.MessageFunc(stanza.ChatMessage, xml.Name{Local: "body"}, c.handleMessage),
		mux.MessageFunc(stanza.NormalMessage, xml.Name{Local: "body"}, c.handleMessage),
		mux.PresenceFunc(stanza.AvailablePresence, xml.Name{}, c.handlePresence),
		mux.PresenceFunc(stanza.UnavailablePresence, xml.Name{}, c.handlePresence),
		roster.Handle(roster.Handler{Push: c.handleRosterPush}),
	)

	go func() {
		err := session.Serve(m)
		c.mu.Lock()
		c.session = nil
		c.mu.Unlock()
		cancel()
		msg := "disconnected"
		if err != nil && err != io.EOF && err != context.Canceled {
			msg = err.Error()
			c.emit(Event{Type: EventError, Err: err, Message: msg})
		}
		c.emit(Event{Type: EventDisconnected, Message: msg})
	}()

	if err := c.fetchRoster(ctx); err != nil {
		c.log.Warn("roster fetch", "err", err)
		c.emit(Event{Type: EventError, Err: err, Message: "roster: " + err.Error()})
	}

	if err := session.Send(ctx, stanza.Presence{Type: stanza.AvailablePresence}.Wrap(nil)); err != nil {
		c.log.Warn("initial presence", "err", err)
	}

	c.emit(Event{Type: EventConnected, Message: "connected as " + session.LocalAddr().String()})
	return nil
}

func (c *Client) fetchRoster(ctx context.Context) error {
	iter := roster.Fetch(ctx, c.session)
	defer iter.Close()

	c.mu.Lock()
	defer c.mu.Unlock()
	for iter.Next() {
		item := iter.Item()
		key := item.JID.Bare().String()
		c.roster[key] = &RosterItem{
			JID:          key,
			Name:         item.Name,
			Subscription: item.Subscription,
			Groups:       item.Group,
			Presence:     "unavailable",
		}
	}
	if err := iter.Err(); err != nil {
		return err
	}
	c.emit(Event{Type: EventRoster, Roster: c.rosterSnapshotLocked()})
	return nil
}

func (c *Client) handleRosterPush(ver string, item roster.Item) error {
	_ = ver
	key := item.JID.Bare().String()
	c.mu.Lock()
	defer c.mu.Unlock()
	if item.Subscription == "remove" {
		delete(c.roster, key)
	} else {
		existing := c.roster[key]
		ri := &RosterItem{
			JID:          key,
			Name:         item.Name,
			Subscription: item.Subscription,
			Groups:       item.Group,
			Presence:     "unavailable",
		}
		if existing != nil {
			ri.Presence = existing.Presence
			ri.Show = existing.Show
			ri.Status = existing.Status
		}
		c.roster[key] = ri
	}
	c.emit(Event{Type: EventRoster, Roster: c.rosterSnapshotLocked()})
	return nil
}

func (c *Client) handleMessage(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok || start.Name.Local != "body" {
		return nil
	}
	var b struct {
		Data string `xml:",chardata"`
	}
	if err := xml.NewTokenDecoder(t).DecodeElement(&b, &start); err != nil && err != io.EOF {
		return nil
	}
	text := strings.TrimSpace(b.Data)
	if text == "" {
		return nil
	}
	from := msg.From.Bare().String()
	c.emit(Event{
		Type: EventMessage,
		Chat: ChatMessage{From: from, To: msg.To.Bare().String(), Body: text, Out: false},
	})
	return nil
}

func (c *Client) handlePresence(p stanza.Presence, t xmlstream.TokenReadEncoder) error {
	key := p.From.Bare().String()
	if key == "" {
		return nil
	}
	presence := "available"
	if p.Type == stanza.UnavailablePresence {
		presence = "unavailable"
	}

	show, status := "", ""
	d := xml.NewTokenDecoder(t)
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var s struct {
			Data string `xml:",chardata"`
		}
		if err := d.DecodeElement(&s, &el); err != nil && err != io.EOF {
			continue
		}
		switch el.Name.Local {
		case "show":
			show = strings.TrimSpace(s.Data)
		case "status":
			status = strings.TrimSpace(s.Data)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.roster[key]
	if !ok {
		item = &RosterItem{JID: key, Name: key, Presence: presence}
		c.roster[key] = item
	}
	if p.Type == stanza.UnavailablePresence {
		item.Presence = "unavailable"
		item.Show = ""
	} else if show != "" {
		item.Show = show
		item.Presence = show
	} else {
		item.Presence = "available"
	}
	if status != "" {
		item.Status = status
	}
	c.emit(Event{Type: EventPresence, Item: *item, Roster: c.rosterSnapshotLocked()})
	return nil
}

func (c *Client) rosterSnapshotLocked() []RosterItem {
	out := make([]RosterItem, 0, len(c.roster))
	for _, item := range c.roster {
		out = append(out, *item)
	}
	return out
}

// SendChat sends a 1:1 chat message to bareJID.
func (c *Client) SendChat(ctx context.Context, bareJID, body string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	to, err := jid.Parse(bareJID)
	if err != nil {
		return err
	}
	msg := struct {
		stanza.Message
		Body string `xml:"body"`
	}{
		Message: stanza.Message{
			To:   to.Bare(),
			Type: stanza.ChatMessage,
		},
		Body: body,
	}
	if err := session.Encode(ctx, msg); err != nil {
		return err
	}
	c.emit(Event{
		Type: EventMessage,
		Chat: ChatMessage{From: session.LocalAddr().Bare().String(), To: to.Bare().String(), Body: body, Out: true},
	})
	return nil
}

// Disconnect closes the session.
func (c *Client) Disconnect() error {
	c.mu.Lock()
	session := c.session
	cancel := c.cancel
	c.session = nil
	c.cancel = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if session == nil {
		return nil
	}
	_ = session.Close()
	if conn := session.Conn(); conn != nil {
		_ = conn.Close()
	}
	c.emit(Event{Type: EventDisconnected, Message: "disconnected"})
	return nil
}

// Connected reports whether a session is active.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session != nil
}

// LocalJID returns the bound local address string.
func (c *Client) LocalJID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return ""
	}
	return c.session.LocalAddr().String()
}
