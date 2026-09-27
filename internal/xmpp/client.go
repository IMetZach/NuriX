package xmppclient

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"mellium.im/sasl"
	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/blocklist"
	"mellium.im/xmpp/carbons"
	"mellium.im/xmpp/disco"
	"mellium.im/xmpp/disco/items"
	"mellium.im/xmpp/history"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/muc"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/ping"
	"mellium.im/xmpp/receipts"
	"mellium.im/xmpp/roster"
	"mellium.im/xmpp/stanza"
	"mellium.im/xmpp/upload"
	"mellium.im/xmpp/version"
	"mellium.im/xmpp/xtime"

	"gitlab.com/nurinet/nurix/internal/storage"
	nxomemo "gitlab.com/nurinet/nurix/internal/xmpp/omemo"
	"gitlab.com/nurinet/nurix/internal/xmpp/ox"
)

// Client wraps a mellium XMPP session for Phase 1.
type Client struct {
	log    *slog.Logger
	events chan Event

	mu       sync.Mutex
	session  *xmpp.Session
	cancel   context.CancelFunc
	roster   map[string]*RosterItem
	rooms    map[string]*muc.Channel
	roomMeta map[string]*roomInfo // subject, self nick, display name
	blocked  map[string]bool
	jid      jid.JID
	password string
	account  string
	resource string

	mucClient   *muc.Client
	histHandler *history.Handler
	uploadJID   jid.JID
	keepalive   *time.Ticker
	pendingBody map[string]string // msg ID -> body (for corrections)

	omemoWanted bool
	omemo       *nxomemo.Service
	oxWanted    bool
	oxStore     *ox.Store
	occupants   map[string]map[string]string // room bare -> nick -> real bare JID ("" if anonymous)

	// XEP-0421 occupant IDs
	occupantIDs     map[string]map[string]string // room -> nick -> occupant-id
	occupantNicks   map[string]map[string]string // room -> occupant-id -> nick
	pendingOccupant map[string]string            // message ID -> occupant-id
}

type roomInfo struct {
	Name    string
	Subject string
	Nick    string // our nick in the room
}

// New creates a client.
func New(log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	return &Client{
		log:         log,
		events:      make(chan Event, 128),
		roster:      make(map[string]*RosterItem),
		rooms:       make(map[string]*muc.Channel),
		roomMeta:    make(map[string]*roomInfo),
		blocked:     make(map[string]bool),
		pendingBody: make(map[string]string),
	}
}

// Events returns the read-only event channel.
func (c *Client) Events() <-chan Event { return c.events }

func (c *Client) emit(e Event) {
	select {
	case c.events <- e:
	default:
		c.log.Warn("event dropped", "type", e.Type)
	}
}

