package xmppclient

import (
	"context"
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/disco"
	"mellium.im/xmpp/disco/info"
	xmppcrypto "mellium.im/xmpp/crypto"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/ping"
	"mellium.im/xmpp/stanza"

	nxomemo "gitlab.com/nurinet/nurix/internal/xmpp/omemo"
	"gitlab.com/nurinet/nurix/internal/xmpp/ox"
)

const capsNode = "https://gitlab.com/nurinet/nurix"

// SetOXEnabled toggles OX preference.
func (c *Client) SetOXEnabled(enabled bool) {
	c.mu.Lock()
	c.oxWanted = enabled
	c.mu.Unlock()
}

// OXEnabled reports whether OX is active.
func (c *Client) OXEnabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.oxStore != nil
}

func (c *Client) setupOX(ctx context.Context) {
	c.mu.Lock()
	wanted := c.oxWanted
	bare := c.jid.Bare().String()
	c.mu.Unlock()
	if !wanted {
		return
	}
	store, err := ox.OpenStore(bare)
	if err != nil {
		c.log.Warn("ox store", "err", err)
		c.emit(Event{Type: EventStatus, Message: "ox: " + err.Error()})
		return
	}
	c.mu.Lock()
	session := c.session
	c.oxStore = store
	c.mu.Unlock()
	if session == nil {
		return
	}
	if err := ox.PublishPublicKey(ctx, session, store); err != nil {
		c.log.Warn("ox publish", "err", err)
		c.emit(Event{Type: EventStatus, Message: "ox publish: " + err.Error()})
		return
	}
	c.emit(Event{Type: EventStatus, Message: "ox ready fp " + store.Fingerprint()})
}

// nurixFeatures advertises disco features / identity for caps.
type nurixFeatures struct {
	omemo, ox bool
}

func (n nurixFeatures) ForFeatures(node string, f func(info.Feature) error) error {
	feats := []string{
		disco.NSInfo,
		"jabber:iq:version",
		"urn:xmpp:time",
		"urn:xmpp:receipts",
		"urn:xmpp:chat-markers:0",
		"http://jabber.org/protocol/chatstates",
		"urn:xmpp:mam:2",
		"http://jabber.org/protocol/muc",
		"urn:xmpp:bookmarks:1",
		nsAttention,
		nsOccupantID,
	}
	if n.omemo {
		feats = append(feats, nxomemo.NS)
	}
	if n.ox {
		feats = append(feats, ox.NS)
	}
	for _, v := range feats {
		if err := f(info.Feature{Var: v}); err != nil {
			return err
		}
	}
	return nil
}

func (n nurixFeatures) ForIdentities(node string, f func(info.Identity) error) error {
	return f(info.Identity{Category: "client", Type: "console", Name: "nurix"})
}

func (c *Client) capsOpts() []mux.Option {
	c.mu.Lock()
	omemoOn, oxOn := c.omemoWanted, c.oxWanted
	c.mu.Unlock()
	nf := nurixFeatures{omemo: omemoOn, ox: oxOn}
	return []mux.Option{
		mux.Feature(nf),
		mux.Ident(nf),
		disco.HandleWithURI(capsNode, sha1.New()),
	}
}

func (c *Client) sendCapsPresence(ctx context.Context, session *xmpp.Session) {
	c.mu.Lock()
	omemoOn, oxOn := c.omemoWanted, c.oxWanted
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
	_ = session.Send(ctx, stanza.Presence{Type: stanza.AvailablePresence}.Wrap(caps.TokenReader()))
}

