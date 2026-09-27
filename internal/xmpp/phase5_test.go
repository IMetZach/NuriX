package xmppclient

import (
	"encoding/xml"
	"strings"
	"testing"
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

func TestFormatLastActivity(t *testing.T) {
	cases := []struct {
		sec  int
		want string
	}{
		{30, "30s"},
		{120, "2m"},
		{7200, "2h"},
		{90000, "1d"},
	}
	for _, tc := range cases {
		got := FormatLastActivity(LastActivityResult{Seconds: tc.sec})
		if got != tc.want {
			t.Fatalf("sec=%d got %q want %q", tc.sec, got, tc.want)
		}
	}
	got := FormatLastActivity(LastActivityResult{Seconds: 60, Status: "away"})
	if !strings.Contains(got, "away") || !strings.HasPrefix(got, "1m") {
		t.Fatalf("unexpected: %q", got)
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
