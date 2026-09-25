package ox

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"gitlab.com/nurinet/nurix/internal/config"
	"gitlab.com/nurinet/nurix/internal/storage"
)

const (
	NS           = "urn:xmpp:openpgp:0"
	NSPublicKeys = "urn:xmpp:openpgp:0:public-keys"
	NSEME        = "urn:xmpp:eme:0"
)

// Store holds the local OX secret key and cached peer public keys.
type Store struct {
	dir string
	ent *openpgp.Entity
}

// OpenStore loads or creates OX keys under XDG cache.
func OpenStore(accountJID string) (*Store, error) {
	if err := storage.EnsureDirs(); err != nil {
		return nil, err
	}
	dir := filepath.Join(config.AppCacheDir(), "ox")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	privPath := filepath.Join(dir, safeName(accountJID)+".priv.asc")
	if _, err := os.Stat(privPath); err == nil {
		f, err := os.Open(privPath)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		block, err := armor.Decode(f)
		if err != nil {
			return nil, err
		}
		ents, err := openpgp.ReadKeyRing(block.Body)
		if err != nil || len(ents) == 0 {
			return nil, fmt.Errorf("read ox key: %w", err)
		}
		s.ent = ents[0]
		return s, nil
	}
	ent, err := openpgp.NewEntity(accountJID, "nurix", accountJID, &packet.Config{
		DefaultCipher: packet.CipherAES256,
	})
	if err != nil {
		return nil, err
	}
	s.ent = ent
	if err := s.savePrivate(privPath); err != nil {
		return nil, err
	}
	pubPath := filepath.Join(dir, safeName(accountJID)+".pub.asc")
	if err := s.savePublic(pubPath); err != nil {
		return nil, err
	}
	return s, nil
}

func safeName(jid string) string {
	return strings.Map(func(r rune) rune {
		if r == '@' || r == '.' || r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, jid)
}

func (s *Store) savePrivate(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := armor.Encode(f, openpgp.PrivateKeyType, nil)
	if err != nil {
		return err
	}
	if err := s.ent.SerializePrivate(w, nil); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func (s *Store) savePublic(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := armor.Encode(f, openpgp.PublicKeyType, nil)
	if err != nil {
		return err
	}
	if err := s.ent.Serialize(w); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

// Fingerprint returns the uppercase hex V4 fingerprint.
func (s *Store) Fingerprint() string {
	if s == nil || s.ent == nil || s.ent.PrimaryKey == nil {
		return ""
	}
	return strings.ToUpper(hex.EncodeToString(s.ent.PrimaryKey.Fingerprint))
}

// PublicKeyBytes returns the raw (non-armored) public key packet bytes.
func (s *Store) PublicKeyBytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := s.ent.Serialize(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Entity returns the local OpenPGP entity.
func (s *Store) Entity() *openpgp.Entity { return s.ent }

// SavePeerPublic caches a peer public key by bare JID.
func (s *Store) SavePeerPublic(bare string, raw []byte) error {
	path := filepath.Join(s.dir, "peers")
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(path, safeName(bare)+".pub"), raw, 0o600)
}

// LoadPeerPublic loads a cached peer public key.
func (s *Store) LoadPeerPublic(bare string) (*openpgp.Entity, error) {
	path := filepath.Join(s.dir, "peers", safeName(bare)+".pub")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ents, err := openpgp.ReadKeyRing(bytes.NewReader(b))
	if err != nil || len(ents) == 0 {
		return nil, fmt.Errorf("parse peer key: %w", err)
	}
	return ents[0], nil
}

// PreferOXPath returns path for per-contact OX preference flag.
func (s *Store) SetPreferOX(bare string, prefer bool) error {
	path := filepath.Join(s.dir, "prefer")
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	p := filepath.Join(path, safeName(bare))
	if !prefer {
		_ = os.Remove(p)
		return nil
	}
	return os.WriteFile(p, []byte("1"), 0o600)
}

// PreferOX reports whether OX is preferred for bare.
func (s *Store) PreferOX(bare string) bool {
	_, err := os.Stat(filepath.Join(s.dir, "prefer", safeName(bare)))
	return err == nil
}

// EncryptMessage produces base64 OpenPGP ciphertext for a signcrypt content element.
func EncryptMessage(self *openpgp.Entity, to []*openpgp.Entity, toJID, body string) (string, error) {
	content := buildSigncrypt(toJID, body)
	var out bytes.Buffer
	w, err := openpgp.Encrypt(&out, to, self, &openpgp.FileHints{IsBinary: false}, nil)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(w, content); err != nil {
		_ = w.Close()
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

// DecryptMessage decrypts a base64 OpenPGP message and extracts the body.
func DecryptMessage(self *openpgp.Entity, peers openpgp.EntityList, b64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", err
	}
	ring := append(openpgp.EntityList{self}, peers...)
	md, err := openpgp.ReadMessage(bytes.NewReader(raw), ring, nil, nil)
	if err != nil {
		return "", err
	}
	plain, err := io.ReadAll(md.UnverifiedBody)
	if err != nil {
		return "", err
	}
	return extractBody(string(plain)), nil
}

func buildSigncrypt(toJID, body string) string {
	esc := xmlEscape(body)
	ts := time.Now().UTC().Format(time.RFC3339)
	rpad := hex.EncodeToString([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))[:16]
	return fmt.Sprintf(
		`<signcrypt xmlns="%s"><to jid="%s"/><time stamp="%s"/><rpad>%s</rpad><payload><body xmlns="jabber:client">%s</body></payload></signcrypt>`,
		NS, xmlEscape(toJID), ts, rpad, esc,
	)
}

func extractBody(content string) string {
	const marker = "<body"
	i := strings.Index(content, marker)
	if i < 0 {
		return strings.TrimSpace(content)
	}
	rest := content[i:]
	j := strings.Index(rest, ">")
	if j < 0 {
		return strings.TrimSpace(content)
	}
	rest = rest[j+1:]
	k := strings.Index(rest, "</body>")
	if k < 0 {
		return strings.TrimSpace(content)
	}
	return xmlUnescape(rest[:k])
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

func xmlUnescape(s string) string {
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&amp;", "&")
	return s
}

// FallbackBody is the cleartext hint for non-OX clients.
const FallbackBody = "This message is encrypted using OpenPGP."
