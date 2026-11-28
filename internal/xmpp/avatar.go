package xmppclient

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"os"
	"strings"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/pubsub"
	"mellium.im/xmpp/stanza"

	"github.com/IMetZach/NuriX/internal/storage"
)

const (
	nsAvatarMeta = "urn:xmpp:avatar:metadata"
	nsAvatarData = "urn:xmpp:avatar:data"
)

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
