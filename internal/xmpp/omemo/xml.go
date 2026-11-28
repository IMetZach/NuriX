package omemo

import (
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	omemo "github.com/jim-ww/omemo-go"
	"mellium.im/xmlstream"
)

const (
	NS        = "urn:xmpp:omemo:2"
	NSDevices = "urn:xmpp:omemo:2:devices"
	NSBundles = "urn:xmpp:omemo:2:bundles"
	NSEME     = "urn:xmpp:eme:0"
	NSSCE     = "urn:xmpp:sce:1"
)

// DeviceListXML is the PEP devices payload.
type DeviceListXML struct {
	XMLName xml.Name          `xml:"urn:xmpp:omemo:2 devices"`
	Devices []deviceIDAttrXML `xml:"device"`
}

type deviceIDAttrXML struct {
	ID uint32 `xml:"id,attr"`
}

// BundleXML is the PEP bundle payload.
type BundleXML struct {
	XMLName xml.Name `xml:"urn:xmpp:omemo:2 bundle"`
	SPK     struct {
		ID   uint32 `xml:"id,attr"`
		Data string `xml:",chardata"`
	} `xml:"spk"`
	SPKS    string `xml:"spks"`
	IK      string `xml:"ik"`
	PreKeys struct {
		Keys []struct {
			ID   uint32 `xml:"id,attr"`
			Data string `xml:",chardata"`
		} `xml:"pk"`
	} `xml:"prekeys"`
}

// EncryptedXML is an OMEMO message element.
type EncryptedXML struct {
	XMLName xml.Name `xml:"urn:xmpp:omemo:2 encrypted"`
	Header  struct {
		SID  uint32 `xml:"sid,attr"`
		Keys []struct {
			JID  string `xml:"jid,attr"`
			Keys []struct {
				RID  uint32 `xml:"rid,attr"`
				KEX  string `xml:"kex,attr"`
				Data string `xml:",chardata"`
			} `xml:"key"`
		} `xml:"keys"`
	} `xml:"header"`
	Payload string `xml:"payload"`
}

func b64(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

func unb64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// MarshalDeviceList encodes a device list for PEP publish.
func MarshalDeviceList(list omemo.DeviceList) xml.TokenReader {
	attrs := make([]xml.TokenReader, 0, len(list.Devices))
	for _, id := range list.Devices {
		attrs = append(attrs, xmlstream.Wrap(nil, xml.StartElement{
			Name: xml.Name{Local: "device"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: strconv.FormatUint(uint64(id), 10)}},
		}))
	}
	return xmlstream.Wrap(xmlstream.MultiReader(attrs...), xml.StartElement{
		Name: xml.Name{Space: NS, Local: "devices"},
	})
}

// ParseDeviceList decodes a devices element.
func ParseDeviceList(r xml.TokenReader, jid string) (omemo.DeviceList, error) {
	var raw DeviceListXML
	if err := xml.NewTokenDecoder(r).Decode(&raw); err != nil {
		return omemo.DeviceList{}, err
	}
	list := omemo.DeviceList{JID: jid}
	for _, d := range raw.Devices {
		list.Devices = append(list.Devices, omemo.DeviceID(d.ID))
	}
	return list, nil
}

