package xmppclient

import (
	"strings"
	"testing"
)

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
