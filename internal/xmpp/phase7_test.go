package xmppclient

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestNormalizePresenceShow(t *testing.T) {
	cases := []struct {
		in, want string
		err      bool
	}{
		{"", "", false},
		{"online", "", false},
		{"available", "", false},
		{"away", "away", false},
		{"DND", "dnd", false},
		{"busy", "dnd", false},
		{"xa", "xa", false},
		{"nope", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizePresenceShow(tc.in)
		if tc.err {
			if err == nil {
				t.Fatalf("%q: expected error", tc.in)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %q err=%v want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestPresenceLabel(t *testing.T) {
	if PresenceLabel("") != "online" {
		t.Fatal("available")
	}
	if PresenceLabel("dnd") != "dnd" {
		t.Fatal("dnd")
	}
}

func TestValidMood(t *testing.T) {
	if !validMood("happy") || !validMood("sad") {
		t.Fatal("expected common moods")
	}
	if validMood("not-a-mood") {
		t.Fatal("invalid")
	}
}

func TestParseMoodElement(t *testing.T) {
	raw := `<mood xmlns="http://jabber.org/protocol/mood"><happy/><text>Yay</text></mood>`
	mood, text, err := parseMoodElement(xml.NewDecoder(strings.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if mood != "happy" || text != "Yay" {
		t.Fatalf("got %q %q", mood, text)
	}
}
