package xmppclient

import (
	"context"
	"encoding/xml"
	"fmt"

	"github.com/ProtonMail/go-crypto/openpgp"
	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"

	"gitlab.com/nurinet/nurix/internal/xmpp/ox"
)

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
