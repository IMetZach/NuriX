// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import "strings"

// TouchChat records activity in a chat. A later time moves it up the sidebar.
func (db *DB) TouchChat(jid string, room bool, ts int64) error {
	if jid == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO chats (jid, room, last_activity) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
		  room = MAX(chats.room, excluded.room),
		  last_activity = MAX(chats.last_activity, excluded.last_activity)`,
		jid, boolInt(room), ts)
	return err
}

// SetChatName stores the label of a chat.
func (db *DB) SetChatName(jid, name string, room bool) error {
	if jid == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO chats (jid, name, room) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET name = excluded.name, room = MAX(chats.room, excluded.room)`,
		jid, name, boolInt(room))
	return err
}

// SetTag stores a local favourite or low-priority tag. XMPP has no room tag,
// so it never leaves this machine. An empty tag clears it.
func (db *DB) SetTag(jid, tag string) error {
	if jid == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO chats (jid, tag) VALUES (?, ?)
		ON CONFLICT(jid) DO UPDATE SET tag = excluded.tag`, jid, tag)
	return err
}

// DeleteChat forgets a chat: its row, badge, and stored messages.
func (db *DB) DeleteChat(jid string) error {
	for _, q := range []string{
		`DELETE FROM chats WHERE jid = ?`,
		`DELETE FROM unread WHERE conv = ?`,
		`DELETE FROM messages WHERE conv = ?`,
		`DELETE FROM reactions WHERE conv = ?`,
		`DELETE FROM markers WHERE conv = ?`,
	} {
		if _, err := db.sql.Exec(q, jid); err != nil {
			return err
		}
	}
	return nil
}

// Chats returns every stored chat.
func (db *DB) Chats() ([]Chat, error) {
	rows, err := db.sql.Query(`SELECT jid, name, room, last_activity, tag FROM chats`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chat
	for rows.Next() {
		var c Chat
		var room int
		if err := rows.Scan(&c.JID, &c.Name, &room, &c.LastActivity, &c.Tag); err != nil {
			return nil, err
		}
		c.Room = room != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

// ChatName returns the stored label of a chat, else the localpart of its JID.
func (db *DB) ChatName(jid string) string {
	var name string
	_ = db.sql.QueryRow(`SELECT name FROM chats WHERE jid = ?`, jid).Scan(&name)
	if name != "" && name != jid {
		return name
	}
	if at := strings.IndexByte(jid, '@'); at > 0 {
		return jid[:at]
	}
	return jid
}