// Connect dials, authenticates, and starts feature handlers.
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
		ctx, addr,
		xmpp.BindResource(),
		xmpp.StartTLS(&tls.Config{ServerName: addr.Domain().String(), MinVersion: tls.VersionTLS12}),
		// Prefer non-PLUS SCRAM first: SCRAM-*-PLUS channel binding often fails on
		// public servers / bubbletea environments with "response doesn't match".
		xmpp.SASL("", password, sasl.ScramSha256, sasl.ScramSha1, sasl.Plain, sasl.ScramSha256Plus, sasl.ScramSha1Plus),
	)
	if err != nil {
		cancel()
		c.emit(Event{Type: EventError, Err: err, Message: err.Error()})
		return err
	}

	mucClient := &muc.Client{}
	histHandler := history.NewHandler(nil)
	rcpts := &receipts.Handler{
		Unhandled: func(id string) {
			c.emit(Event{
				Type: EventMessageUpdate,
				Chat: ChatMessage{ID: id, Receipt: "received"},
			})
		},
	}

	c.mu.Lock()
	c.session = session
	c.cancel = cancel
	c.jid = addr
	c.password = password
	c.account = accountJID
	c.resource = resource
	c.roster = make(map[string]*RosterItem)
	c.rooms = make(map[string]*muc.Channel)
	c.roomMeta = make(map[string]*roomInfo)
	c.blocked = make(map[string]bool)
	c.mucClient = mucClient
	c.histHandler = histHandler
	if c.pendingBody == nil {
		c.pendingBody = make(map[string]string)
	}
	c.mu.Unlock()

	m := mux.New(
		stanza.NSClient,
		append([]mux.Option{
			ping.Handle(),
			version.Handle(version.Query{Name: "nurix", Version: "0.6.0", OS: runtime.GOOS}),
			xtime.Handle(xtime.Handler{}),
			receipts.Handle(rcpts),
			carbons.Handle(carbons.Handler{F: c.handleCarbon}),
			history.Handle(histHandler),
			muc.HandleClient(mucClient),
			muc.HandleInvite(c.handleInvite),
			blocklist.Handle(blocklist.Handler{
				Block: func(item blocklist.Item) {
					c.mu.Lock()
					c.blocked[item.JID.Bare().String()] = true
					list := c.blockedSliceLocked()
					snap := c.rosterSnapshotLocked()
					c.mu.Unlock()
					c.emit(Event{Type: EventBlocklist, Blocked: list, Roster: snap})
				},
				Unblock: func(j jid.JID) {
					c.mu.Lock()
					delete(c.blocked, j.Bare().String())
					list := c.blockedSliceLocked()
					c.mu.Unlock()
					c.emit(Event{Type: EventBlocklist, Blocked: list})
				},
				UnblockAll: func() {
					c.mu.Lock()
					c.blocked = make(map[string]bool)
					c.mu.Unlock()
					c.emit(Event{Type: EventBlocklist, Blocked: nil})
				},
			}),
			mux.MessageFunc(stanza.ChatMessage, xml.Name{Local: "body"}, c.handleBodyMessage),
			mux.MessageFunc(stanza.NormalMessage, xml.Name{Local: "body"}, c.handleBodyMessage),
			mux.MessageFunc(stanza.GroupChatMessage, xml.Name{Local: "body"}, c.handleBodyMessage),
			mux.MessageFunc(stanza.ChatMessage, xml.Name{Space: nxomemo.NS, Local: "encrypted"}, c.handleOMEMOMessage),
			mux.MessageFunc(stanza.NormalMessage, xml.Name{Space: nxomemo.NS, Local: "encrypted"}, c.handleOMEMOMessage),
			mux.MessageFunc(stanza.GroupChatMessage, xml.Name{Space: nxomemo.NS, Local: "encrypted"}, c.handleOMEMOMessage),
			mux.MessageFunc(stanza.ChatMessage, xml.Name{Space: ox.NS, Local: "openpgp"}, c.handleOXMessage),
			mux.MessageFunc(stanza.NormalMessage, xml.Name{Space: ox.NS, Local: "openpgp"}, c.handleOXMessage),
			mux.MessageFunc(stanza.ChatMessage, xml.Name{Space: nsReplace, Local: "replace"}, c.handleReplaceMessage),
			mux.MessageFunc(stanza.GroupChatMessage, xml.Name{Space: nsReplace, Local: "replace"}, c.handleReplaceMessage),
			mux.MessageFunc(stanza.ChatMessage, xml.Name{Space: nsChatStates}, c.handleChatStateOnly),
			mux.MessageFunc(stanza.ChatMessage, xml.Name{Space: nsMarkers, Local: "displayed"}, c.handleMarkerOnly),
			mux.PresenceFunc(stanza.AvailablePresence, xml.Name{}, c.handlePresence),
			mux.PresenceFunc(stanza.UnavailablePresence, xml.Name{}, c.handlePresence),
			roster.Handle(roster.Handler{Push: c.handleRosterPush}),
		}, append(c.capsOpts(), c.phase5MuxOpts()...)...)...,
	)

	go func() {
		err := session.Serve(m)
		c.stopKeepalive()
		c.mu.Lock()
		c.session = nil
		c.rooms = make(map[string]*muc.Channel)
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
	}
	c.fetchBlocklist(ctx)

	if err := carbons.Enable(ctx, session); err != nil {
		c.log.Warn("carbons enable", "err", err)
	} else {
		c.emit(Event{Type: EventStatus, Message: "carbons enabled"})
	}

	// Run upload disco in background so a slow/hanging disco#items cannot block connect.
	go c.discoverUpload(ctx)

	c.sendCapsPresence(ctx, session)

	c.startKeepalive(ctx)
	c.startMUCSelfPing(ctx)
	c.emit(Event{Type: EventConnected, Message: "connected as " + session.LocalAddr().String()})
	go c.AutoJoinBookmarks(ctx)
	go c.setupOMEMO(ctx)
	go c.setupOX(ctx)
	return nil
}

