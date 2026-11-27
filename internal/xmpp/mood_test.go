package xmppclient

import (
	"encoding/xml"
	"strings"
	"testing"
)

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
