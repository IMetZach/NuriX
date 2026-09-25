package ox

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"time"

	"mellium.im/xmlstream"
	"mellium.im/xmpp"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/pubsub"
	"mellium.im/xmpp/stanza"
)

// PublishPublicKey publishes the local public key and metadata to PEP.
func PublishPublicKey(ctx context.Context, s *xmpp.Session, store *Store) error {
	raw, err := store.PublicKeyBytes()
	if err != nil {
		return err
	}
	fp := store.Fingerprint()
	node := NSPublicKeys + ":" + fp
	item := xmlstream.Wrap(
		xmlstream.Wrap(
			xmlstream.Token(xml.CharData(base64.StdEncoding.EncodeToString(raw))),
			xml.StartElement{Name: xml.Name{Local: "data"}},
		),
		xml.StartElement{Name: xml.Name{Space: NS, Local: "public-key"}},
	)
	ts := time.Now().UTC().Format(time.RFC3339)
	if _, err := pubsub.Publish(ctx, s, node, ts, item); err != nil {
		return fmt.Errorf("publish key data: %w", err)
	}
	meta := xmlstream.Wrap(
		xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Local: "pubkey-metadata"},
			Attr: []xml.Attr{
				{Name: xml.Name{Local: "v4-fingerprint"}, Value: fp},
				{Name: xml.Name{Local: "date"}, Value: ts},
			},
		}),
		xml.StartElement{Name: xml.Name{Space: NS, Local: "public-keys-list"}},
	)
	if _, err := pubsub.Publish(ctx, s, NSPublicKeys, "current", meta); err != nil {
		return fmt.Errorf("publish key metadata: %w", err)
	}
	return nil
}

// FetchPeerPublicKey downloads a peer's OX public key from PEP into the store.
func FetchPeerPublicKey(ctx context.Context, s *xmpp.Session, store *Store, bare string) error {
	to, err := jid.Parse(bare)
	if err != nil {
		return err
	}
	iq := stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}
	iter := pubsub.FetchIQ(ctx, iq, s, pubsub.Query{Node: NSPublicKeys, MaxItems: 1})
	defer iter.Close()
	if !iter.Next() {
		if err := iter.Err(); err != nil {
			return err
		}
		return fmt.Errorf("no OX public-keys metadata for %s", bare)
	}
	_, r := iter.Item()
	var list struct {
		XMLName xml.Name `xml:"urn:xmpp:openpgp:0 public-keys-list"`
		Keys    []struct {
			FP string `xml:"v4-fingerprint,attr"`
		} `xml:"pubkey-metadata"`
	}
	if err := xml.NewTokenDecoder(r).Decode(&list); err != nil {
		return err
	}
	if len(list.Keys) == 0 || list.Keys[0].FP == "" {
		return fmt.Errorf("empty OX metadata for %s", bare)
	}
	fp := list.Keys[0].FP
	dataNode := NSPublicKeys + ":" + fp
	iter2 := pubsub.FetchIQ(ctx, stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}, s, pubsub.Query{Node: dataNode, MaxItems: 1})
	defer iter2.Close()
	if !iter2.Next() {
		if err := iter2.Err(); err != nil {
			return err
		}
		return fmt.Errorf("OX key data missing for %s", bare)
	}
	_, r2 := iter2.Item()
	var pk struct {
		XMLName xml.Name `xml:"urn:xmpp:openpgp:0 public-key"`
		Data    string   `xml:"data"`
	}
	if err := xml.NewTokenDecoder(r2).Decode(&pk); err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(pk.Data)
	if err != nil {
		return err
	}
	return store.SavePeerPublic(bare, raw)
}

// OpenPGPElement wraps base64 ciphertext.
func OpenPGPElement(b64 string) xml.TokenReader {
	return xmlstream.Wrap(
		xmlstream.Token(xml.CharData(b64)),
		xml.StartElement{Name: xml.Name{Space: NS, Local: "openpgp"}},
	)
}

// EMEElement returns the OX EME hint.
func EMEElement() xml.TokenReader {
	return xmlstream.Wrap(nil, xml.StartElement{
		Name: xml.Name{Space: NSEME, Local: "encryption"},
		Attr: []xml.Attr{
			{Name: xml.Name{Local: "namespace"}, Value: NS},
			{Name: xml.Name{Local: "name"}, Value: "OpenPGP"},
		},
	})
}

// ParseOpenPGPStart extracts base64 from an openpgp element.
func ParseOpenPGPStart(d *xml.Decoder, start xml.StartElement) (string, error) {
	var el struct {
		Data string `xml:",chardata"`
	}
	if err := d.DecodeElement(&el, &start); err != nil {
		return "", err
	}
	return el.Data, nil
}
