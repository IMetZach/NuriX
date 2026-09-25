package omemo

import (
	"context"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	omemo "github.com/jim-ww/omemo-go"
	"mellium.im/xmpp"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/pubsub"
	"mellium.im/xmpp/stanza"
)

// Transport implements omemo.Transport via mellium PEP/pubsub.
type Transport struct {
	Session func() *xmpp.Session
}

func (t Transport) session() (*xmpp.Session, error) {
	if t.Session == nil {
		return nil, fmt.Errorf("no session provider")
	}
	s := t.Session()
	if s == nil {
		return nil, fmt.Errorf("not connected")
	}
	return s, nil
}

func (t Transport) FetchDeviceList(ctx context.Context, bare string) (omemo.DeviceList, error) {
	s, err := t.session()
	if err != nil {
		return omemo.DeviceList{}, err
	}
	to, err := jid.Parse(bare)
	if err != nil {
		return omemo.DeviceList{}, err
	}
	iq := stanza.IQ{Type: stanza.GetIQ}
	if !to.Equal(s.LocalAddr().Bare()) {
		iq.To = to.Bare()
	}
	iter := pubsub.FetchIQ(ctx, iq, s, pubsub.Query{Node: NSDevices, MaxItems: 1})
	defer iter.Close()
	if !iter.Next() {
		if err := iter.Err(); err != nil {
			// Missing node → empty list.
			if isItemNotFound(err) {
				return omemo.DeviceList{JID: bare}, nil
			}
			return omemo.DeviceList{}, err
		}
		return omemo.DeviceList{JID: bare}, nil
	}
	_, r := iter.Item()
	list, err := ParseDeviceList(r, bare)
	if err != nil {
		return omemo.DeviceList{}, err
	}
	return list, iter.Err()
}

func (t Transport) PublishDeviceList(ctx context.Context, list omemo.DeviceList) error {
	s, err := t.session()
	if err != nil {
		return err
	}
	_, err = pubsub.Publish(ctx, s, NSDevices, "current", MarshalDeviceList(list))
	return err
}

func (t Transport) FetchBundle(ctx context.Context, dev omemo.Device) (omemo.Bundle, error) {
	s, err := t.session()
	if err != nil {
		return omemo.Bundle{}, err
	}
	to, err := jid.Parse(dev.JID)
	if err != nil {
		return omemo.Bundle{}, err
	}
	iq := stanza.IQ{Type: stanza.GetIQ, To: to.Bare()}
	iter := pubsub.FetchIQ(ctx, iq, s, pubsub.Query{
		Node: NSBundles,
		Item: strconv.FormatUint(uint64(dev.ID), 10),
	})
	defer iter.Close()
	if !iter.Next() {
		if err := iter.Err(); err != nil {
			return omemo.Bundle{}, err
		}
		return omemo.Bundle{}, fmt.Errorf("bundle not found for %s/%d", dev.JID, dev.ID)
	}
	_, r := iter.Item()
	return ParseBundle(r, dev)
}

func (t Transport) PublishBundle(ctx context.Context, bundle omemo.Bundle) error {
	s, err := t.session()
	if err != nil {
		return err
	}
	id := strconv.FormatUint(uint64(bundle.Device.ID), 10)
	_, err = pubsub.Publish(ctx, s, NSBundles, id, MarshalBundle(bundle))
	return err
}

func isItemNotFound(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "item-not-found") ||
		strings.Contains(s, "ItemNotFound") ||
		strings.Contains(s, "404")
}

// DecodeEncryptedTokenReader parses tokens starting at <encrypted>.
func DecodeEncryptedTokenReader(r xml.TokenReader) (sid uint32, keys map[string][]omemo.RecipientKey, payload []byte, err error) {
	return ParseEncrypted(r)
}
