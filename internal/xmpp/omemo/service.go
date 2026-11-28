package omemo

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"log/slog"

	omemo "github.com/jim-ww/omemo-go"
	"mellium.im/xmpp"

	"github.com/IMetZach/NuriX/internal/storage"
)

// Service wraps omemo-go Manager with mellium PEP transport and SQLite store.
type Service struct {
	log   *slog.Logger
	store *storage.OmemoStore
	mgr   *omemo.Manager
	trans Transport
}

// NewService creates an OMEMO service (not yet initialized against an account).
func NewService(log *slog.Logger, store *storage.OmemoStore, sessionFn func() *xmpp.Session) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		log:   log,
		store: store,
		trans: Transport{Session: sessionFn},
	}
}

// Enabled reports whether the manager is ready.
func (s *Service) Enabled() bool {
	return s != nil && s.mgr != nil
}

// Store returns the underlying OMEMO store.
func (s *Service) Store() *storage.OmemoStore { return s.store }

// Manager returns the omemo-go manager (may be nil).
func (s *Service) Manager() *omemo.Manager { return s.mgr }

// Init loads or creates identity for bareJID and publishes device list + bundle.
func (s *Service) Init(ctx context.Context, bareJID string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("omemo store unavailable")
	}
	if !s.store.HasIdentity(ctx) {
		id, err := randomDeviceID()
		if err != nil {
			return err
		}
		if err := omemo.InitIdentity(ctx, s.store, bareJID, omemo.DeviceID(id), omemo.ProtocolV2); err != nil {
			return fmt.Errorf("init identity: %w", err)
		}
		s.log.Info("omemo identity created", "device", id)
	} else {
		dev, err := s.store.LocalDevice(ctx)
		if err != nil {
			return err
		}
		if dev.JID != bareJID {
			s.log.Warn("omemo identity jid mismatch", "stored", dev.JID, "account", bareJID)
		}
	}

	mgr, err := omemo.NewManager(ctx, s.store, s.trans, omemo.ProtocolV2,
		omemo.WithTrustResolver(func(context.Context, omemo.Device, []byte) error {
			// TOFU: accept undecided identities on first use.
			return nil
		}),
	)
	if err != nil {
		return err
	}
	s.mgr = mgr

	if need, err := mgr.NeedsMorePreKeys(ctx); err == nil && need {
		_ = mgr.GenerateOneTimePreKeys(ctx, omemo.DefaultPreKeyCount)
	}

	if err := s.publishOwnDevices(ctx); err != nil {
		s.log.Warn("omemo publish devices", "err", err)
	}
	if err := mgr.PublishBundle(ctx); err != nil {
		s.log.Warn("omemo publish bundle", "err", err)
		return err
	}
	s.log.Info("omemo ready", "device", mgr.LocalDevice().ID)
	return nil
}

func (s *Service) publishOwnDevices(ctx context.Context) error {
	dev := s.mgr.LocalDevice()
	list, err := s.trans.FetchDeviceList(ctx, dev.JID)
	if err != nil {
		list = omemo.DeviceList{JID: dev.JID}
	}
	seen := false
	for _, id := range list.Devices {
		if id == dev.ID {
			seen = true
			break
		}
	}
	if !seen {
		list.Devices = append(list.Devices, dev.ID)
	}
	list.JID = dev.JID
	_ = s.store.SetDevices(ctx, dev.JID, list.Devices)
	return s.trans.PublishDeviceList(ctx, list)
}

// Encrypt produces wire-ready grouped keys + payload ciphertext for a 1:1 body.
func (s *Service) Encrypt(ctx context.Context, peerBare, body string) (sid uint32, keysByJID map[string][]omemo.RecipientKey, payload []byte, deviceErrs []omemo.DeviceError, err error) {
	return s.EncryptTo(ctx, []string{peerBare}, body)
}

// EncryptTo encrypts plaintext for every device of the given bare JIDs (OMEMO MUC fan-out).
func (s *Service) EncryptTo(ctx context.Context, peers []string, body string) (sid uint32, keysByJID map[string][]omemo.RecipientKey, payload []byte, deviceErrs []omemo.DeviceError, err error) {
	if !s.Enabled() {
		return 0, nil, nil, nil, fmt.Errorf("omemo not enabled")
	}
	if len(peers) == 0 {
		return 0, nil, nil, nil, fmt.Errorf("no recipients")
	}
	devToJID := map[omemo.DeviceID]string{}
	var allIDs []omemo.DeviceID
	seen := map[omemo.DeviceID]bool{}
	for _, p := range peers {
		_ = s.mgr.SyncDevices(ctx, p)
		ids, err := s.store.Devices(ctx, p)
		if err != nil {
			continue
		}
		for _, id := range ids {
			devToJID[id] = p
			if !seen[id] {
				seen[id] = true
				allIDs = append(allIDs, id)
			}
		}
	}
	if len(allIDs) == 0 {
		return 0, nil, nil, nil, fmt.Errorf("no OMEMO devices for occupants")
	}
	primary := peers[0]
	orig, _ := s.store.Devices(ctx, primary)
	_ = s.store.SetDevices(ctx, primary, allIDs)
	defer func() { _ = s.store.SetDevices(ctx, primary, orig) }()

	plain := WrapSCE(body)
	msg, deviceErrs, err := s.mgr.EncryptMessage(ctx, primary, plain)
	if err != nil {
		return 0, nil, nil, deviceErrs, err
	}
	own := s.mgr.LocalDevice().JID
	keysByJID = make(map[string][]omemo.RecipientKey)
	for _, k := range msg.Keys {
		jid := devToJID[k.Device]
		if jid == "" {
			jid = own
		}
		keysByJID[jid] = append(keysByJID[jid], k)
	}
	return uint32(msg.Sender.ID), keysByJID, msg.Payload, deviceErrs, nil
}

