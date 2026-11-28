// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"database/sql"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Message is one stored chat or groupchat message. ID is the stanza id
// attribute (or origin id). StanzaID is the XEP-0359 id the room or the
// archive assigned. Sender is a bare JID in a direct chat and room/nick in a
// room. Timestamp is milliseconds since the epoch.
type Message struct {
	Conv          string
	ID            string
	StanzaID      string
	Sender        string
	Nick          string
	Body          string
	Out           bool
	MUC           bool
	Timestamp     int64
	ReplyTo       string
	Edited        bool
	Retracted     bool
	Receipt       string
	Encrypted     string
	Undecryptable bool
	URL           string
	LocalPath     string
	Mention       bool
}

// Chat is one conversation known to the store: a direct chat or a room.
type Chat struct {
	JID          string
	Name         string
	Room         bool
	LastActivity int64
	Tag          string
}

// Reaction is one emoji a sender put on a message. Target is the id the
// sender referenced.
type Reaction struct {
	Conv   string
	Target string
	Sender string
	Emoji  string
}

// Marker is the last message a person has displayed (XEP-0333).
type Marker struct {
	Conv   string
	Sender string
	ID     string
}

// Unread is the badge for one chat.
type Unread struct {
	Count     int
	Highlight bool
}

// DB is the nurix state file. The file mode is 0600.
type DB struct {
	sql  *sql.DB
	path string
}

// Open creates or opens the SQLite database at path.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, err
	}
	sq, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(DELETE)")
	if err != nil {
		return nil, err
	}
	sq.SetMaxOpenConns(1)
	if err := migrate(sq); err != nil {
		sq.Close()
		return nil, err
	}
	return &DB{sql: sq, path: path}, nil
}

// Close releases the database.
func (db *DB) Close() error {
	if db == nil || db.sql == nil {
		return nil
	}
	return db.sql.Close()
}

// Path returns the database file path.
func (db *DB) Path() string { return db.path }

func migrate(sq *sql.DB) error {
	_, err := sq.Exec(`
CREATE TABLE IF NOT EXISTS messages (
  conv TEXT NOT NULL,
  id TEXT NOT NULL,
  stanza_id TEXT NOT NULL DEFAULT '',
  sender TEXT NOT NULL DEFAULT '',
  nick TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  out INTEGER NOT NULL DEFAULT 0,
  muc INTEGER NOT NULL DEFAULT 0,
  ts INTEGER NOT NULL DEFAULT 0,
  reply_to TEXT NOT NULL DEFAULT '',
  edited INTEGER NOT NULL DEFAULT 0,
  retracted INTEGER NOT NULL DEFAULT 0,
  receipt TEXT NOT NULL DEFAULT '',
  encrypted TEXT NOT NULL DEFAULT '',
  undecryptable INTEGER NOT NULL DEFAULT 0,
  url TEXT NOT NULL DEFAULT '',
  local_path TEXT NOT NULL DEFAULT '',
  mention INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (conv, id)
);
CREATE INDEX IF NOT EXISTS idx_messages_conv_ts ON messages(conv, ts);
CREATE INDEX IF NOT EXISTS idx_messages_stanza ON messages(conv, stanza_id);

CREATE TABLE IF NOT EXISTS reactions (
  conv TEXT NOT NULL,
  target TEXT NOT NULL,
  sender TEXT NOT NULL,
  emoji TEXT NOT NULL,
  PRIMARY KEY (conv, target, sender, emoji)
);

CREATE TABLE IF NOT EXISTS markers (
  conv TEXT NOT NULL,
  sender TEXT NOT NULL,
  id TEXT NOT NULL,
  PRIMARY KEY (conv, sender)
);

CREATE TABLE IF NOT EXISTS chats (
  jid TEXT PRIMARY KEY,
  name TEXT NOT NULL DEFAULT '',
  room INTEGER NOT NULL DEFAULT 0,
  last_activity INTEGER NOT NULL DEFAULT 0,
  tag TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS unread (
  conv TEXT PRIMARY KEY,
  count INTEGER NOT NULL DEFAULT 0,
  highlight INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS url_grab (
  conv TEXT PRIMARY KEY,
  enabled INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS url_file (
  conv TEXT PRIMARY KEY,
  name TEXT NOT NULL
);
`)
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
