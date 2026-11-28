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
	"sync/atomic"
	"time"

	"mellium.im/sasl"
	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/blocklist"
	"mellium.im/xmpp/carbons"
	"mellium.im/xmpp/disco"
	"mellium.im/xmpp/disco/items"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/muc"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/ping"
	"mellium.im/xmpp/roster"
	"mellium.im/xmpp/stanza"
	"mellium.im/xmpp/upload"
	"mellium.im/xmpp/version"
	"mellium.im/xmpp/xtime"

	"github.com/IMetZach/NuriX/internal/storage"
	nxomemo "github.com/IMetZach/NuriX/internal/xmpp/omemo"
	"github.com/IMetZach/NuriX/internal/xmpp/ox"
)

// Client wraps a mellium XMPP session.
type Client struct {
	version string
	log     *slog.Logger
	events  chan Event
	db      atomic.Pointer[storage.DB]
	self    atomic.Value // bare JID string

	mamMu      sync.Mutex
	mamPending map[string]*mamQuery

	grabMu         sync.Mutex
	urlGrabDefault bool
	grabDir        string
	messageDir     string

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
	uploadJID   jid.JID
	mucService  jid.JID
	keepalive   *time.Ticker
	pendingBody map[string]string // msg ID -> body (for corrections)

	omemoWanted   bool
	omemo         *nxomemo.Service
	oxWanted      bool
	oxStore       *ox.Store
	occupants     map[string]map[string]string    // room bare -> nick -> real bare JID ("" if anonymous)
	occupantRoles map[string]map[string][2]string // room bare -> nick -> role, affiliation

	// XEP-0421 occupant IDs
	occupantIDs     map[string]map[string]string // room -> nick -> occupant-id
	occupantNicks   map[string]map[string]string // room -> occupant-id -> nick
	pendingOccupant map[string]string            // message ID -> occupant-id

	presenceShow   string // "", away, xa, dnd
	presenceStatus string
	mamOldest      map[string]string // conv bare -> oldest archive id (RSM first)
	mamComplete    map[string]bool
}

type roomInfo struct {
	Name    string
	Subject string
	Nick    string // our nick in the room
}

// SetVersion sets the version this client reports to software version
// queries (XEP-0092). Call it before Connect.
func (c *Client) SetVersion(v string) { c.version = strings.TrimSpace(v) }

func (c *Client) softwareVersion() string {
	if c.version == "" {
		return "unknown"
	}
	return c.version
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
		mamOldest:   make(map[string]string),
		mamComplete: make(map[string]bool),
	}
}

// Events returns the read-only event channel.
func (c *Client) Events() <-chan Event { return c.events }

func (c *Client) emit(e Event) {
	c.record(e)
	select {
	case c.events <- e:
	default:
		c.log.Warn("event dropped", "type", e.Type)
	}
}

