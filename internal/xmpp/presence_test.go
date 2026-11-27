package xmppclient

import "testing"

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
