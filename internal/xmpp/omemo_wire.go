package xmppclient

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"

	omemolib "github.com/jim-ww/omemo-go"
	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"

	"gitlab.com/nurinet/nurix/internal/storage"
	nxomemo "gitlab.com/nurinet/nurix/internal/xmpp/omemo"
)

// SetOMEMOEnabled toggles OMEMO preference (applied during Connect).
func (c *Client) SetOMEMOEnabled(enabled bool) {
	c.mu.Lock()
	c.omemoWanted = enabled
	c.mu.Unlock()
}

// OMEMOEnabled reports whether OMEMO is active on the current session.
func (c *Client) OMEMOEnabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.omemo != nil && c.omemo.Enabled()
}

func (c *Client) setupOMEMO(ctx context.Context) {
	c.mu.Lock()
	wanted := c.omemoWanted
	c.mu.Unlock()
	if !wanted {
		return
	}
	store, err := storage.OpenOmemo()
	if err != nil {
		c.log.Warn("omemo store", "err", err)
		c.emit(Event{Type: EventStatus, Message: "omemo: store failed"})
		return
	}
	svc := nxomemo.NewService(c.log, store, func() *xmpp.Session {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.session
	})
	bare := c.jid.Bare().String()
	if err := svc.Init(ctx, bare); err != nil {
		c.log.Warn("omemo init", "err", err)
		c.emit(Event{Type: EventStatus, Message: "omemo: " + err.Error()})
		return
	}
	c.mu.Lock()
	c.omemo = svc
	c.mu.Unlock()
	c.emit(Event{Type: EventStatus, Message: fmt.Sprintf("omemo ready (device %d)", svc.Manager().LocalDevice().ID)})
}

func (c *Client) omemoService() *nxomemo.Service {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.omemo
}

func (c *Client) handleOMEMOMessage(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok || start.Name.Local != "encrypted" {
		return nil
	}
	sid, keys, payload, err := decodeEncryptedElement(start, t)
	if err != nil {
		c.emit(Event{Type: EventMessage, Chat: ChatMessage{
			ID: msg.ID, ConvJID: bareString(msg.From), From: bareString(msg.From),
			Body: "[OMEMO: parse error]", Encrypted: true, Undecryptable: true,
		}})
		return nil
	}
	c.deliverOMEMO(msg, sid, keys, payload, false)
	return nil
}

func decodeEncryptedElement(start xml.StartElement, t xml.TokenReader) (uint32, map[string][]omemolib.RecipientKey, []byte, error) {
	d := xml.NewTokenDecoder(t)
	return nxomemo.ParseEncryptedStart(d, start)
}

func (c *Client) deliverOMEMO(msg stanza.Message, sid uint32, keys map[string][]omemolib.RecipientKey, payload []byte, carbon bool) {
	svc := c.omemoService()
	sender := bareString(msg.From)
	isMUC := msg.Type == stanza.GroupChatMessage
	resourceNick := msg.From.Resourcepart()
	oid := ""
	if isMUC && msg.ID != "" {
		c.mu.Lock()
		oid = c.pendingOccupant[msg.ID]
		c.mu.Unlock()
	}
	nick := resourceNick
	if isMUC {
		nick = c.mucDisplayNick(sender, resourceNick, oid, false)
		if real := c.occupantRealJID(sender, nick); real != "" {
			sender = real
		}
	}
	out := false
	if svc != nil && svc.Enabled() && sender == svc.Manager().LocalDevice().JID {
		out = true
	}
	conv := bareString(msg.From)
	if isMUC {
		conv = bareString(msg.From) // room bare
	} else if out {
		conv = bareString(msg.To)
	}
	cm := ChatMessage{
		ID: msg.ID, ConvJID: conv, From: bareString(msg.From), To: bareString(msg.To),
		Out: out, Carbon: carbon, Encrypted: true, IsMUC: isMUC, Nick: nick, OccupantID: oid,
	}
	if svc == nil || !svc.Enabled() {
		cm.Body = "[OMEMO encrypted — enable omemo in config]"
		cm.Undecryptable = true
		c.emit(Event{Type: EventMessage, Chat: cm})
		return
	}
	body, err := svc.Decrypt(context.Background(), sender, sid, keys, payload)
	if err != nil {
		c.log.Warn("omemo decrypt", "err", err, "from", sender)
		cm.Body = "[OMEMO undecryptable: " + err.Error() + "]"
		cm.Undecryptable = true
		c.emit(Event{Type: EventMessage, Chat: cm})
		return
	}
	if body == "" {
		c.emit(Event{Type: EventStatus, Message: "omemo session established with " + sender})
		return
	}
	cm.Body = body
	cm.Decrypted = true
	cm.IsMe = isMeCommand(body)
	cm.IsURL = isHTTPURL(body)
	c.emit(Event{Type: EventMessage, Chat: cm})
}

