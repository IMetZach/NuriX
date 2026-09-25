package xmppclient

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"os"
	"strings"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/commands"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"

	"gitlab.com/nurinet/nurix/internal/storage"
)

// AdHocCommand is a discovered ad-hoc command.
type AdHocCommand struct {
	JID  string
	Name string
	Node string
}

// FetchAdHocCommands lists commands offered by toJID (often the account domain).
func (c *Client) FetchAdHocCommands(ctx context.Context, toJID string) ([]AdHocCommand, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return nil, fmt.Errorf("not connected")
	}
	to, err := jid.Parse(toJID)
	if err != nil {
		return nil, err
	}
	iter := commands.Fetch(ctx, to, session)
	defer iter.Close()
	var out []AdHocCommand
	for iter.Next() {
		cmd := iter.Command()
		name := cmd.Name
		if name == "" {
			name = cmd.Node
		}
		out = append(out, AdHocCommand{
			JID:  cmd.JID.String(),
			Name: name,
			Node: cmd.Node,
		})
	}
	return out, iter.Err()
}

// ExecuteAdHoc runs a no-payload ad-hoc command and returns a status note.
func (c *Client) ExecuteAdHoc(ctx context.Context, toJID, node string) (string, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return "", fmt.Errorf("not connected")
	}
	to, err := jid.Parse(toJID)
	if err != nil {
		return "", err
	}
	cmd := commands.Command{JID: to, Node: node, Action: "execute"}
	resp, payload, err := cmd.Execute(ctx, nil, session)
	if err != nil {
		return "", err
	}
	if payload != nil {
		_ = payload.Close()
	}
	status := resp.Status
	if status == "" {
		status = "ok"
	}
	return fmt.Sprintf("%s: %s", node, status), nil
}

// FetchVCardAvatar downloads a vcard-temp PHOTO into the avatar cache.
func (c *Client) FetchVCardAvatar(ctx context.Context, bare string) (string, error) {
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
	var result struct {
		XMLName xml.Name `xml:"vcard-temp vCard"`
		Photo   struct {
			Binval string `xml:"BINVAL"`
			Type   string `xml:"TYPE"`
		} `xml:"PHOTO"`
	}
	iq := stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}
	payload := xmlstream.Wrap(nil, xml.StartElement{
		Name: xml.Name{Space: "vcard-temp", Local: "vCard"},
	})
	if err := session.UnmarshalIQ(ctx, iq.Wrap(payload), &result); err != nil {
		return "", err
	}
	bin := strings.TrimSpace(result.Photo.Binval)
	if bin == "" {
		return "", fmt.Errorf("no photo in vcard")
	}
	data, err := base64.StdEncoding.DecodeString(bin)
	if err != nil {
		data = []byte(bin)
	}
	path := storage.AvatarPath(to.Bare().String())
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	c.mu.Lock()
	if item, ok := c.roster[to.Bare().String()]; ok {
		item.HasAvatar = true
	}
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()
	c.emit(Event{Type: EventRoster, Roster: snap, Message: "avatar cached for " + to.Bare().String()})
	return path, nil
}