func (s *Service) groupKeys(ctx context.Context, peerBare string, keys []omemo.RecipientKey) map[string][]omemo.RecipientKey {
	own := s.mgr.LocalDevice().JID
	peerSet := map[omemo.DeviceID]bool{}
	if ids, err := s.store.Devices(ctx, peerBare); err == nil {
		for _, id := range ids {
			peerSet[id] = true
		}
	}
	out := make(map[string][]omemo.RecipientKey)
	for _, k := range keys {
		jid := own
		if peerSet[k.Device] || peerBare == own {
			jid = peerBare
		}
		out[jid] = append(out[jid], k)
	}
	return out
}

// Decrypt decrypts an incoming OMEMO message for our device.
func (s *Service) Decrypt(ctx context.Context, senderBare string, sid uint32, keysByJID map[string][]omemo.RecipientKey, payload []byte) (string, error) {
	if !s.Enabled() {
		return "", fmt.Errorf("omemo not enabled")
	}
	own := s.mgr.LocalDevice().JID
	var keys []omemo.RecipientKey
	if k, ok := keysByJID[own]; ok {
		keys = k
	} else {
		// Some clients omit jid or use full JID — gather all keys.
		for _, k := range keysByJID {
			keys = append(keys, k...)
		}
	}
	msg := &omemo.EncryptedMessage{
		Sender:  omemo.Device{JID: senderBare, ID: omemo.DeviceID(sid)},
		Keys:    keys,
		Payload: payload,
	}
	plain, err := s.mgr.DecryptMessage(ctx, msg)
	if err != nil {
		return "", err
	}
	if plain == nil {
		return "", nil // key-transport
	}
	return UnwrapSCE(plain), nil
}

// LocalFingerprint returns the local identity fingerprint.
func (s *Service) LocalFingerprint(ctx context.Context) (string, error) {
	if !s.Enabled() {
		return "", fmt.Errorf("omemo not enabled")
	}
	b, err := s.mgr.Bundle(ctx)
	if err != nil {
		return "", err
	}
	return storage.Fingerprint(b.IdentityKey), nil
}

// ContactFingerprint returns a remote device fingerprint if known.
func (s *Service) ContactFingerprint(ctx context.Context, bare string, deviceID uint32) (string, error) {
	key, ok, err := s.store.RemoteIdentityKey(ctx, omemo.Device{JID: bare, ID: omemo.DeviceID(deviceID)})
	if err != nil {
		return "", err
	}
	if !ok {
		// Try syncing devices + fetching first bundle.
		_ = s.mgr.SyncDevices(ctx, bare)
		ids, err := s.store.Devices(ctx, bare)
		if err != nil || len(ids) == 0 {
			return "", fmt.Errorf("no devices for %s", bare)
		}
		id := omemo.DeviceID(deviceID)
		if deviceID == 0 {
			id = ids[0]
		}
		bundle, err := s.trans.FetchBundle(ctx, omemo.Device{JID: bare, ID: id})
		if err != nil {
			return "", err
		}
		_ = s.store.PutRemoteIdentityKey(ctx, omemo.Device{JID: bare, ID: id}, bundle.IdentityKey)
		return storage.Fingerprint(bundle.IdentityKey), nil
	}
	return storage.Fingerprint(key), nil
}

// SetTrust marks an identity key trust state by contact bare + device.
func (s *Service) SetTrust(ctx context.Context, bare string, deviceID uint32, state omemo.TrustState) error {
	key, ok, err := s.store.RemoteIdentityKey(ctx, omemo.Device{JID: bare, ID: omemo.DeviceID(deviceID)})
	if err != nil {
		return err
	}
	if !ok {
		fp, err := s.ContactFingerprint(ctx, bare, deviceID)
		if err != nil {
			return err
		}
		_ = fp
		key, ok, err = s.store.RemoteIdentityKey(ctx, omemo.Device{JID: bare, ID: omemo.DeviceID(deviceID)})
		if err != nil || !ok {
			return fmt.Errorf("identity key unknown")
		}
	}
	return s.store.SetTrust(ctx, key, state)
}

// ListDevices returns known device IDs for a JID (syncs PEP if empty).
func (s *Service) ListDevices(ctx context.Context, bare string) ([]omemo.DeviceID, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("omemo not enabled")
	}
	ids, err := s.store.Devices(ctx, bare)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		if err := s.mgr.SyncDevices(ctx, bare); err != nil {
			return nil, err
		}
		return s.store.Devices(ctx, bare)
	}
	return ids, nil
}

// RegenerateKeys creates a new identity (destructive) and republishes.
func (s *Service) RegenerateKeys(ctx context.Context, bareJID string) error {
	if s.store == nil {
		return fmt.Errorf("no store")
	}
	if err := s.store.WipeIdentity(); err != nil {
		return err
	}
	s.mgr = nil
	return s.Init(ctx, bareJID)
}

func randomDeviceID() (uint32, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	id := binary.BigEndian.Uint32(b[:])
	if id == 0 {
		id = 1
	}
	return id, nil
}
