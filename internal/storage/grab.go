// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import "database/sql"

// SetURLGrab stores an explicit on or off choice for one chat.
func (db *DB) SetURLGrab(conv string, enabled bool) error {
	if conv == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO url_grab (conv, enabled) VALUES (?, ?)
		ON CONFLICT(conv) DO UPDATE SET enabled = excluded.enabled`, conv, boolInt(enabled))
	return err
}

// URLGrab returns the explicit choice. The second result is false when the chat has none.
func (db *DB) URLGrab(conv string) (bool, bool, error) {
	var on int
	err := db.sql.QueryRow(`SELECT enabled FROM url_grab WHERE conv = ?`, conv).Scan(&on)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return on != 0, true, nil
}

// SetURLFile records the file stem owned by a chat.
func (db *DB) SetURLFile(conv, name string) error {
	if conv == "" || name == "" {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO url_file (conv, name) VALUES (?, ?)
		ON CONFLICT(conv) DO UPDATE SET name = excluded.name`, conv, name)
	return err
}

// URLFile returns the stem this chat already uses.
func (db *DB) URLFile(conv string) (string, bool, error) {
	var name string
	err := db.sql.QueryRow(`SELECT name FROM url_file WHERE conv = ?`, conv).Scan(&name)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return name, true, nil
}

// URLFileOwners maps a file stem to the chat that owns it.
func (db *DB) URLFileOwners() (map[string]string, error) {
	rows, err := db.sql.Query(`SELECT conv, name FROM url_file`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var conv, name string
		if err := rows.Scan(&conv, &name); err != nil {
			return nil, err
		}
		out[name] = conv
	}
	return out, rows.Err()
}
