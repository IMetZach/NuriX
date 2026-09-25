package omemo

import (
	"bytes"
	"testing"

	omemo "github.com/jim-ww/omemo-go"
)

func TestKeyExchangeRoundTrip(t *testing.T) {
	kx := &omemo.KeyExchange{
		IdentityKey:    bytes.Repeat([]byte{1}, 32),
		EphemeralKey:   bytes.Repeat([]byte{2}, 32),
		SignedPreKeyID: 7,
		PreKeyID:       42,
	}
	auth := []byte("authenticated-message-bytes")
	enc, err := EncodeKeyExchange(kx, auth)
	if err != nil {
		t.Fatal(err)
	}
	got, authOut, err := DecodeKeyExchange(enc)
	if err != nil {
		t.Fatal(err)
	}
	if got.PreKeyID != 42 || got.SignedPreKeyID != 7 {
		t.Fatalf("ids: %+v", got)
	}
	if !bytes.Equal(got.IdentityKey, kx.IdentityKey) || !bytes.Equal(got.EphemeralKey, kx.EphemeralKey) {
		t.Fatalf("keys mismatch")
	}
	if !bytes.Equal(authOut, auth) {
		t.Fatalf("auth mismatch")
	}
}

func TestSCERoundTrip(t *testing.T) {
	raw := WrapSCE(`hello <world> & "x"`)
	got := UnwrapSCE(raw)
	if got != `hello <world> & "x"` {
		t.Fatalf("got %q", got)
	}
}
