// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"

	omemo "github.com/jim-ww/omemo-go"
)

// OmemoStore is a SQLite-backed omemo.Store.
type OmemoStore struct {
	db *sql.DB
}

// OpenOmemo opens (or creates) the OMEMO state database in the state directory.
func OpenOmemo() (*OmemoStore, error) {
	if err := EnsureDirs(); err != nil {
		return nil, err
	}
	path, err := CryptoPath("omemo.db")
	if err != nil {
		return nil, err
	}
	if f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600); err == nil {
		f.Close()
		_ = os.Chmod(path, 0o600)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &OmemoStore{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *OmemoStore) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS meta (
  key TEXT PRIMARY KEY,
  value BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS signed_prekeys (
  kind TEXT PRIMARY KEY, -- current | stale
  id INTEGER NOT NULL,
  public BLOB NOT NULL,
  private BLOB NOT NULL,
  signature BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS prekeys (
  id INTEGER PRIMARY KEY,
  public BLOB NOT NULL,
  private BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  jid TEXT NOT NULL,
  device_id INTEGER NOT NULL,
  data BLOB NOT NULL,
  PRIMARY KEY (jid, device_id)
);
CREATE TABLE IF NOT EXISTS trust (
  identity_hex TEXT PRIMARY KEY,
  state INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS devices (
  jid TEXT NOT NULL,
  device_id INTEGER NOT NULL,
  PRIMARY KEY (jid, device_id)
);
CREATE TABLE IF NOT EXISTS remote_identity (
  jid TEXT NOT NULL,
  device_id INTEGER NOT NULL,
  identity BLOB NOT NULL,
  PRIMARY KEY (jid, device_id)
);
CREATE TABLE IF NOT EXISTS contact_flags (
  jid TEXT PRIMARY KEY,
  omemo_required INTEGER NOT NULL DEFAULT 0
);
`)
	return err
}

func (s *OmemoStore) getMeta(key string) ([]byte, error) {
	var v []byte
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return v, err
}

func (s *OmemoStore) setMeta(key string, v []byte) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO meta(key, value) VALUES(?,?)`, key, v)
	return err
}

func (s *OmemoStore) IdentityKeyPair(context.Context) ([]byte, error) {
	return s.getMeta("identity_key")
}

func (s *OmemoStore) SetIdentityKeyPair(_ context.Context, priv []byte) error {
	return s.setMeta("identity_key", priv)
}

func (s *OmemoStore) LocalDevice(context.Context) (omemo.Device, error) {
	jidB, err := s.getMeta("local_jid")
	if err != nil {
		return omemo.Device{}, err
	}
	idB, err := s.getMeta("local_device_id")
	if err != nil {
		return omemo.Device{}, err
	}
	if len(jidB) == 0 || len(idB) == 0 {
		return omemo.Device{}, fmt.Errorf("local device not initialized")
	}
	var id uint32
	fmt.Sscanf(string(idB), "%d", &id)
	return omemo.Device{JID: string(jidB), ID: omemo.DeviceID(id)}, nil
}

func (s *OmemoStore) SetLocalDevice(_ context.Context, dev omemo.Device) error {
	if err := s.setMeta("local_jid", []byte(dev.JID)); err != nil {
		return err
	}
	return s.setMeta("local_device_id", []byte(fmt.Sprintf("%d", uint32(dev.ID))))
}

func (s *OmemoStore) HasIdentity(ctx context.Context) bool {
	k, err := s.IdentityKeyPair(ctx)
	return err == nil && len(k) > 0
}

func (s *OmemoStore) CurrentSignedPreKey(context.Context) (omemo.SignedPreKeyRecord, error) {
	var rec omemo.SignedPreKeyRecord
	err := s.db.QueryRow(
		`SELECT id, public, private, signature FROM signed_prekeys WHERE kind='current'`,
	).Scan(&rec.ID, &rec.Public, &rec.Private, &rec.Signature)
	if err == sql.ErrNoRows {
		return rec, fmt.Errorf("no current signed prekey")
	}
	return rec, err
}

func (s *OmemoStore) StaleSignedPreKey(context.Context) (omemo.SignedPreKeyRecord, bool, error) {
	var rec omemo.SignedPreKeyRecord
	err := s.db.QueryRow(
		`SELECT id, public, private, signature FROM signed_prekeys WHERE kind='stale'`,
	).Scan(&rec.ID, &rec.Public, &rec.Private, &rec.Signature)
	if err == sql.ErrNoRows {
		return omemo.SignedPreKeyRecord{}, false, nil
	}
	if err != nil {
		return omemo.SignedPreKeyRecord{}, false, err
	}
	return rec, true, nil
}

func (s *OmemoStore) RotateSignedPreKey(_ context.Context, next omemo.SignedPreKeyRecord) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var curID uint32
	var pub, priv, sig []byte
	err = tx.QueryRow(`SELECT id, public, private, signature FROM signed_prekeys WHERE kind='current'`).
		Scan(&curID, &pub, &priv, &sig)
	if err == nil {
		_, _ = tx.Exec(`DELETE FROM signed_prekeys WHERE kind='stale'`)
		_, err = tx.Exec(
			`INSERT OR REPLACE INTO signed_prekeys(kind, id, public, private, signature) VALUES('stale',?,?,?,?)`,
			curID, pub, priv, sig,
		)
		if err != nil {
			return err
		}
	} else if err != sql.ErrNoRows {
		return err
	}
	_, err = tx.Exec(
		`INSERT OR REPLACE INTO signed_prekeys(kind, id, public, private, signature) VALUES('current',?,?,?,?)`,
		next.ID, next.Public, next.Private, next.Signature,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *OmemoStore) PreKeyCount(context.Context) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM prekeys`).Scan(&n)
	return n, err
}

func (s *OmemoStore) PreKeys(context.Context) ([]omemo.PreKeyRecord, error) {
	rows, err := s.db.Query(`SELECT id, public, private FROM prekeys`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []omemo.PreKeyRecord
	for rows.Next() {
		var r omemo.PreKeyRecord
		if err := rows.Scan(&r.ID, &r.Public, &r.Private); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *OmemoStore) NextPreKeyID(context.Context) (uint32, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var next uint32
	b, err := func() ([]byte, error) {
		var v []byte
		err := tx.QueryRow(`SELECT value FROM meta WHERE key='next_prekey_id'`).Scan(&v)
		if err == sql.ErrNoRows {
			return []byte("0"), nil
		}
		return v, err
	}()
	if err != nil {
		return 0, err
	}
	fmt.Sscanf(string(b), "%d", &next)
	next++
	_, err = tx.Exec(`INSERT OR REPLACE INTO meta(key, value) VALUES('next_prekey_id', ?)`, []byte(fmt.Sprintf("%d", next)))
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return next, nil
}

func (s *OmemoStore) PutPreKeys(_ context.Context, recs []omemo.PreKeyRecord) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range recs {
		_, err := tx.Exec(`INSERT OR REPLACE INTO prekeys(id, public, private) VALUES(?,?,?)`, r.ID, r.Public, r.Private)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *OmemoStore) ConsumePreKey(_ context.Context, id uint32) (omemo.PreKeyRecord, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return omemo.PreKeyRecord{}, err
	}
	defer tx.Rollback()
	var r omemo.PreKeyRecord
	err = tx.QueryRow(`SELECT id, public, private FROM prekeys WHERE id=?`, id).Scan(&r.ID, &r.Public, &r.Private)
	if err == sql.ErrNoRows {
		return omemo.PreKeyRecord{}, fmt.Errorf("one-time prekey %d not found", id)
	}
	if err != nil {
		return omemo.PreKeyRecord{}, err
	}
	if _, err := tx.Exec(`DELETE FROM prekeys WHERE id=?`, id); err != nil {
		return omemo.PreKeyRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return omemo.PreKeyRecord{}, err
	}
	return r, nil
}

func (s *OmemoStore) Session(_ context.Context, dev omemo.Device) ([]byte, bool, error) {
	var data []byte
	err := s.db.QueryRow(`SELECT data FROM sessions WHERE jid=? AND device_id=?`, dev.JID, uint32(dev.ID)).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	return data, err == nil, err
}

func (s *OmemoStore) PutSession(_ context.Context, dev omemo.Device, data []byte) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO sessions(jid, device_id, data) VALUES(?,?,?)`,
		dev.JID, uint32(dev.ID), data)
	return err
}

