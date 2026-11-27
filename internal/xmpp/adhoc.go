package xmppclient

import (
	"context"
	"fmt"

	"mellium.im/xmpp/commands"
	"mellium.im/xmpp/jid"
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
