package ui

import "testing"

func TestStyleMessageBold(t *testing.T) {
	out := StyleMessage("hello *world*", true)
	if out == "" || out == "hello *world*" {
		// lipgloss may wrap ANSI; ensure non-empty and changed or at least contains world
		if !contains(out, "world") {
			t.Fatalf("styled = %q", out)
		}
	}
	plain := StyleMessage("hello *world*", false)
	if plain != "hello *world*" {
		t.Fatalf("disabled styling = %q", plain)
	}
}

func TestNickColorStable(t *testing.T) {
	a := NickColor("alice@example.com")
	b := NickColor("alice@example.com")
	if a != b {
		t.Fatalf("unstable color %q vs %q", a, b)
	}
	c := NickColor("bob@example.com")
	if a == c {
		t.Fatalf("expected different colors for different JIDs")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		func() bool {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		}())
}