func (s *OmemoStore) DeleteSession(_ context.Context, dev omemo.Device) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE jid=? AND device_id=?`, dev.JID, uint32(dev.ID))
	return err
}

func (s *OmemoStore) Trust(_ context.Context, identityKey []byte) (omemo.TrustState, error) {
	var st int
	err := s.db.QueryRow(`SELECT state FROM trust WHERE identity_hex=?`, hex.EncodeToString(identityKey)).Scan(&st)
	if err == sql.ErrNoRows {
		return omemo.TrustUndecided, nil
	}
	return omemo.TrustState(st), err
}

func (s *OmemoStore) SetTrust(_ context.Context, identityKey []byte, state omemo.TrustState) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO trust(identity_hex, state) VALUES(?,?)`,
		hex.EncodeToString(identityKey), int(state))
	return err
}

func (s *OmemoStore) Devices(_ context.Context, jid string) ([]omemo.DeviceID, error) {
	rows, err := s.db.Query(`SELECT device_id FROM devices WHERE jid=?`, jid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []omemo.DeviceID
	for rows.Next() {
		var id uint32
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, omemo.DeviceID(id))
	}
	return out, rows.Err()
}

func (s *OmemoStore) SetDevices(_ context.Context, jid string, devices []omemo.DeviceID) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM devices WHERE jid=?`, jid); err != nil {
		return err
	}
	for _, id := range devices {
		if _, err := tx.Exec(`INSERT INTO devices(jid, device_id) VALUES(?,?)`, jid, uint32(id)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *OmemoStore) RemoteIdentityKey(_ context.Context, dev omemo.Device) ([]byte, bool, error) {
	var key []byte
	err := s.db.QueryRow(`SELECT identity FROM remote_identity WHERE jid=? AND device_id=?`,
		dev.JID, uint32(dev.ID)).Scan(&key)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	return key, err == nil, err
}

func (s *OmemoStore) PutRemoteIdentityKey(_ context.Context, dev omemo.Device, key []byte) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO remote_identity(jid, device_id, identity) VALUES(?,?,?)`,
		dev.JID, uint32(dev.ID), key)
	return err
}

