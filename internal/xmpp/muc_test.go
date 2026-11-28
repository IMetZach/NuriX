package xmppclient

import (
	"encoding/xml"
	"strings"
	"testing"

	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/muc"
)

func TestParseOccupantID(t *testing.T) {
	start := xml.StartElement{
		Name: xml.Name{Space: nsOccupantID, Local: "occupant-id"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: "abc123"}},
	}
	if got := parseOccupantID(start); got != "abc123" {
		t.Fatalf("got %q", got)
	}
	if parseOccupantID(xml.StartElement{Name: xml.Name{Local: "occupant-id"}}) != "" {
		t.Fatal("wrong ns should be empty")
	}
}

func TestTrackOccupantIDNickChange(t *testing.T) {
	c := New(nil)
	c.trackOccupantID("room@muc.example", "alice", "oid-1")
	if c.occupantIDForNick("room@muc.example", "alice") != "oid-1" {
		t.Fatal("missing mapping")
	}
	c.trackOccupantID("room@muc.example", "alice2", "oid-1")
	if c.occupantIDForNick("room@muc.example", "alice2") != "oid-1" {
		t.Fatal("nick change not tracked")
	}
	if c.occupantIDForNick("room@muc.example", "alice") != "" {
		t.Fatal("old nick should be cleared")
	}
}

func TestRosterSnapshotNoDuplicateRooms(t *testing.T) {
	c := New(nil)
	room := "chat@conference.example"
	c.mu.Lock()
	c.rooms[room] = &muc.Channel{}
	c.roomMeta[room] = &roomInfo{Name: room, Nick: "me"}
	// Simulate legacy bug: room also present in roster map.
	c.roster[room] = &RosterItem{JID: room, Name: room, IsRoom: true}
	c.roster["alice@example.com"] = &RosterItem{JID: "alice@example.com", Name: "Alice"}
	snap := c.rosterSnapshotLocked()
	c.mu.Unlock()

	rooms := 0
	for _, item := range snap {
		if item.JID == room {
			rooms++
			if !item.IsRoom {
				t.Fatal("room entry should be IsRoom")
			}
		}
	}
	if rooms != 1 {
		t.Fatalf("expected 1 room entry, got %d (snap=%v)", rooms, snap)
	}
	if len(snap) != 2 {
		t.Fatalf("expected contact+room, got %d", len(snap))
	}
}

func TestMucDisplayNickPrefersResource(t *testing.T) {
	c := New(nil)
	room := "chat@conference.example"
	got := c.mucDisplayNick(room, "alice", "abcdef0123456789abcdef0123456789", false)
	if got != "alice" {
		t.Fatalf("got %q", got)
	}
}

func TestMucDisplayNickRejectsOccupantIDAsNick(t *testing.T) {
	c := New(nil)
	room := "chat@conference.example"
	oid := "e0f4a1b2c3d4e5f60718293a4b5c6d7e8f901234"
	c.trackOccupantID(room, "bob", oid)
	got := c.mucDisplayNick(room, oid, oid, false)
	if got != "bob" {
		t.Fatalf("expected bob via oid map, got %q", got)
	}
	got = c.mucDisplayNick(room, oid, "", false)
	if got != "?" {
		t.Fatalf("opaque resource without mapping should be ?, got %q", got)
	}
}

func TestMucDisplayNickOutboundUsesRoomNick(t *testing.T) {
	c := New(nil)
	room := "chat@conference.example"
	c.mu.Lock()
	c.roomMeta[room] = &roomInfo{Nick: "mynick"}
	c.mu.Unlock()
	got := c.mucDisplayNick(room, "", "", true)
	if got != "mynick" {
		t.Fatalf("got %q", got)
	}
}

func TestGroupchatUsesResourceNick(t *testing.T) {
	c := New(nil)
	ev := feed(t, c, `<message xmlns="jabber:client" id="1" from="chat@conference.example/alice" type="groupchat"><body>hi</body></message>`)
	if ev.Type != EventMessage || ev.Chat.Nick != "alice" || !ev.Chat.IsMUC || ev.Chat.ConvJID != "chat@conference.example" {
		t.Fatalf("event = %+v", ev)
	}
}