func (c *Client) handleOXMessage(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok || start.Name.Local != "openpgp" {
		return nil
	}
	d := xml.NewTokenDecoder(t)
	b64, err := ox.ParseOpenPGPStart(d, start)
	if err != nil {
		return nil
	}
	c.mu.Lock()
	store := c.oxStore
	c.mu.Unlock()
	cm := ChatMessage{
		ID: msg.ID, ConvJID: bareString(msg.From), From: bareString(msg.From),
		To: bareString(msg.To), Encrypted: true, IsMUC: msg.Type == stanza.GroupChatMessage,
	}
	if store == nil {
		cm.Body = "[OX encrypted — enable ox in config]"
		cm.Undecryptable = true
		c.emit(Event{Type: EventMessage, Chat: cm})
		return nil
	}
	peer, _ := store.LoadPeerPublic(bareString(msg.From))
	var peers openpgp.EntityList
	if peer != nil {
		peers = openpgp.EntityList{peer}
	}
	body, err := ox.DecryptMessage(store.Entity(), peers, b64)
	if err != nil {
		cm.Body = "[OX undecryptable: " + err.Error() + "]"
		cm.Undecryptable = true
		c.emit(Event{Type: EventMessage, Chat: cm})
		return nil
	}
	cm.Body = body
	cm.Decrypted = true
	cm.IsMe = isMeCommand(body)
	c.emit(Event{Type: EventMessage, Chat: cm})
	return nil
}

func (c *Client) sendOXChat(ctx context.Context, session *xmpp.Session, toBare, body string) error {
	c.mu.Lock()
	store := c.oxStore
	c.mu.Unlock()
	if store == nil {
		return fmt.Errorf("ox not enabled")
	}
	peer, err := store.LoadPeerPublic(toBare)
	if err != nil {
		if err := ox.FetchPeerPublicKey(ctx, session, store, toBare); err != nil {
			return err
		}
		peer, err = store.LoadPeerPublic(toBare)
		if err != nil {
			return err
		}
	}
	b64, err := ox.EncryptMessage(store.Entity(), []*openpgp.Entity{peer, store.Entity()}, toBare, body)
	if err != nil {
		return err
	}
	to, err := jid.Parse(toBare)
	if err != nil {
		return err
	}
	id := randomID()
	msg := stanza.Message{ID: id, To: to.Bare(), Type: stanza.ChatMessage}
	parts := []xml.TokenReader{
		xmlstream.Wrap(xmlstream.Token(xml.CharData(ox.FallbackBody)), xml.StartElement{Name: xml.Name{Local: "body"}}),
		ox.EMEElement(),
		ox.OpenPGPElement(b64),
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsReceipts, Local: "request"}}),
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsChatStates, Local: "active"}}),
	}
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(parts...))); err != nil {
		return err
	}
	c.emit(Event{Type: EventMessage, Chat: ChatMessage{
		ID: id, ConvJID: toBare, From: session.LocalAddr().Bare().String(),
		To: toBare, Body: body, Out: true, Encrypted: true, Decrypted: true,
		IsMe: isMeCommand(body), Receipt: "requested",
	}})
	return nil
}

// OXFingerprint returns the local OX fingerprint.
func (c *Client) OXFingerprint() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.oxStore == nil {
		return "", fmt.Errorf("ox not enabled")
	}
	return c.oxStore.Fingerprint(), nil
}

// OXPublish republishes the local public key.
func (c *Client) OXPublish(ctx context.Context) error {
	c.mu.Lock()
	store, session := c.oxStore, c.session
	c.mu.Unlock()
	if store == nil || session == nil {
		return fmt.Errorf("ox not enabled")
	}
	return ox.PublishPublicKey(ctx, session, store)
}

// OXFetchPeer fetches and caches a peer OX public key.
func (c *Client) OXFetchPeer(ctx context.Context, bare string) error {
	c.mu.Lock()
	store, session := c.oxStore, c.session
	c.mu.Unlock()
	if store == nil || session == nil {
		return fmt.Errorf("ox not enabled")
	}
	return ox.FetchPeerPublicKey(ctx, session, store, bare)
}

// OXSetPrefer toggles OX preference for a contact.
func (c *Client) OXSetPrefer(bare string, prefer bool) error {
	c.mu.Lock()
	store := c.oxStore
	c.mu.Unlock()
	if store == nil {
		return fmt.Errorf("ox not enabled")
	}
	return store.SetPreferOX(bare, prefer)
}

func (c *Client) roomOccupantBares(room string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := c.occupants[room]
	out := make([]string, 0, len(m))
	seen := map[string]bool{}
	for _, bare := range m {
		if bare == "" || seen[bare] || bare == c.jid.Bare().String() {
			continue
		}
		seen[bare] = true
		out = append(out, bare)
	}
	return out
}

