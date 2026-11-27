package xmppclient

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"mellium.im/xmlstream"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"
)

const nsLastActivity = "jabber:iq:last"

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