func (c *Client) featureMuxOpts() []mux.Option {
	opts := c.capsOpts()
	opts = append(opts, c.attentionMuxOpts()...)
	opts = append(opts, c.jingleMuxOpts()...)
	return opts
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
	c.self.Store(addr.Bare().String())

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
	if c.pendingBody == nil {
		c.pendingBody = make(map[string]string)
	}
	c.mu.Unlock()

	m := mux.New(
		stanza.NSClient,
		append([]mux.Option{
			ping.Handle(),
			version.Handle(version.Query{Name: "nurix", Version: c.softwareVersion(), OS: runtime.GOOS}),
			xtime.Handle(xtime.Handler{}),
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
			roster.Handle(roster.Handler{Push: c.handleRosterPush}),
		}, c.featureMuxOpts()...)...,
	)

	go func() {
		err := session.Serve(stanzaTap{c: c, next: m})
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
	// The items reply holds the stream until it is closed, so collect the
	// items before asking each one for its features.
	iter := disco.FetchItems(discoCtx, items.Item{JID: domain}, session)
	var found []jid.JID
	for iter.Next() {
		found = append(found, iter.Item().JID)
	}
	_ = iter.Close()
	for _, item := range found {
		info, err := disco.GetInfo(discoCtx, "", item, session)
		if err != nil {
			if discoCtx.Err() != nil {
				break
			}
			continue
		}
		for _, id := range info.Identity {
			if id.Category == "conference" && id.Type == "text" {
				c.mu.Lock()
				if c.mucService.Equal(jid.JID{}) {
					c.mucService = item
				}
				c.mu.Unlock()
			}
		}
		for _, f := range info.Features {
			if f.Var == upload.NS {
				c.mu.Lock()
				c.uploadJID = item
				c.mu.Unlock()
				c.emit(Event{Type: EventStatus, Message: "upload service: " + item.String()})
			}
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

// handlePresence applies one whole <presence>: room occupants, roles, and
// real JIDs, or a contact's availability.
func (c *Client) handlePresence(pp parsedPresence) {
	p := pp.P
	if p.Type != stanza.AvailablePresence && p.Type != stanza.UnavailablePresence {
		return
	}
	key := bareString(p.From)
	if key == "" || key == c.selfBare() {
		return
	}
	nick := p.From.Resourcepart()
	show, status := pp.Show, pp.Status
	c.mu.Lock()
	_, isRoom := c.rooms[key]
	c.mu.Unlock()
	if pp.MUC {
		isRoom = true
	}
	if isRoom {
		if nick == "" {
			return
		}
		if p.Type != stanza.UnavailablePresence {
			c.trackOccupant(key, nick, pp.RealJID)
			c.trackRole(key, nick, pp.Role, pp.Affiliation)
			if pp.OccupantID != "" {
				c.trackOccupantID(key, nick, pp.OccupantID)
			}
		} else {
			c.removeOccupant(key, nick)
			c.trackOccupantID(key, nick, "")
		}
		c.emit(Event{Type: EventOccupants, Message: key, Occupants: c.RoomOccupants(key)})
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.roster[key]
	if !ok {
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
}

func (c *Client) rosterSnapshotLocked() []RosterItem {
	out := make([]RosterItem, 0, len(c.roster)+len(c.rooms))
	self, _ := c.self.Load().(string)
	for _, item := range c.roster {
		if c.blocked[item.JID] || item.JID == self {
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
	parts = append(parts, originID(id))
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

// SendChatState sends an XEP-0085 chat state to a direct chat or a room.
func (c *Client) SendChatState(ctx context.Context, convJID, state string) error {
	c.mu.Lock()
	session := c.session
	_, isRoom := c.rooms[convJID]
	c.mu.Unlock()
	if session == nil || state == "" {
		return nil
	}
	to, err := jid.Parse(convJID)
	if err != nil {
		return err
	}
	msg := stanza.Message{To: to.Bare(), Type: stanza.ChatMessage}
	if isRoom {
		msg.Type = stanza.GroupChatMessage
	}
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
		originID(id),
	}
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(parts...))); err != nil {
		return err
	}
	cm := ChatMessage{
		ID: id, ReplaceID: replaceID, ConvJID: to.Bare().String(), Body: body, Out: true, IsMUC: isRoom, Time: time.Now(),
	}
	if isRoom {
		cm.Nick = c.roomNick(cm.ConvJID)
	}
	c.emit(Event{Type: EventMessageUpdate, Chat: cm})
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
	// A file body would be sent chunked; upload services need the length
	// they issued the slot for.
	req.ContentLength = st.Size()
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/octet-stream")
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
	if c.wouldEncrypt(convJID) {
		return c.SendChat(ctx, convJID, url)
	}
	return c.sendFileLink(ctx, convJID, url)
}

// sendFileLink sends an uploaded file's URL as the body and as an XEP-0066
// out-of-band link, so clients can show the file inline.
func (c *Client) sendFileLink(ctx context.Context, conv, url string) error {
	session, msg, isRoom, err := c.outgoing(conv)
	if err != nil {
		return err
	}
	oob := xmlstream.Wrap(
		xmlstream.Wrap(xmlstream.Token(xml.CharData(url)), xml.StartElement{Name: xml.Name{Local: "url"}}),
		xml.StartElement{Name: xml.Name{Space: nsOOB, Local: "x"}},
	)
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(bodyElement(url), oob, originID(msg.ID)))); err != nil {
		return err
	}
	cm := ChatMessage{ID: msg.ID, ConvJID: conv, From: c.selfBare(), To: conv, Body: url, URL: url, IsURL: true, Out: true, IsMUC: isRoom, Time: time.Now()}
	if isRoom {
		cm.Nick = c.roomNick(conv)
	}
	c.emit(Event{Type: EventMessage, Chat: cm})
	return nil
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

// Roster returns the contacts and joined rooms the sidebar lists.
func (c *Client) Roster() []RosterItem {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rosterSnapshotLocked()
}

// Self returns this account's bare JID, or "" before the first connect.
func (c *Client) Self() string { return c.selfBare() }

// StatusLine is the status bar text: the account and the bound resource, plus
// the presence when it is not plain available.
func (c *Client) StatusLine() string {
	c.mu.Lock()
	session := c.session
	show := c.presenceShow
	c.mu.Unlock()
	if session == nil {
		return "not connected"
	}
	addr := session.LocalAddr()
	line := addr.Bare().String()
	if res := addr.Resourcepart(); res != "" {
		line += " · " + res
	}
	if show != "" {
		line += " · " + PresenceLabel(show)
	}
	return line
}

// RoomNick returns our nick in a joined room.
func (c *Client) RoomNick(room string) string { return c.roomNick(room) }