// MarshalBundle encodes a bundle for PEP publish.
func MarshalBundle(b omemo.Bundle) xml.TokenReader {
	var parts []xml.TokenReader
	parts = append(parts, xmlstream.Wrap(
		xmlstream.Token(xml.CharData(b64(b.SignedPreKey.Public))),
		xml.StartElement{
			Name: xml.Name{Local: "spk"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: strconv.FormatUint(uint64(b.SignedPreKey.ID), 10)}},
		},
	))
	parts = append(parts, xmlstream.Wrap(
		xmlstream.Token(xml.CharData(b64(b.SignedPreKey.Signature))),
		xml.StartElement{Name: xml.Name{Local: "spks"}},
	))
	parts = append(parts, xmlstream.Wrap(
		xmlstream.Token(xml.CharData(b64(b.IdentityKey))),
		xml.StartElement{Name: xml.Name{Local: "ik"}},
	))
	var pks []xml.TokenReader
	for _, pk := range b.PreKeys {
		pks = append(pks, xmlstream.Wrap(
			xmlstream.Token(xml.CharData(b64(pk.Public))),
			xml.StartElement{
				Name: xml.Name{Local: "pk"},
				Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: strconv.FormatUint(uint64(pk.ID), 10)}},
			},
		))
	}
	parts = append(parts, xmlstream.Wrap(xmlstream.MultiReader(pks...), xml.StartElement{Name: xml.Name{Local: "prekeys"}}))
	return xmlstream.Wrap(xmlstream.MultiReader(parts...), xml.StartElement{
		Name: xml.Name{Space: NS, Local: "bundle"},
	})
}

// ParseBundle decodes a bundle element.
func ParseBundle(r xml.TokenReader, dev omemo.Device) (omemo.Bundle, error) {
	var raw BundleXML
	if err := xml.NewTokenDecoder(r).Decode(&raw); err != nil {
		return omemo.Bundle{}, err
	}
	spk, err := unb64(raw.SPK.Data)
	if err != nil {
		return omemo.Bundle{}, err
	}
	spks, err := unb64(raw.SPKS)
	if err != nil {
		return omemo.Bundle{}, err
	}
	ik, err := unb64(raw.IK)
	if err != nil {
		return omemo.Bundle{}, err
	}
	b := omemo.Bundle{
		Device:      dev,
		IdentityKey: ik,
		SignedPreKey: omemo.SignedPreKey{
			ID: raw.SPK.ID, Public: spk, Signature: spks,
		},
	}
	for _, pk := range raw.PreKeys.Keys {
		pub, err := unb64(pk.Data)
		if err != nil {
			return omemo.Bundle{}, err
		}
		b.PreKeys = append(b.PreKeys, omemo.PreKey{ID: pk.ID, Public: pub})
	}
	return b, nil
}

// MarshalEncryptedGrouped encodes msg with keys already grouped by bare JID.
func MarshalEncryptedGrouped(sid uint32, keysByJID map[string][]omemo.RecipientKey, payload []byte) (xml.TokenReader, error) {
	var keyGroups []xml.TokenReader
	for jid, keys := range keysByJID {
		var keyEls []xml.TokenReader
		for _, k := range keys {
			data := k.Data
			attrs := []xml.Attr{{Name: xml.Name{Local: "rid"}, Value: strconv.FormatUint(uint64(k.Device), 10)}}
			if k.KeyExchange != nil {
				attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "kex"}, Value: "true"})
				enc, err := EncodeKeyExchange(k.KeyExchange, k.Data)
				if err != nil {
					return nil, err
				}
				data = enc
			}
			keyEls = append(keyEls, xmlstream.Wrap(
				xmlstream.Token(xml.CharData(b64(data))),
				xml.StartElement{Name: xml.Name{Local: "key"}, Attr: attrs},
			))
		}
		keyGroups = append(keyGroups, xmlstream.Wrap(
			xmlstream.MultiReader(keyEls...),
			xml.StartElement{
				Name: xml.Name{Local: "keys"},
				Attr: []xml.Attr{{Name: xml.Name{Local: "jid"}, Value: jid}},
			},
		))
	}
	header := xmlstream.Wrap(xmlstream.MultiReader(keyGroups...), xml.StartElement{
		Name: xml.Name{Local: "header"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "sid"}, Value: strconv.FormatUint(uint64(sid), 10)}},
	})
	var parts []xml.TokenReader
	parts = append(parts, header)
	if payload != nil {
		parts = append(parts, xmlstream.Wrap(
			xmlstream.Token(xml.CharData(b64(payload))),
			xml.StartElement{Name: xml.Name{Local: "payload"}},
		))
	}
	return xmlstream.Wrap(xmlstream.MultiReader(parts...), xml.StartElement{
		Name: xml.Name{Space: NS, Local: "encrypted"},
	}), nil
}

