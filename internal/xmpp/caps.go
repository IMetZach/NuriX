// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"crypto/sha1"

	"mellium.im/xmpp"
	"mellium.im/xmpp/disco"
	"mellium.im/xmpp/disco/info"
	"mellium.im/xmpp/mux"

	nxomemo "github.com/IMetZach/NuriX/internal/xmpp/omemo"
	"github.com/IMetZach/NuriX/internal/xmpp/ox"
)

const capsNode = "https://github.com/IMetZach/NuriX"

// nurixFeatures advertises disco features and identity for entity caps.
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
		nsMood,
		nsReplace,
		nsSID,
		nsReply,
		nsReactions,
		nsRetract,
		nsOOB,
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
	_ = c.sendPresenceWithCaps(ctx, session)
}
