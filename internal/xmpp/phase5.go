package xmppclient

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"os"
	"strings"
	"time"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/mux"
	"mellium.im/xmpp/pubsub"
	"mellium.im/xmpp/stanza"

	"gitlab.com/nurinet/nurix/internal/storage"
)

const (
	nsOccupantID    = "urn:xmpp:occupant-id:0"
	nsAttention     = "urn:xmpp:attention:0"
	nsLastActivity  = "jabber:iq:last"
	nsJingle        = "urn:xmpp:jingle:1"
	nsAvatarMeta    = "urn:xmpp:avatar:metadata"
	nsAvatarData    = "urn:xmpp:avatar:data"
)

func (c *Client) phase5MuxOpts() []mux.Option {
	return []mux.Option{
		mux.MessageFunc(stanza.ChatMessage, xml.Name{Space: nsAttention, Local: "attention"}, c.handleAttention),
		mux.MessageFunc(stanza.NormalMessage, xml.Name{Space: nsAttention, Local: "attention"}, c.handleAttention),
		mux.MessageFunc(stanza.GroupChatMessage, xml.Name{Space: nsOccupantID, Local: "occupant-id"}, c.handleOccupantIDMessage),
		mux.IQFunc(stanza.SetIQ, xml.Name{Space: nsJingle, Local: "jingle"}, c.handleJingleIQ),
	}
}

// --- Occupant IDs (XEP-0421) ---

func parseOccupantID(start xml.StartElement) string {
	if start.Name.Space != nsOccupantID || start.Name.Local != "occupant-id" {
		return ""
	}
	for _, a := range start.Attr {
		if a.Name.Local == "id" {
			return a.Value
		}
	}
	return ""
}

func (c *Client) trackOccupantID(room, nick, oid string) {
	var nickChange string
	c.mu.Lock()
	if c.occupantIDs == nil {
		c.occupantIDs = make(map[string]map[string]string)
	}
	if c.occupantNicks == nil {
		c.occupantNicks = make(map[string]map[string]string)
	}
	if c.occupantIDs[room] == nil {
		c.occupantIDs[room] = make(map[string]string)
	}
	if c.occupantNicks[room] == nil {
		c.occupantNicks[room] = make(map[string]string)
	}
	if oid == "" {
		if old := c.occupantIDs[room][nick]; old != "" {
			delete(c.occupantNicks[room], old)
		}
		delete(c.occupantIDs[room], nick)
		c.mu.Unlock()
		return
	}
	if prevNick, ok := c.occupantNicks[room][oid]; ok && prevNick != "" && prevNick != nick {
		delete(c.occupantIDs[room], prevNick)
		nickChange = fmt.Sprintf("nick change in %s: %s → %s", room, prevNick, nick)
	}
	c.occupantIDs[room][nick] = oid
	c.occupantNicks[room][oid] = nick
	c.mu.Unlock()
	if nickChange != "" {
		c.emit(Event{Type: EventStatus, Message: nickChange})
	}
}

func (c *Client) occupantIDForNick(room, nick string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.occupantIDs == nil {
		return ""
	}
	return c.occupantIDs[room][nick]
}

func (c *Client) handleOccupantIDMessage(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	tok, err := t.Token()
	if err != nil {
		return nil
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return nil
	}
	oid := parseOccupantID(start)
	_ = xml.NewTokenDecoder(t).Skip()
	if oid == "" || msg.Type != stanza.GroupChatMessage {
		return nil
	}
	room := msg.From.Bare().String()
	nick := msg.From.Resourcepart()
	if nick != "" {
		c.trackOccupantID(room, nick, oid)
	}
	if msg.ID != "" {
		c.mu.Lock()
		if c.pendingOccupant == nil {
			c.pendingOccupant = make(map[string]string)
		}
		c.pendingOccupant[msg.ID] = oid
		c.mu.Unlock()
	}
	return nil
}

// --- Attention (XEP-0224) ---

func (c *Client) handleAttention(msg stanza.Message, t xmlstream.TokenReadEncoder) error {
	_ = xml.NewTokenDecoder(t).Skip()
	from := bareString(msg.From)
	c.emit(Event{Type: EventAttention, Message: "attention from " + from, Item: RosterItem{JID: from}})
	return nil
}

// SendAttention sends an Attention (nudge) to the given bare JID.
func (c *Client) SendAttention(ctx context.Context, bare string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	to, err := jid.Parse(bare)
	if err != nil {
		return err
	}
	id := randomID()
	msg := stanza.Message{ID: id, To: to.Bare(), Type: stanza.ChatMessage}
	payload := xmlstream.MultiReader(
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsAttention, Local: "attention"}}),
		xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsChatStates, Local: "active"}}),
	)
	if err := session.Send(ctx, msg.Wrap(payload)); err != nil {
		return err
	}
	c.emit(Event{Type: EventStatus, Message: "attention sent to " + to.Bare().String()})
	return nil
}

// --- Last Activity (XEP-0012) ---

// LastActivityResult is the response to a jabber:iq:last query.
type LastActivityResult struct {
	Seconds int
	Status  string
}

