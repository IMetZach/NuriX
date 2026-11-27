package xmppclient

import (
	"encoding/xml"
	"testing"

	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/muc"
	"mellium.im/xmpp/stanza"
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

func TestChatFromMUCUsesResourceNick(t *testing.T) {
	c := New(nil)
	from, err := jid.Parse("chat@conference.example/alice")
	if err != nil {
		t.Fatal(err)
	}
	msg := stanza.Message{ID: "1", From: from, Type: stanza.GroupChatMessage}
	cm := c.chatFrom(msg, parsedPayload{Body: "hi"}, false)
	if cm.Nick != "alice" {
		t.Fatalf("nick=%q", cm.Nick)
	}
	if cm.OccupantID != "" {
		// no oid tracked
	}
	if !cm.IsMUC {
		t.Fatal("expected muc")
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