func (c *Client) startKeepalive(ctx context.Context) {
	c.stopKeepalive()
	t := time.NewTicker(60 * time.Second)
	c.mu.Lock()
	c.keepalive = t
	session := c.session
	c.mu.Unlock()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if session == nil {
					return
				}
				c.mu.Lock()
				s := c.session
				c.mu.Unlock()
				if s == nil {
					return
				}
				pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				err := ping.Send(pingCtx, s, s.LocalAddr().Domain())
				cancel()
				if err != nil {
					c.log.Warn("keepalive ping", "err", err)
					c.emit(Event{Type: EventStatus, Message: "keepalive failed — try Reconnect"})
				}
			}
		}
	}()
}

func (c *Client) stopKeepalive() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keepalive != nil {
		c.keepalive.Stop()
		c.keepalive = nil
	}
}

func (c *Client) discoverUpload(ctx context.Context) {
	c.mu.Lock()
	session := c.session
	domain := c.jid.Domain()
	c.mu.Unlock()
	if session == nil {
		return
	}
	discoCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	iter := disco.FetchItems(discoCtx, items.Item{JID: domain}, session)
	defer iter.Close()
	for iter.Next() {
		item := iter.Item()
		info, err := disco.GetInfo(discoCtx, "", item.JID, session)
		if err != nil {
			continue
		}
		for _, f := range info.Features {
			if f.Var == upload.NS {
				c.mu.Lock()
				c.uploadJID = item.JID
				c.mu.Unlock()
				c.emit(Event{Type: EventStatus, Message: "upload service: " + item.JID.String()})
				return
			}
		}
		if discoCtx.Err() != nil {
			break
		}
	}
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
			JID: key, Name: item.Name, Subscription: item.Subscription,
			Groups: item.Group, Presence: "unavailable",
			HasAvatar: storage.HasAvatar(key),
		}
	}
	if err := iter.Err(); err != nil {
		return err
	}
	c.emit(Event{Type: EventRoster, Roster: c.rosterSnapshotLocked()})
	return nil
}

func (c *Client) fetchBlocklist(ctx context.Context) {
	iter := blocklist.Fetch(ctx, c.session)
	defer iter.Close()
	c.mu.Lock()
	c.blocked = make(map[string]bool)
	for iter.Next() {
		c.blocked[iter.JID().Bare().String()] = true
	}
	list := c.blockedSliceLocked()
	c.mu.Unlock()
	if err := iter.Err(); err != nil {
		c.log.Warn("blocklist", "err", err)
		return
	}
	c.emit(Event{Type: EventBlocklist, Blocked: list})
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
			JID: key, Name: item.Name, Subscription: item.Subscription,
			Groups: item.Group, Presence: "unavailable",
		}
		if existing != nil {
			ri.Presence, ri.Show, ri.Status = existing.Presence, existing.Show, existing.Status
		}
		c.roster[key] = ri
	}
	c.emit(Event{Type: EventRoster, Roster: c.rosterSnapshotLocked()})
	return nil
}

func (c *Client) handleInvite(inv muc.Invitation) {
	c.emit(Event{
		Type: EventInvite,
		Invite: InviteEvent{
			Room:   inv.JID.Bare().String(),
			Reason: inv.Reason,
		},
		Message: "invite to " + inv.JID.Bare().String(),
	})
}

