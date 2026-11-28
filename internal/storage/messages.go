package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gitlab.com/nurinet/nurix/internal/config"

	_ "modernc.org/sqlite"
)

// Store is a local SQLite message database.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the message database under XDG cache.
func Open() (*Store, error) {
	if err := EnsureDirs(); err != nil {
		return nil, err
	}
	avatarDir := filepath.Join(config.AppCacheDir(), "avatars")
	if err := os.MkdirAll(avatarDir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(config.AppCacheDir(), "messages.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS messages (
  id TEXT NOT NULL,
  conv TEXT NOT NULL,
  body TEXT NOT NULL,
  nick TEXT DEFAULT '',
  out INTEGER NOT NULL DEFAULT 0,
  muc INTEGER NOT NULL DEFAULT 0,
  ts INTEGER NOT NULL,
  PRIMARY KEY (conv, id)
);
CREATE INDEX IF NOT EXISTS idx_messages_conv_ts ON messages(conv, ts);
CREATE INDEX IF NOT EXISTS idx_messages_body ON messages(body);
CREATE TABLE IF NOT EXISTS url_grab (
  conv TEXT PRIMARY KEY,
  enabled INTEGER NOT NULL
);
`)
	return err
}

// Message is a persisted chat line.
type Message struct {
	ID   string
	Conv string
	Body string
	Nick string
	Out  bool
	MUC  bool
	Time time.Time
}

// Save inserts or replaces a message.
func (s *Store) Save(m Message) error {
	if s == nil || s.db == nil || m.ID == "" || m.Conv == "" {
		return nil
	}
	out, muc := 0, 0
	if m.Out {
		out = 1
	}
	if m.MUC {
		muc = 1
	}
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO messages(id, conv, body, nick, out, muc, ts) VALUES(?,?,?,?,?,?,?)`,
		m.ID, m.Conv, m.Body, m.Nick, out, muc, m.Time.Unix(),
	)
	return err
}

// Recent returns the newest limit messages for a conversation (oldest first).
func (s *Store) Recent(conv string, limit int) ([]Message, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT id, conv, body, nick, out, muc, ts FROM messages WHERE conv=? ORDER BY ts DESC LIMIT ?`,
		conv, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		var o, muc int
		var ts int64
		if err := rows.Scan(&m.ID, &m.Conv, &m.Body, &m.Nick, &o, &muc, &ts); err != nil {
			return nil, err
		}
		m.Out = o == 1
		m.MUC = muc == 1
		m.Time = time.Unix(ts, 0)
		out = append(out, m)
	}
	// reverse to oldest-first
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// Search finds messages containing query (case-insensitive), newest first.
func (s *Store) Search(query string, limit int) ([]Message, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, conv, body, nick, out, muc, ts FROM messages WHERE body LIKE ? ORDER BY ts DESC LIMIT ?`,
		"%"+query+"%", limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		var o, muc int
		var ts int64
		if err := rows.Scan(&m.ID, &m.Conv, &m.Body, &m.Nick, &o, &muc, &ts); err != nil {
			return nil, err
		}
		m.Out = o == 1
		m.MUC = muc == 1
		m.Time = time.Unix(ts, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

// AvatarPath returns the cache path for a bare JID avatar file.
func AvatarPath(bare string) string {
	safe := filepath.Base(bare)
	return filepath.Join(config.AppCacheDir(), "avatars", safe+".bin")
}

// HasAvatar reports whether a cached avatar exists.
func HasAvatar(bare string) bool {
	_, err := os.Stat(AvatarPath(bare))
	return err == nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// URLGrab returns an explicit on or off choice. The second result is false when the chat has none.
func (s *Store) URLGrab(conv string) (bool, bool, error) {
	if s == nil || s.db == nil || conv == "" {
		return false, false, nil
	}
	var enabled int
	err := s.db.QueryRow(`SELECT enabled FROM url_grab WHERE conv=?`, conv).Scan(&enabled)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return enabled != 0, true, nil
}

// SetURLGrab stores an explicit on or off choice for one chat.
func (s *Store) SetURLGrab(conv string, enabled bool) error {
	if s == nil || s.db == nil || conv == "" {
		return fmt.Errorf("no message store")
	}
	on := 0
	if enabled {
		on = 1
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO url_grab(conv, enabled) VALUES(?,?)`, conv, on)
	return err
}

// String reports a short DB identity for logs.
func (s *Store) String() string {
	if s == nil {
		return "store<nil>"
	}
	return fmt.Sprintf("store@%s", filepath.Join(config.AppCacheDir(), "messages.db"))
}
