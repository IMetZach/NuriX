// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

func TestIsMeAndURL(t *testing.T) {
	if !isMeCommand("/me waves") {
		t.Fatal("expected /me")
	}
	if isMeCommand("/meme") {
		t.Fatal("not /me")
	}
	if !isHTTPURL("https://example.com/a") {
		t.Fatal("url")
	}
	if isHTTPURL("ftp://x") {
		t.Fatal("not http")
	}
}

func parseRaw(t *testing.T, raw string) parsedMessage {
	t.Helper()
	toks, err := readTokens(xml.NewDecoder(strings.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseMessageTokens(toks)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// feed runs one raw stanza through handleMessage and returns the first
// event it emits.
func feed(t *testing.T, c *Client, raw string) Event {
	t.Helper()
	c.handleMessage(parseRaw(t, raw))
	select {
	case ev := <-c.Events():
		return ev
	case <-time.After(time.Second):
		t.Fatal("no event")
		return Event{}
	}
}

func TestParseWholeMessage(t *testing.T) {
	p := parseRaw(t, `<message xmlns="jabber:client" id="m1" from="room@muc.example/ann" type="groupchat">
		<body>&gt; bob: hi
yes</body>
		<origin-id xmlns="urn:xmpp:sid:0" id="o1"/>
		<stanza-id xmlns="urn:xmpp:sid:0" id="s1" by="room@muc.example"/>
		<reply xmlns="urn:xmpp:reply:0" to="room@muc.example/bob" id="s0"/>
		<fallback xmlns="urn:xmpp:fallback:0" for="urn:xmpp:reply:0"><body start="0" end="10"/></fallback>
		<occupant-id xmlns="urn:xmpp:occupant-id:0" id="occ1"/>
		<x xmlns="jabber:x:oob"><url>https://example.com/f.png</url></x>
	</message>`)
	if !p.HasBody || p.OriginID != "o1" || p.stanzaIDBy("room@muc.example") != "s1" || p.ReplyID != "s0" || p.OccupantID != "occ1" || p.OOBURL != "https://example.com/f.png" {
		t.Fatalf("parsed = %+v", p)
	}
	if got := stripFallback(p.Body, p.Fallbacks, nsReply); got != "yes" {
		t.Fatalf("stripped = %q", got)
	}
}

func TestParseCarbonAndArchive(t *testing.T) {
	p := parseRaw(t, `<message xmlns="jabber:client" from="me@example.com" to="me@example.com/a">
		<sent xmlns="urn:xmpp:carbons:2"><forwarded xmlns="urn:xmpp:forward:0">
			<message xmlns="jabber:client" id="x" from="me@example.com/b" to="bob@example.com" type="chat"><body>hey</body></message>
		</forwarded></sent></message>`)
	if p.Carbon == nil || !p.CarbonSent || p.Carbon.Body != "hey" {
		t.Fatalf("carbon = %+v", p.Carbon)
	}
	a := parseRaw(t, `<message xmlns="jabber:client" from="me@example.com">
		<result xmlns="urn:xmpp:mam:2" queryid="q" id="arch1"><forwarded xmlns="urn:xmpp:forward:0">
			<delay xmlns="urn:xmpp:delay" stamp="2026-11-27T10:00:00Z"/>
			<message xmlns="jabber:client" id="y" from="bob@example.com/p" to="me@example.com" type="chat"><body>old</body></message>
		</forwarded></result></message>`)
	if a.ResultID != "arch1" || a.Forwarded == nil || a.Forwarded.Body != "old" || a.Forwarded.Delay.IsZero() {
		t.Fatalf("archive = %+v", a)
	}
}

func TestCarbonFromStrangerIgnored(t *testing.T) {
	c := New(nil)
	c.self.Store("me@example.com")
	c.handleMessage(parseRaw(t, `<message xmlns="jabber:client" from="evil@example.com" to="me@example.com/a">
		<received xmlns="urn:xmpp:carbons:2"><forwarded xmlns="urn:xmpp:forward:0">
			<message xmlns="jabber:client" id="x" from="bob@example.com/b" to="me@example.com" type="chat"><body>spoof</body></message>
		</forwarded></received></message>`))
	select {
	case ev := <-c.Events():
		t.Fatalf("unexpected event %+v", ev)
	default:
	}
}

func TestReactionAndRetractEvents(t *testing.T) {
	c := New(nil)
	c.self.Store("me@example.com")
	ev := feed(t, c, `<message xmlns="jabber:client" from="bob@example.com/p" to="me@example.com" type="chat" id="r1">
		<reactions xmlns="urn:xmpp:reactions:0" id="m9"><reaction>👍</reaction><reaction>🎉</reaction></reactions></message>`)
	if ev.Type != EventReaction || ev.Chat.Target != "m9" || len(ev.Chat.Reactions) != 2 || ev.Chat.ConvJID != "bob@example.com" {
		t.Fatalf("reaction = %+v", ev)
	}
	ev = feed(t, c, `<message xmlns="jabber:client" from="bob@example.com/p" to="me@example.com" type="chat" id="r2">
		<retract xmlns="urn:xmpp:message-retract:1" id="m9"/><body>fallback</body></message>`)
	if ev.Type != EventRetract || ev.Chat.Target != "m9" {
		t.Fatalf("retract = %+v", ev)
	}
}