func (c *Client) handleCarbon(msg stanza.Message, sent bool, inner xml.TokenReader) error {
	innerMsg, payload, err := decodeInnerMessage(inner)
	if err != nil {
		return nil
	}
	if payload.OMEMOEncrypted != nil {
		c.deliverOMEMO(innerMsg, payload.OMEMOEncrypted.SID, payload.OMEMOEncrypted.Keys, payload.OMEMOEncrypted.Payload, true)
		return nil
	}
	if payload.Body == "" || isOMEMOFallbackBody(payload.Body) {
		return nil
	}
	cm := c.chatFrom(innerMsg, payload, sent)
	cm.Carbon = true
	c.emit(Event{Type: EventMessage, Chat: cm})
	return nil
}

func (c *Client) handleBodyMessage(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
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
	_ = xml.NewTokenDecoder(t).DecodeElement(&b, &start)
	body := strings.TrimSpace(b.Data)
	if body == "" {
		return nil
	}
	if isOMEMOFallbackBody(body) || body == "This message is encrypted using OpenPGP." {
		// Real content arrives via encrypted/openpgp handler; skip plaintext hint.
		return nil
	}
	if msg.ID != "" {
		c.mu.Lock()
		c.pendingBody[msg.ID] = body
		c.mu.Unlock()
	}
	payload := parsedPayload{Body: body}
	cm := c.chatFrom(msg, payload, false)
	c.emit(Event{Type: EventMessage, Chat: cm})
	return nil
}

func (c *Client) handleReplaceMessage(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return nil
	}
	var replaceID string
	for _, a := range start.Attr {
		if a.Name.Local == "id" {
			replaceID = a.Value
		}
	}
	_ = xml.NewTokenDecoder(t).Skip()
	if replaceID == "" {
		return nil
	}
	c.mu.Lock()
	body := c.pendingBody[msg.ID]
	delete(c.pendingBody, msg.ID)
	c.mu.Unlock()
	if body == "" {
		return nil
	}
	cm := c.chatFrom(msg, parsedPayload{Body: body, ReplaceID: replaceID}, false)
	c.emit(Event{Type: EventMessageUpdate, Chat: cm})
	return nil
}

func (c *Client) handleChatStateOnly(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return nil
	}
	state := start.Name.Local
	_ = xml.NewTokenDecoder(t).Skip()
	c.emit(Event{Type: EventChatState, ChatState: ChatStateEvent{From: bareString(msg.From), State: state}})
	return nil
}

func (c *Client) handleMarkerOnly(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return nil
	}
	var id string
	for _, a := range start.Attr {
		if a.Name.Local == "id" {
			id = a.Value
		}
	}
	_ = xml.NewTokenDecoder(t).Skip()
	if id != "" {
		c.emit(Event{Type: EventMessageUpdate, Chat: ChatMessage{ID: id, Displayed: true, ConvJID: bareString(msg.From)}})
	}
	return nil
}

func (c *Client) chatFrom(msg stanza.Message, payload parsedPayload, out bool) ChatMessage {
	isMUC := msg.Type == stanza.GroupChatMessage
	from := bareString(msg.From)
	to := bareString(msg.To)
	nick := ""
	oid := ""
	conv := from
	if out {
		conv = to
	}
	if isMUC {
		conv = msg.From.Bare().String()
		if out {
			conv = msg.To.Bare().String()
		}
		if msg.ID != "" {
			c.mu.Lock()
			oid = c.pendingOccupant[msg.ID]
			delete(c.pendingOccupant, msg.ID)
			c.mu.Unlock()
		}
		nick = c.mucDisplayNick(conv, msg.From.Resourcepart(), oid, out)
		if oid == "" && nick != "" && nick != "?" {
			oid = c.occupantIDForNick(conv, nick)
		}
	}
	ts := time.Now()
	if !payload.Delay.IsZero() {
		ts = payload.Delay
	}
	body := payload.Body
	receipt := ""
	if out && payload.HasRequestReceipt {
		receipt = "requested"
	}
	return ChatMessage{
		ID: msg.ID, ReplaceID: payload.ReplaceID, ConvJID: conv,
		From: from, To: to, Nick: nick, OccupantID: oid, Body: body, Out: out,
		IsMUC: isMUC, IsMe: isMeCommand(body), IsURL: isHTTPURL(body),
		Time: ts, Receipt: receipt,
	}
}