// QueryLastActivity asks a bare JID (or domain) for last activity / idle time.
func (c *Client) QueryLastActivity(ctx context.Context, bare string) (LastActivityResult, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return LastActivityResult{}, fmt.Errorf("not connected")
	}
	to, err := jid.Parse(bare)
	if err != nil {
		return LastActivityResult{}, err
	}
	var result struct {
		XMLName xml.Name `xml:"jabber:iq:last query"`
		Seconds int      `xml:"seconds,attr"`
		Status  string   `xml:",chardata"`
	}
	iq := stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}
	payload := xmlstream.Wrap(nil, xml.StartElement{Name: xml.Name{Space: nsLastActivity, Local: "query"}})
	if err := session.UnmarshalIQ(ctx, iq.Wrap(payload), &result); err != nil {
		return LastActivityResult{}, err
	}
	return LastActivityResult{Seconds: result.Seconds, Status: strings.TrimSpace(result.Status)}, nil
}

// FormatLastActivity turns seconds into a short human string.
func FormatLastActivity(r LastActivityResult) string {
	d := time.Duration(r.Seconds) * time.Second
	var idle string
	switch {
	case d < time.Minute:
		idle = fmt.Sprintf("%ds", r.Seconds)
	case d < time.Hour:
		idle = fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		idle = fmt.Sprintf("%dh", int(d.Hours()))
	default:
		idle = fmt.Sprintf("%dd", int(d.Hours()/24))
	}
	if r.Status != "" {
		return idle + " (" + r.Status + ")"
	}
	return idle
}

// --- Jingle detect (no A/V) ---

func (c *Client) handleJingleIQ(iq stanza.IQ, t xmlstream.TokenReadEncoder, start *xml.StartElement) error {
	action := ""
	sid := ""
	if start != nil {
		for _, a := range start.Attr {
			switch a.Name.Local {
			case "action":
				action = a.Value
			case "sid":
				sid = a.Value
			}
		}
	}
	_ = xml.NewTokenDecoder(t).Skip()
	from := bareString(iq.From)
	if action == "session-initiate" {
		msg := "incoming call (unsupported) from " + from
		if sid != "" {
			msg += " sid=" + sid
		}
		c.emit(Event{Type: EventStatus, Message: msg})
	}
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return nil
	}
	errStanza := iq.Error(stanza.Error{
		Type:      stanza.Cancel,
		Condition: stanza.FeatureNotImplemented,
		Text:      map[string]string{"": "Jingle A/V is not supported by nurix"},
	})
	_ = session.Send(context.Background(), errStanza)
	return nil
}

// --- PEP User Avatar (XEP-0084) ---

// FetchAvatar tries PEP User Avatar (XEP-0084), then falls back to vcard-temp.
func (c *Client) FetchAvatar(ctx context.Context, bare string) (string, error) {
	path, err := c.FetchPEPAvatar(ctx, bare)
	if err == nil {
		return path, nil
	}
	pepErr := err
	path, err = c.FetchVCardAvatar(ctx, bare)
	if err != nil {
		return "", fmt.Errorf("pep: %v; vcard: %w", pepErr, err)
	}
	return path, nil
}

// FetchPEPAvatar downloads urn:xmpp:avatar:metadata + data into the avatar cache.
func (c *Client) FetchPEPAvatar(ctx context.Context, bare string) (string, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return "", fmt.Errorf("not connected")
	}
	to, err := jid.Parse(bare)
	if err != nil {
		return "", err
	}
	iq := stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}
	iter := pubsub.FetchIQ(ctx, iq, session, pubsub.Query{Node: nsAvatarMeta, MaxItems: 1})
	defer iter.Close()
	if !iter.Next() {
		if err := iter.Err(); err != nil {
			return "", err
		}
		return "", fmt.Errorf("no avatar metadata for %s", bare)
	}
	_, r := iter.Item()
	var meta struct {
		XMLName xml.Name `xml:"urn:xmpp:avatar:metadata metadata"`
		Info    []struct {
			ID   string `xml:"id,attr"`
			Type string `xml:"type,attr"`
		} `xml:"info"`
	}
	if err := xml.NewTokenDecoder(r).Decode(&meta); err != nil {
		return "", err
	}
	if len(meta.Info) == 0 || meta.Info[0].ID == "" {
		return "", fmt.Errorf("empty avatar metadata for %s", bare)
	}
	hash := meta.Info[0].ID
	raw, err := c.fetchAvatarDataBytes(ctx, to, hash)
	if err != nil {
		return "", err
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("empty avatar data for %s", bare)
	}
	path := storage.AvatarPath(to.Bare().String())
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	c.mu.Lock()
	if item, ok := c.roster[to.Bare().String()]; ok {
		item.HasAvatar = true
	}
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventRoster, Roster: snap, Message: "pep avatar cached for " + to.Bare().String()})
	return path, nil
}

func (c *Client) fetchAvatarDataBytes(ctx context.Context, to jid.JID, hash string) ([]byte, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return nil, fmt.Errorf("not connected")
	}
	try := func(q pubsub.Query) ([]byte, error) {
		iter := pubsub.FetchIQ(ctx, stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}, session, q)
		defer iter.Close()
		if !iter.Next() {
			if err := iter.Err(); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("avatar data missing")
		}
		_, r := iter.Item()
		var dataEl struct {
			XMLName xml.Name `xml:"urn:xmpp:avatar:data data"`
			Data    string   `xml:",chardata"`
		}
		if err := xml.NewTokenDecoder(r).Decode(&dataEl); err != nil {
			return nil, err
		}
		return base64.StdEncoding.DecodeString(strings.TrimSpace(dataEl.Data))
	}
	if raw, err := try(pubsub.Query{Node: nsAvatarData, Item: hash}); err == nil {
		return raw, nil
	}
	return try(pubsub.Query{Node: nsAvatarData, MaxItems: 1})
}
