// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"errors"

	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/roster"
	"mellium.im/xmpp/stanza"
)

// AddContact puts a JID on the roster and asks to see their presence, then
// records the chat so it shows under direct messages.
func (c *Client) AddContact(ctx context.Context, bare string) (string, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return "", errors.New("not connected")
	}
	j, err := jid.Parse(bare)
	if err != nil {
		return "", err
	}
	j = j.Bare()
	if j.Localpart() == "" {
		return "", errors.New("a contact JID looks like name@server")
	}
	if err := roster.Set(ctx, session, roster.Item{JID: j}); err != nil {
		return "", err
	}
	if err := session.Send(ctx, stanza.Presence{To: j, Type: stanza.SubscribePresence}.Wrap(nil)); err != nil {
		return "", err
	}
	if db := c.DB(); db != nil {
		_ = db.TouchChat(j.String(), false, 1)
	}
	return j.String(), nil
}
