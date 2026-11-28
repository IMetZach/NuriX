// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"database/sql"
	"strings"
)

const messageColumns = `conv, id, stanza_id, sender, nick, body, out, muc, ts, reply_to, edited, retracted, receipt, encrypted, undecryptable, url, local_path, mention`

// HasMessage reports whether a message with this id is already stored.
func (db *DB) HasMessage(conv, id string) bool {
	var one int
	return db.sql.QueryRow(`SELECT 1 FROM messages WHERE conv = ? AND id = ?`, conv, id).Scan(&one) == nil
}

// UpsertMessage stores a message. A second copy with the same id (a room
// reflecting your message, a carbon, or an archive result) fills in what the
// first lacked and keeps its time, its edit, and its retraction.
func (db *DB) UpsertMessage(m Message) error {
	if m.Conv == "" || m.ID == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO messages (`+messageColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(conv, id) DO UPDATE SET
		  stanza_id = CASE WHEN excluded.stanza_id != '' THEN excluded.stanza_id ELSE messages.stanza_id END,
		  sender = CASE WHEN messages.sender = '' THEN excluded.sender ELSE messages.sender END,
		  nick = CASE WHEN excluded.nick != '' THEN excluded.nick ELSE messages.nick END,
		  body = CASE WHEN messages.edited = 1 OR messages.retracted = 1 THEN messages.body ELSE excluded.body END,
		  out = MAX(messages.out, excluded.out),
		  reply_to = CASE WHEN excluded.reply_to != '' THEN excluded.reply_to ELSE messages.reply_to END,
		  receipt = CASE WHEN messages.receipt = 'received' THEN messages.receipt WHEN excluded.receipt != '' THEN excluded.receipt ELSE messages.receipt END,
		  encrypted = CASE WHEN excluded.encrypted != '' THEN excluded.encrypted ELSE messages.encrypted END,
		  url = CASE WHEN excluded.url != '' THEN excluded.url ELSE messages.url END,
		  mention = MAX(messages.mention, excluded.mention)`,
		m.Conv, m.ID, m.StanzaID, m.Sender, m.Nick, m.Body, boolInt(m.Out), boolInt(m.MUC), m.Timestamp,
		m.ReplyTo, boolInt(m.Edited), boolInt(m.Retracted), m.Receipt, m.Encrypted, boolInt(m.Undecryptable),
		m.URL, m.LocalPath, boolInt(m.Mention))
	return err
}