func TestRoomOccupantsListsAnonymous(t *testing.T) {
	c := New(nil)
	room := "chat@conference.example"
	c.trackOccupant(room, "alice", "")
	c.trackOccupantID(room, "alice", "oid-alice-0123456789abcdef01")
	c.trackOccupant(room, "bob", "bob@example.com")
	list := c.RoomOccupants(room)
	if len(list) != 2 {
		t.Fatalf("got %d", len(list))
	}
	if list[0].Nick != "alice" || list[1].Nick != "bob" {
		t.Fatalf("order/names: %+v", list)
	}
	if list[1].RealJID != "bob@example.com" {
		t.Fatalf("real jid: %+v", list[1])
	}
}

func TestLooksLikeOccupantID(t *testing.T) {
	if looksLikeOccupantID("alice") {
		t.Fatal("alice")
	}
	if !looksLikeOccupantID("e0f4a1b2c3d4e5f60718293a4b5c6d7e8f901234") {
		t.Fatal("hex oid")
	}
}

func presence(t *testing.T, raw string) parsedPresence {
	t.Helper()
	toks, err := readTokens(xml.NewDecoder(strings.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	pp, err := parsePresenceTokens(toks)
	if err != nil {
		t.Fatal(err)
	}
	return pp
}

func TestOccupantPresenceTracksRoleAndRealJID(t *testing.T) {
	c := New(nil)
	room := "room@muc.example"
	c.roomMeta[room] = &roomInfo{Nick: "me"}
	go func() {
		for range c.Events() {
		}
	}()
	c.handlePresence(presence(t, `<presence xmlns="jabber:client" from="room@muc.example/me"><x xmlns="http://jabber.org/protocol/muc#user"><item affiliation="owner" role="moderator" jid="me@example.com/x"/><status code="110"/></x></presence>`))
	c.handlePresence(presence(t, `<presence xmlns="jabber:client" from="room@muc.example/ann"><x xmlns="http://jabber.org/protocol/muc#user"><item affiliation="none" role="participant" jid="ann@example.com/y"/></x><occupant-id xmlns="urn:xmpp:occupant-id:0" id="occ-ann"/></presence>`))
	if role, aff := c.RoomRole(room); role != "moderator" || aff != "owner" {
		t.Fatalf("own role = %q %q", role, aff)
	}
	if got := c.SharedRooms("ann@example.com"); len(got) != 0 {
		t.Fatalf("shared before joined = %v", got)
	}
	c.rooms[room] = nil
	if got := c.SharedRooms("ann@example.com"); len(got) != 1 || got[0] != room {
		t.Fatalf("shared = %v", got)
	}
	if c.roster[room] != nil {
		t.Fatal("a room occupant became a roster contact")
	}
	c.handlePresence(presence(t, `<presence xmlns="jabber:client" type="unavailable" from="room@muc.example/ann"><x xmlns="http://jabber.org/protocol/muc#user"><item role="none"/></x></presence>`))
	for _, o := range c.RoomOccupants(room) {
		if o.Nick == "ann" {
			t.Fatal("ann still listed after leaving")
		}
	}
}

func TestContactPresenceKeepsShow(t *testing.T) {
	c := New(nil)
	c.roster["ann@example.com"] = &RosterItem{JID: "ann@example.com"}
	go func() {
		for range c.Events() {
		}
	}()
	c.handlePresence(presence(t, `<presence xmlns="jabber:client" from="ann@example.com/p"><show>away</show><status>lunch</status><c xmlns="http://jabber.org/protocol/caps" hash="sha-1" node="n" ver="v"/></presence>`))
	if it := c.roster["ann@example.com"]; it.Presence != "away" || it.Status != "lunch" {
		t.Fatalf("roster = %+v", it)
	}
}

func TestRoomJIDFor(t *testing.T) {
	c := New(nil)
	if _, err := c.RoomJIDFor("Planning"); err == nil {
		t.Fatal("expected an error without a MUC service")
	}
	c.mucService = jid.MustParse("conference.example.com")
	if got, _ := c.RoomJIDFor("Team Planning!"); got != "team-planning@conference.example.com" {
		t.Fatalf("room = %q", got)
	}
	if got, _ := c.RoomJIDFor("x@muc.other"); got != "x@muc.other" {
		t.Fatalf("explicit = %q", got)
	}
}