func (c *Client) trackOccupant(room, nick, realBare string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupants == nil {
		c.occupants = make(map[string]map[string]string)
	}
	if c.occupants[room] == nil {
		c.occupants[room] = make(map[string]string)
	}
	if nick == "" {
		return
	}
	// Empty realBare with existing key: leave (caller deletes by clearing via unavailable path).
	// Convention: realBare "" and delete flag — use removeOccupant for leave.
	c.occupants[room][nick] = realBare
}

func (c *Client) removeOccupant(room, nick string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupants != nil && c.occupants[room] != nil {
		delete(c.occupants[room], nick)
	}
}

func (c *Client) occupantRealJID(room, nick string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupants == nil {
		return ""
	}
	return c.occupants[room][nick]
}

func (c *Client) sendOMEMOMUC(ctx context.Context, session *xmpp.Session, roomBare, body string) error {
	peers := c.roomOccupantBares(roomBare)
	if len(peers) == 0 {
		return fmt.Errorf("OMEMO unavailable in this room (no real JIDs / anonymous)")
	}
	svc := c.omemoService()
	if svc == nil || !svc.Enabled() {
		return fmt.Errorf("omemo not enabled")
	}
	sid, keysByJID, payload, deviceErrs, err := svc.EncryptTo(ctx, peers, body)
	if err != nil {
		return err
	}
	for _, de := range deviceErrs {
		c.log.Warn("omemo muc device", "device", de.Device, "err", de.Err)
	}
	enc, err := nxomemo.MarshalEncryptedGrouped(sid, keysByJID, payload)
	if err != nil {
		return err
	}
	to, err := jid.Parse(roomBare)
	if err != nil {
		return err
	}
	id := randomID()
	msg := stanza.Message{ID: id, To: to.Bare(), Type: stanza.GroupChatMessage}
	parts := []xml.TokenReader{
		xmlstream.Wrap(xmlstream.Token(xml.CharData(nxomemo.FallbackBody)), xml.StartElement{Name: xml.Name{Local: "body"}}),
		nxomemo.EMEElement(),
		enc,
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsChatStates, Local: "active"}}),
	}
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(parts...))); err != nil {
		return err
	}
	c.emit(Event{Type: EventMessage, Chat: ChatMessage{
		ID: id, ConvJID: roomBare, From: session.LocalAddr().Bare().String(),
		To: roomBare, Body: body, Out: true, IsMUC: true, Encrypted: true, Decrypted: true,
		Nick: c.roomNick(roomBare), IsMe: isMeCommand(body),
	}})
	return nil
}

func (c *Client) startMUCSelfPing(ctx context.Context) {
	go func() {
		t := time.NewTicker(90 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.mu.Lock()
				session := c.session
				rooms := make([]string, 0, len(c.rooms))
				for r := range c.rooms {
					rooms = append(rooms, r)
				}
				c.mu.Unlock()
				if session == nil {
					continue
				}
				for _, room := range rooms {
					to, err := jid.Parse(room)
					if err != nil {
						continue
					}
					pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
					err = ping.Send(pingCtx, session, to.Bare())
					cancel()
					if err != nil {
						c.emit(Event{Type: EventStatus, Message: fmt.Sprintf("muc self-ping failed for %s — try rejoin", room)})
					}
				}
			}
		}
	}()
}

func parseMUCUserItem(d *xml.Decoder, start xml.StartElement) (realJID string) {
	// Decode nested item within x muc#user
	if start.Name.Space != "http://jabber.org/protocol/muc#user" {
		_ = d.Skip()
		return ""
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return ""
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "item" {
				for _, a := range el.Attr {
					if a.Name.Local == "jid" {
						if j, err := jid.Parse(a.Value); err == nil {
							realJID = j.Bare().String()
						}
					}
				}
				_ = d.Skip()
			} else {
				_ = d.Skip()
			}
		case xml.EndElement:
			if el.Name.Local == start.Name.Local {
				return realJID
			}
		}
	}
}

// ensure Identity option exists - mellium mux has mux.Identity
var _ = strings.TrimSpace
