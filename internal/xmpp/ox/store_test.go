package ox

import (
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	alice, err := OpenStore("alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := OpenStore("bob@example.com")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := bob.PublicKeyBytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := alice.SavePeerPublic("bob@example.com", raw); err != nil {
		t.Fatal(err)
	}
	peer, err := alice.LoadPeerPublic("bob@example.com")
	if err != nil {
		t.Fatal(err)
	}
	b64, err := EncryptMessage(alice.Entity(), []*openpgp.Entity{peer}, "bob@example.com", "hello ox")
	if err != nil {
		t.Fatal(err)
	}
	alicePub, err := alice.PublicKeyBytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := bob.SavePeerPublic("alice@example.com", alicePub); err != nil {
		t.Fatal(err)
	}
	fromAlice, err := bob.LoadPeerPublic("alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := DecryptMessage(bob.Entity(), openpgp.EntityList{fromAlice}, b64)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "hello ox" {
		t.Fatalf("got %q", plain)
	}
}