// ParseEncryptedStart decodes an encrypted element given its start tag and decoder.
func ParseEncryptedStart(d *xml.Decoder, start xml.StartElement) (sid uint32, keysByJID map[string][]omemo.RecipientKey, payload []byte, err error) {
	var raw EncryptedXML
	if err = d.DecodeElement(&raw, &start); err != nil {
		return 0, nil, nil, err
	}
	return encryptedFromRaw(raw)
}

// ParseEncrypted decodes an encrypted element from a token reader positioned before or at the start.
func ParseEncrypted(r xml.TokenReader) (sid uint32, keysByJID map[string][]omemo.RecipientKey, payload []byte, err error) {
	d := xml.NewTokenDecoder(r)
	tok, err := d.Token()
	if err != nil {
		return 0, nil, nil, err
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return 0, nil, nil, fmt.Errorf("expected encrypted start")
	}
	return ParseEncryptedStart(d, start)
}

func encryptedFromRaw(raw EncryptedXML) (sid uint32, keysByJID map[string][]omemo.RecipientKey, payload []byte, err error) {
	sid = raw.Header.SID
	keysByJID = make(map[string][]omemo.RecipientKey)
	for _, group := range raw.Header.Keys {
		for _, k := range group.Keys {
			data, err := unb64(k.Data)
			if err != nil {
				return 0, nil, nil, err
			}
			rk := omemo.RecipientKey{Device: omemo.DeviceID(k.RID), Data: data}
			if strings.EqualFold(k.KEX, "true") {
				kx, auth, err := DecodeKeyExchange(data)
				if err != nil {
					return 0, nil, nil, err
				}
				rk.KeyExchange = kx
				rk.Data = auth
			}
			keysByJID[group.JID] = append(keysByJID[group.JID], rk)
		}
	}
	payload, err = unb64(raw.Payload)
	return sid, keysByJID, payload, err
}

// WrapSCE wraps a chat body in an SCE envelope (XEP-0420).
func WrapSCE(body string) []byte {
	esc := xmlEscape(body)
	return []byte(fmt.Sprintf(`<content xmlns="%s"><payload><body xmlns="jabber:client">%s</body></payload></content>`, NSSCE, esc))
}

// UnwrapSCE extracts a body from SCE XML, or returns raw as UTF-8 string.
func UnwrapSCE(data []byte) string {
	s := string(data)
	if !strings.Contains(s, NSSCE) && !strings.Contains(s, "<body") {
		return s
	}
	var content struct {
		Payload struct {
			Body string `xml:"body"`
		} `xml:"payload"`
	}
	if err := xml.Unmarshal(data, &content); err == nil && content.Payload.Body != "" {
		return content.Payload.Body
	}
	// fallback: scrape body text
	if i := strings.Index(s, "<body"); i >= 0 {
		if j := strings.Index(s[i:], ">"); j >= 0 {
			rest := s[i+j+1:]
			if k := strings.Index(rest, "</body>"); k >= 0 {
				return xmlUnescape(rest[:k])
			}
		}
	}
	return s
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

func xmlUnescape(s string) string {
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&amp;", "&")
	return s
}

// EMEElement returns an Explicit Message Encryption hint.
func EMEElement() xml.TokenReader {
	return xmlstream.Wrap(nil, xml.StartElement{
		Name: xml.Name{Space: NSEME, Local: "encryption"},
		Attr: []xml.Attr{
			{Name: xml.Name{Local: "namespace"}, Value: NS},
			{Name: xml.Name{Local: "name"}, Value: "OMEMO"},
		},
	})
}

// FallbackBody is the plaintext hint for non-OMEMO clients.
const FallbackBody = "I sent you an OMEMO encrypted message but your client doesn't seem to support that."