// OMEMOLocalFingerprint returns the local device fingerprint.
func (c *Client) OMEMOLocalFingerprint(ctx context.Context) (string, error) {
	svc := c.omemoService()
	if svc == nil {
		return "", fmt.Errorf("omemo not enabled")
	}
	return svc.LocalFingerprint(ctx)
}

// OMEMOContactFingerprint returns a contact device fingerprint.
func (c *Client) OMEMOContactFingerprint(ctx context.Context, bare string, deviceID uint32) (string, error) {
	svc := c.omemoService()
	if svc == nil {
		return "", fmt.Errorf("omemo not enabled")
	}
	return svc.ContactFingerprint(ctx, bare, deviceID)
}

// OMEMOSetTrust sets trust for a contact device (0 = first known device).
func (c *Client) OMEMOSetTrust(ctx context.Context, bare string, deviceID uint32, trusted bool) error {
	svc := c.omemoService()
	if svc == nil {
		return fmt.Errorf("omemo not enabled")
	}
	st := omemolib.TrustTrusted
	if !trusted {
		st = omemolib.TrustUntrusted
	}
	if deviceID == 0 {
		ids, err := svc.ListDevices(ctx, bare)
		if err != nil || len(ids) == 0 {
			return fmt.Errorf("no devices")
		}
		deviceID = uint32(ids[0])
	}
	return svc.SetTrust(ctx, bare, deviceID, st)
}

// OMEMOListDevices lists PEP devices for a bare JID.
func (c *Client) OMEMOListDevices(ctx context.Context, bare string) ([]uint32, error) {
	svc := c.omemoService()
	if svc == nil {
		return nil, fmt.Errorf("omemo not enabled")
	}
	ids, err := svc.ListDevices(ctx, bare)
	if err != nil {
		return nil, err
	}
	out := make([]uint32, len(ids))
	for i, id := range ids {
		out[i] = uint32(id)
	}
	return out, nil
}

// OMEMORegenerateKeys rotates local identity keys.
func (c *Client) OMEMORegenerateKeys(ctx context.Context) error {
	svc := c.omemoService()
	if svc == nil {
		return fmt.Errorf("omemo not enabled")
	}
	return svc.RegenerateKeys(ctx, c.jid.Bare().String())
}

// OMEMOSetRequired toggles plaintext refusal for a contact.
func (c *Client) OMEMOSetRequired(bare string, required bool) error {
	svc := c.omemoService()
	if svc == nil || svc.Store() == nil {
		return fmt.Errorf("omemo not enabled")
	}
	return svc.Store().SetOMEMORequired(bare, required)
}

// OMEMOIsRequired reports whether plaintext is refused for bare.
func (c *Client) OMEMOIsRequired(bare string) bool {
	svc := c.omemoService()
	if svc == nil || svc.Store() == nil {
		return false
	}
	return svc.Store().OMEMORequired(bare)
}

func (c *Client) sendOMEMOChat(ctx context.Context, session *xmpp.Session, toBare, body string) error {
	svc := c.omemoService()
	if svc == nil || !svc.Enabled() {
		return fmt.Errorf("omemo not enabled")
	}
	sid, keysByJID, payload, deviceErrs, err := svc.Encrypt(ctx, toBare, body)
	if err != nil {
		return err
	}
	for _, de := range deviceErrs {
		c.log.Warn("omemo device encrypt", "device", de.Device, "err", de.Err)
	}
	enc, err := nxomemo.MarshalEncryptedGrouped(sid, keysByJID, payload)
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
		xmlstream.Wrap(xmlstream.Token(xml.CharData(nxomemo.FallbackBody)), xml.StartElement{Name: xml.Name{Local: "body"}}),
		nxomemo.EMEElement(),
		enc,
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsReceipts, Local: "request"}}),
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsMarkers, Local: "markable"}}),
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsChatStates, Local: "active"}}),
	}
	if err := session.Send(ctx, msg.Wrap(xmlstream.MultiReader(parts...))); err != nil {
		return err
	}
	cm := ChatMessage{
		ID: id, ConvJID: toBare, From: session.LocalAddr().Bare().String(),
		To: toBare, Body: body, Out: true, Encrypted: true, Decrypted: true,
		IsMe: isMeCommand(body), IsURL: isHTTPURL(body), Receipt: "requested",
	}
	c.emit(Event{Type: EventMessage, Chat: cm})
	return nil
}

func isOMEMOFallbackBody(body string) bool {
	return strings.Contains(body, "OMEMO encrypted message")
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