func (c *Client) handlePresence(p stanza.Presence, t xmlstream.TokenReadEncoder) error {
	key := bareString(p.From)
	if key == "" {
		return nil
	}
	nick := p.From.Resourcepart()
	show, status, realJID, oid := "", "", "", ""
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
		switch {
		case el.Name.Local == "show" || el.Name.Local == "status":
			var s struct {
				Data string `xml:",chardata"`
			}
			_ = d.DecodeElement(&s, &el)
			if el.Name.Local == "show" {
				show = strings.TrimSpace(s.Data)
			} else {
				status = strings.TrimSpace(s.Data)
			}
		case el.Name.Space == "http://jabber.org/protocol/muc#user" && el.Name.Local == "x":
			realJID = parseMUCUserItem(d, el)
		case el.Name.Space == nsOccupantID && el.Name.Local == "occupant-id":
			oid = parseOccupantID(el)
			_ = d.Skip()
		default:
			_ = d.Skip()
		}
	}

	c.mu.Lock()
	_, isRoom := c.rooms[key]
	c.mu.Unlock()

	// Occupant presence in a joined room: track participants, do not mutate contact roster.
	if isRoom && nick != "" {
		available := p.Type != stanza.UnavailablePresence
		if available {
			c.trackOccupant(key, nick, realJID)
			if oid != "" {
				c.trackOccupantID(key, nick, oid)
			}
		} else {
			c.removeOccupant(key, nick)
			c.trackOccupantID(key, nick, "")
		}
		occupants := c.RoomOccupants(key)
		c.emit(Event{Type: EventOccupants, Message: key, Occupants: occupants})
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.roster[key]
	if !ok {
		if isRoom {
			c.emit(Event{Type: EventPresence, Item: RosterItem{JID: key, IsRoom: true, Presence: "available"}, Roster: c.rosterSnapshotLocked()})
			return nil
		}
		item = &RosterItem{JID: key, Name: key, Presence: "available"}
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
	out := make([]RosterItem, 0, len(c.roster)+len(c.rooms))
	for _, item := range c.roster {
		if c.blocked[item.JID] {
			continue
		}
		// Joined rooms are listed from c.rooms only (avoid duplicates).
		if _, joined := c.rooms[item.JID]; joined {
			continue
		}
		if item.IsRoom {
			continue
		}
		out = append(out, *item)
	}
	for roomJID := range c.rooms {
		name := roomJID
		subj := ""
		if meta := c.roomMeta[roomJID]; meta != nil {
			if meta.Name != "" {
				name = meta.Name
			}
			subj = meta.Subject
		}
		// Prefer bookmark/roster display name when present but not joined-duped.
		if ri, ok := c.roster[roomJID]; ok && ri.Name != "" {
			name = ri.Name
		}
		out = append(out, RosterItem{JID: roomJID, Name: name, IsRoom: true, Presence: "available", Subject: subj})
	}
	return out
}

func (c *Client) blockedSliceLocked() []string {
	out := make([]string, 0, len(c.blocked))
	for j := range c.blocked {
		out = append(out, j)
	}
	return out
}

// SendChat sends a 1:1 or MUC message with receipt request + markable + active state.
func (c *Client) SendChat(ctx context.Context, convJID, body string) error {
	c.mu.Lock()
	session := c.session
	_, isRoom := c.rooms[convJID]
	omemoOn := c.omemo != nil && c.omemo.Enabled()
	omemoStore := (*storage.OmemoStore)(nil)
	if c.omemo != nil {
		omemoStore = c.omemo.Store()
	}
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	to, err := jid.Parse(convJID)
	if err != nil {
		return err
	}
	bare := to.Bare().String()

	if !isRoom && omemoOn {
		required := omemoStore != nil && omemoStore.OMEMORequired(bare)
		if err := c.sendOMEMOChat(ctx, session, bare, body); err != nil {
			if required {
				return fmt.Errorf("omemo required: %w", err)
			}
			// Fall through to OX or plaintext
			c.emit(Event{Type: EventStatus, Message: "omemo encrypt failed — trying fallback"})
		} else {
			return nil
		}
	} else if isRoom && omemoOn {
		if err := c.sendOMEMOMUC(ctx, session, bare, body); err != nil {
			c.emit(Event{Type: EventStatus, Message: "omemo muc: " + err.Error() + " — sending plaintext"})
		} else {
			return nil
		}
	} else if !isRoom && omemoStore != nil && omemoStore.OMEMORequired(bare) {
		return fmt.Errorf("omemo required for %s but omemo unavailable", bare)
	}

	c.mu.Lock()
	oxStore := c.oxStore
	preferOX := oxStore != nil && oxStore.PreferOX(bare)
	c.mu.Unlock()
	if !isRoom && oxStore != nil && (preferOX || !omemoOn) {
		if err := c.sendOXChat(ctx, session, bare, body); err != nil {
			if preferOX {
				return fmt.Errorf("ox required: %w", err)
			}
			c.emit(Event{Type: EventStatus, Message: "ox encrypt failed — sending plaintext"})
		} else {
			return nil
		}
	}

	id := randomID()
	msgType := stanza.ChatMessage
	if isRoom {
		msgType = stanza.GroupChatMessage
	}
	msg := stanza.Message{ID: id, To: to.Bare(), Type: msgType}
	var parts []xml.TokenReader
	parts = append(parts, xmlstream.Wrap(
		xmlstream.Token(xml.CharData(body)),
		xml.StartElement{Name: xml.Name{Local: "body"}},
	))
	if !isRoom {
		parts = append(parts, xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsReceipts, Local: "request"}}))
		parts = append(parts, xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsMarkers, Local: "markable"}}))
	}
	parts = append(parts, xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsChatStates, Local: "active"}}))
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(parts...))); err != nil {
		return err
	}
	cm := ChatMessage{
		ID: id, ConvJID: to.Bare().String(), From: session.LocalAddr().Bare().String(),
		To: to.Bare().String(), Body: body, Out: true, IsMUC: isRoom,
		IsMe: isMeCommand(body), IsURL: isHTTPURL(body), Time: time.Now(), Receipt: "requested",
		PlaintextHint: omemoOn && !isRoom,
	}
	if isRoom {
		cm.Nick = c.roomNick(to.Bare().String())
	}
	c.emit(Event{Type: EventMessage, Chat: cm})
	return nil
}

