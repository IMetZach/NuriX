package xmppclient

import "testing"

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