// OMEMORequired reports whether plaintext is refused for jid.
func (s *OmemoStore) OMEMORequired(jid string) bool {
	var v int
	err := s.db.QueryRow(`SELECT omemo_required FROM contact_flags WHERE jid=?`, jid).Scan(&v)
	return err == nil && v == 1
}

// SetOMEMORequired sets the per-contact OMEMO-required flag.
func (s *OmemoStore) SetOMEMORequired(jid string, required bool) error {
	v := 0
	if required {
		v = 1
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO contact_flags(jid, omemo_required) VALUES(?,?)`, jid, v)
	return err
}

// WipeIdentity clears local crypto state so InitIdentity can run again.
func (s *OmemoStore) WipeIdentity() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM meta`,
		`DELETE FROM signed_prekeys`,
		`DELETE FROM prekeys`,
		`DELETE FROM sessions`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Close closes the database.
func (s *OmemoStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Fingerprint formats an identity public key as spaced hex.
func Fingerprint(identityKey []byte) string {
	h := hex.EncodeToString(identityKey)
	var b []byte
	for i := 0; i < len(h); i += 8 {
		end := i + 8
		if end > len(h) {
			end = len(h)
		}
		if len(b) > 0 {
			b = append(b, ' ')
		}
		b = append(b, h[i:end]...)
	}
	return string(b)
}

var _ omemo.Store = (*OmemoStore)(nil)