// SendChatState sends a chat state to the active 1:1 conversation.
func (c *Client) SendChatState(ctx context.Context, convJID, state string) error {
	c.mu.Lock()
	session := c.session
	_, isRoom := c.rooms[convJID]
	c.mu.Unlock()
	if session == nil || isRoom || state == "" {
		return nil
	}
	to, err := jid.Parse(convJID)
	if err != nil {
		return err
	}
	msg := stanza.Message{To: to.Bare(), Type: stanza.ChatMessage}
	return session.Send(ctx, msg.Wrap(xmlstream.Wrap(nil, xml.StartElement{
		Name: xml.Name{Space: nsChatStates, Local: state},
	})))
}

// SendCorrection replaces a previous outgoing message body.
func (c *Client) SendCorrection(ctx context.Context, convJID, replaceID, body string) error {
	c.mu.Lock()
	session := c.session
	_, isRoom := c.rooms[convJID]
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	to, err := jid.Parse(convJID)
	if err != nil {
		return err
	}
	id := randomID()
	msgType := stanza.ChatMessage
	if isRoom {
		msgType = stanza.GroupChatMessage
	}
	msg := stanza.Message{ID: id, To: to.Bare(), Type: msgType}
	parts := []xml.TokenReader{
		xmlstream.Wrap(xmlstream.Token(xml.CharData(body)), xml.StartElement{Name: xml.Name{Local: "body"}}),
		xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Space: nsReplace, Local: "replace"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: replaceID}},
		}),
	}
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(parts...))); err != nil {
		return err
	}
	c.emit(Event{Type: EventMessageUpdate, Chat: ChatMessage{
		ID: id, ReplaceID: replaceID, ConvJID: to.Bare().String(), Body: body, Out: true, IsMUC: isRoom, Time: time.Now(),
	}})
	return nil
}