func scanMessages(rows *sql.Rows) ([]Message, error) {
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		var o, muc, edited, retracted, undecryptable, mention int
		if err := rows.Scan(&m.Conv, &m.ID, &m.StanzaID, &m.Sender, &m.Nick, &m.Body, &o, &muc, &m.Timestamp,
			&m.ReplyTo, &edited, &retracted, &m.Receipt, &m.Encrypted, &undecryptable, &m.URL, &m.LocalPath, &mention); err != nil {
			return nil, err
		}
		m.Out, m.MUC, m.Edited, m.Retracted = o != 0, muc != 0, edited != 0, retracted != 0
		m.Undecryptable, m.Mention = undecryptable != 0, mention != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

// Messages returns the newest limit messages of a chat, oldest first.
func (db *DB) Messages(conv string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := db.sql.Query(`SELECT `+messageColumns+` FROM (
		SELECT rowid AS rid, `+messageColumns+` FROM messages WHERE conv = ? ORDER BY ts DESC, rowid DESC LIMIT ?
	) ORDER BY ts ASC, rid ASC`, conv, limit)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// Message finds one message by its id or its stanza id.
func (db *DB) Message(conv, ref string) (Message, bool) {
	if conv == "" || ref == "" {
		return Message{}, false
	}
	rows, err := db.sql.Query(`SELECT `+messageColumns+` FROM messages WHERE conv = ? AND (id = ? OR stanza_id = ?) LIMIT 1`, conv, ref, ref)
	if err != nil {
		return Message{}, false
	}
	list, err := scanMessages(rows)
	if err != nil || len(list) == 0 {
		return Message{}, false
	}
	return list[0], true
}

// EditMessage applies an XEP-0308 correction. Only the original sender may
// correct a message, so a sender that does not match changes nothing.
func (db *DB) EditMessage(conv, target, sender, body string) (bool, error) {
	res, err := db.sql.Exec(`UPDATE messages SET body = ?, edited = 1
		WHERE conv = ? AND id = ? AND retracted = 0 AND (? = '' OR sender = ?)`,
		body, conv, target, sender, sender)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RetractMessage marks a message retracted (XEP-0424 or XEP-0425). ref is the
// id or the stanza id. A non-empty sender must match the stored sender.
func (db *DB) RetractMessage(conv, ref, sender string) (bool, error) {
	res, err := db.sql.Exec(`UPDATE messages SET body = '', retracted = 1, url = ''
		WHERE conv = ? AND (id = ? OR stanza_id = ?) AND (? = '' OR sender = ?)`,
		conv, ref, ref, sender, sender)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		_, _ = db.sql.Exec(`DELETE FROM reactions WHERE conv = ? AND target = ?`, conv, ref)
	}
	return n > 0, nil
}

// SetReceipt records an XEP-0184 receipt state for an outgoing message.
func (db *DB) SetReceipt(id, receipt string) error {
	if id == "" || receipt == "" {
		return nil
	}
	_, err := db.sql.Exec(`UPDATE messages SET receipt = ? WHERE id = ? AND out = 1 AND receipt != 'received'`, receipt, id)
	return err
}

// SetMarker records the last message a person displayed in a chat.
func (db *DB) SetMarker(conv, sender, id string) error {
	if conv == "" || sender == "" || id == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO markers (conv, sender, id) VALUES (?, ?, ?)
		ON CONFLICT(conv, sender) DO UPDATE SET id = excluded.id`, conv, sender, id)
	return err
}

// Markers returns the displayed markers in a chat.
func (db *DB) Markers(conv string) ([]Marker, error) {
	rows, err := db.sql.Query(`SELECT conv, sender, id FROM markers WHERE conv = ?`, conv)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Marker
	for rows.Next() {
		var mk Marker
		if err := rows.Scan(&mk.Conv, &mk.Sender, &mk.ID); err != nil {
			return nil, err
		}
		out = append(out, mk)
	}
	return out, rows.Err()
}

// SetReactions replaces one sender's reactions on a message (XEP-0444).
// An empty list removes them.
func (db *DB) SetReactions(conv, target, sender string, emojis []string) error {
	if conv == "" || target == "" || sender == "" {
		return nil
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM reactions WHERE conv = ? AND target = ? AND sender = ?`, conv, target, sender); err != nil {
		return err
	}
	for _, emoji := range emojis {
		if strings.TrimSpace(emoji) == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO reactions (conv, target, sender, emoji) VALUES (?, ?, ?, ?)`, conv, target, sender, emoji); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Reactions returns every reaction in a chat.
func (db *DB) Reactions(conv string) ([]Reaction, error) {
	rows, err := db.sql.Query(`SELECT conv, target, sender, emoji FROM reactions WHERE conv = ? ORDER BY rowid`, conv)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reaction
	for rows.Next() {
		var r Reaction
		if err := rows.Scan(&r.Conv, &r.Target, &r.Sender, &r.Emoji); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// OwnReactions returns the emoji sender has on target.
func (db *DB) OwnReactions(conv, target, sender string) ([]string, error) {
	rows, err := db.sql.Query(`SELECT emoji FROM reactions WHERE conv = ? AND target = ? AND sender = ? ORDER BY rowid`, conv, target, sender)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AddUnread bumps the badge for a chat.
func (db *DB) AddUnread(conv string, highlight bool) error {
	if conv == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO unread (conv, count, highlight) VALUES (?, 1, ?)
		ON CONFLICT(conv) DO UPDATE SET count = unread.count + 1, highlight = MAX(unread.highlight, excluded.highlight)`,
		conv, boolInt(highlight))
	return err
}

// ClearUnread drops the badge for a chat.
func (db *DB) ClearUnread(conv string) error {
	_, err := db.sql.Exec(`DELETE FROM unread WHERE conv = ?`, conv)
	return err
}

// ListUnread returns badges keyed by chat JID.
func (db *DB) ListUnread() (map[string]Unread, error) {
	rows, err := db.sql.Query(`SELECT conv, count, highlight FROM unread WHERE count > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Unread{}
	for rows.Next() {
		var conv string
		var u Unread
		var highlight int
		if err := rows.Scan(&conv, &u.Count, &highlight); err != nil {
			return nil, err
		}
		u.Highlight = highlight != 0
		out[conv] = u
	}
	return out, rows.Err()
}

// SetLocalPath records where a downloaded file was written.
func (db *DB) SetLocalPath(conv, id, path string) error {
	_, err := db.sql.Exec(`UPDATE messages SET local_path = ? WHERE conv = ? AND id = ?`, path, conv, id)
	return err
}

// Search finds messages whose body contains query, newest first. An empty
// conv searches every chat.
func (db *DB) Search(conv, query string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 50
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	rows, err := db.sql.Query(`SELECT `+messageColumns+` FROM messages
		WHERE (? = '' OR conv = ?) AND retracted = 0 AND body LIKE ? ESCAPE '\'
		ORDER BY ts DESC LIMIT ?`, conv, conv, pattern, limit)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// ChatEncrypted reports whether a chat has carried encrypted messages.
func (db *DB) ChatEncrypted(conv string) bool {
	var one int
	return db.sql.QueryRow(`SELECT 1 FROM messages WHERE conv = ? AND encrypted != '' LIMIT 1`, conv).Scan(&one) == nil
}