// SendDisplayed sends a displayed chat marker.
func (c *Client) SendDisplayed(ctx context.Context, convJID, messageID string) error {
	c.mu.Lock()
	session := c.session
	_, isRoom := c.rooms[convJID]
	c.mu.Unlock()
	if session == nil || messageID == "" || isRoom {
		return nil
	}
	to, err := jid.Parse(convJID)
	if err != nil {
		return err
	}
	msg := stanza.Message{To: to.Bare(), Type: stanza.ChatMessage}
	return session.Send(ctx, msg.Wrap(xmlstream.Wrap(nil, xml.StartElement{
		Name: xml.Name{Space: nsMarkers, Local: "displayed"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: messageID}},
	})))
}

// JoinRoom joins a MUC.
func (c *Client) JoinRoom(ctx context.Context, roomJID, nick string) error {
	c.mu.Lock()
	session := c.session
	mucClient := c.mucClient
	c.mu.Unlock()
	if session == nil || mucClient == nil {
		return fmt.Errorf("not connected")
	}
	room, err := jid.Parse(roomJID)
	if err != nil {
		return err
	}
	if nick == "" {
		nick = c.jid.Localpart()
		if nick == "" {
			nick = "nurix"
		}
	}
	room, err = room.Bare().WithResource(nick)
	if err != nil {
		return err
	}
	ch, err := mucClient.Join(ctx, room, session, muc.Nick(nick), muc.MaxHistory(50))
	if err != nil {
		return err
	}
	key := room.Bare().String()
	c.mu.Lock()
	c.rooms[key] = ch
	if c.roomMeta == nil {
		c.roomMeta = make(map[string]*roomInfo)
	}
	c.roomMeta[key] = &roomInfo{Name: key, Nick: nick}
	// Do not insert into c.roster — rooms come from c.rooms in snapshots.
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventRoom, Message: "joined " + key, Roster: snap, Item: RosterItem{JID: key, IsRoom: true}})
	c.emit(Event{Type: EventRoster, Roster: snap})
	return nil
}

// LeaveRoom leaves a joined MUC.
func (c *Client) LeaveRoom(ctx context.Context, roomJID string) error {
	c.mu.Lock()
	ch := c.rooms[roomJID]
	c.mu.Unlock()
	if ch == nil {
		return fmt.Errorf("not in room")
	}
	if err := ch.Leave(ctx, ""); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.rooms, roomJID)
	delete(c.roomMeta, roomJID)
	delete(c.occupants, roomJID)
	delete(c.occupantIDs, roomJID)
	delete(c.occupantNicks, roomJID)
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventRoom, Message: "left " + roomJID, Roster: snap})
	c.emit(Event{Type: EventRoster, Roster: snap})
	c.emit(Event{Type: EventOccupants, Message: roomJID, Occupants: nil})
	return nil
}

// SetRoomSubject sets the MUC subject.
func (c *Client) SetRoomSubject(ctx context.Context, roomJID, subject string) error {
	c.mu.Lock()
	ch := c.rooms[roomJID]
	c.mu.Unlock()
	if ch == nil {
		return fmt.Errorf("not in room")
	}
	if err := ch.Subject(ctx, subject); err != nil {
		return err
	}
	c.mu.Lock()
	if c.roomMeta == nil {
		c.roomMeta = make(map[string]*roomInfo)
	}
	if c.roomMeta[roomJID] == nil {
		c.roomMeta[roomJID] = &roomInfo{Name: roomJID}
	}
	c.roomMeta[roomJID].Subject = subject
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventRoom, Roster: snap, Item: RosterItem{JID: roomJID, IsRoom: true, Subject: subject}})
	return nil
}

// FetchHistory loads MAM for a 1:1 conversation or MUC archive.
func (c *Client) FetchHistory(ctx context.Context, withJID string) error {
	c.mu.Lock()
	session := c.session
	handler := c.histHandler
	domain := c.jid.Domain()
	_, isRoom := c.rooms[withJID]
	c.mu.Unlock()
	if session == nil || handler == nil {
		return fmt.Errorf("not connected")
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
	c.emit(Event{Type: EventStatus, Message: fmt.Sprintf("history: %d messages", count)})
	return nil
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

// UploadFile uploads a file via HTTP Upload and sends the URL.
func (c *Client) UploadFile(ctx context.Context, convJID, path string) error {
	c.mu.Lock()
	session := c.session
	uploadTo := c.uploadJID
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	if uploadTo.Equal(jid.JID{}) {
		return fmt.Errorf("no HTTP upload service discovered")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	slot, err := upload.GetSlot(ctx, upload.File{
		Name: filepath.Base(path),
		Size: int(st.Size()),
	}, uploadTo, session)
	if err != nil {
		return err
	}
	req, err := slot.Put(ctx, f)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upload failed: %s", resp.Status)
	}
	url := ""
	if slot.GetURL != nil {
		url = slot.GetURL.String()
	}
	if url == "" {
		return fmt.Errorf("upload succeeded but no get URL")
	}
	return c.SendChat(ctx, convJID, url)
}

// Block adds a JID to the blocklist.
func (c *Client) Block(ctx context.Context, bare string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	j, err := jid.Parse(bare)
	if err != nil {
		return err
	}
	if err := blocklist.Add(ctx, session, j.Bare()); err != nil {
		return err
	}
	c.mu.Lock()
	c.blocked[j.Bare().String()] = true
	list := c.blockedSliceLocked()
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventBlocklist, Blocked: list, Roster: snap})
	return nil
}

// Unblock removes a JID from the blocklist.
func (c *Client) Unblock(ctx context.Context, bare string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	j, err := jid.Parse(bare)
	if err != nil {
		return err
	}
	if err := blocklist.Remove(ctx, session, j.Bare()); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.blocked, j.Bare().String())
	list := c.blockedSliceLocked()
	c.mu.Unlock()
	c.fetchRoster(ctx)
	c.emit(Event{Type: EventBlocklist, Blocked: list})
	return nil
}

// Blocked returns the current blocklist snapshot.
func (c *Client) Blocked() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.blockedSliceLocked()
}

// SavedCredentials returns last successful connect credentials for reconnect.
func (c *Client) SavedCredentials() (account, password, resource string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.account == "" || c.password == "" {
		return "", "", "", false
	}
	return c.account, c.password, c.resource, true
}

// Disconnect closes the session.
func (c *Client) Disconnect() error {
	c.stopKeepalive()
	c.mu.Lock()
	session := c.session
	cancel := c.cancel
	c.session = nil
	c.cancel = nil
	c.omemo = nil
	c.oxStore = nil
	c.rooms = make(map[string]*muc.Channel)
	c.roomMeta = make(map[string]*roomInfo)
	c.occupants = make(map[string]map[string]string)
	c.occupantIDs = make(map[string]map[string]string)
	c.occupantNicks = make(map[string]map[string]string)
	c.pendingOccupant = make(map[string]string)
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

// UploadAvailable reports whether an upload service was discovered.
func (c *Client) UploadAvailable() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.uploadJID.Equal(jid.JID{})
}
