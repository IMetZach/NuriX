// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func open(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "nurix.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenIsPrivate(t *testing.T) {
	db := open(t)
	info, err := os.Stat(db.Path())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}

func TestReflectionMergesIntoLocalEcho(t *testing.T) {
	db := open(t)
	room := "room@muc.example"
	if err := db.UpsertMessage(Message{Conv: room, ID: "a1", Sender: room + "/me", Body: "hi", Out: true, MUC: true, Timestamp: 100}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertMessage(Message{Conv: room, ID: "a1", StanzaID: "s1", Sender: room + "/me", Body: "hi", MUC: true, Timestamp: 200}); err != nil {
		t.Fatal(err)
	}
	msgs, err := db.Messages(room, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || !msgs[0].Out || msgs[0].StanzaID != "s1" || msgs[0].Timestamp != 100 {
		t.Fatalf("msgs = %+v", msgs)
	}
	if got, ok := db.Message(room, "s1"); !ok || got.ID != "a1" {
		t.Fatalf("lookup by stanza id = %+v %v", got, ok)
	}
}

func TestMessagesOldestFirstStableForSameTime(t *testing.T) {
	db := open(t)
	for _, id := range []string{"1", "2", "3"} {
		_ = db.UpsertMessage(Message{Conv: "a@b", ID: id, Body: id, Timestamp: 5})
	}
	msgs, _ := db.Messages("a@b", 2)
	if len(msgs) != 2 || msgs[0].ID != "2" || msgs[1].ID != "3" {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestEditNeedsSameSender(t *testing.T) {
	db := open(t)
	_ = db.UpsertMessage(Message{Conv: "a@b", ID: "1", Sender: "a@b", Body: "teh"})
	if ok, _ := db.EditMessage("a@b", "1", "evil@b", "pwned"); ok {
		t.Fatal("stranger corrected a message")
	}
	if ok, _ := db.EditMessage("a@b", "1", "a@b", "the"); !ok {
		t.Fatal("sender could not correct")
	}
	_ = db.UpsertMessage(Message{Conv: "a@b", ID: "1", Sender: "a@b", Body: "teh"})
	m, _ := db.Message("a@b", "1")
	if m.Body != "the" || !m.Edited {
		t.Fatalf("message = %+v", m)
	}
}

func TestRetractAndReactions(t *testing.T) {
	db := open(t)
	room := "room@muc.example"
	_ = db.UpsertMessage(Message{Conv: room, ID: "1", StanzaID: "s1", Sender: room + "/ann", Body: "oops", MUC: true})
	_ = db.SetReactions(room, "s1", room+"/bob", []string{"👍", "🎉"})
	_ = db.SetReactions(room, "s1", room+"/bob", []string{"👍"})
	rs, _ := db.Reactions(room)
	if len(rs) != 1 || rs[0].Emoji != "👍" {
		t.Fatalf("reactions = %+v", rs)
	}
	if ok, _ := db.RetractMessage(room, "s1", room+"/bob"); ok {
		t.Fatal("someone else retracted")
	}
	if ok, _ := db.RetractMessage(room, "s1", room+"/ann"); !ok {
		t.Fatal("sender could not retract")
	}
	m, _ := db.Message(room, "1")
	if !m.Retracted || m.Body != "" {
		t.Fatalf("message = %+v", m)
	}
	if rs, _ := db.Reactions(room); len(rs) != 0 {
		t.Fatalf("reactions kept on a retracted message: %+v", rs)
	}
}

func TestUnreadAndChats(t *testing.T) {
	db := open(t)
	_ = db.AddUnread("a@b", false)
	_ = db.AddUnread("a@b", true)
	u, _ := db.ListUnread()
	if u["a@b"].Count != 2 || !u["a@b"].Highlight {
		t.Fatalf("unread = %+v", u)
	}
	_ = db.ClearUnread("a@b")
	if u, _ := db.ListUnread(); len(u) != 0 {
		t.Fatalf("unread = %+v", u)
	}
	_ = db.TouchChat("a@b", false, 10)
	_ = db.TouchChat("a@b", false, 5)
	_ = db.SetChatName("a@b", "Ada", false)
	_ = db.SetTag("a@b", "favourite")
	chats, _ := db.Chats()
	if len(chats) != 1 || chats[0].LastActivity != 10 || chats[0].Name != "Ada" || chats[0].Tag != "favourite" {
		t.Fatalf("chats = %+v", chats)
	}
	if db.ChatName("x@y") != "x" {
		t.Fatal("localpart fallback")
	}
}

func TestLockIsExclusive(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(dir); err == nil {
		t.Fatal("second lock succeeded")
	}
	unlock()
	again, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	again()
}

func TestCryptoPathMovesLegacyStore(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	state := filepath.Join(root, "state")
	UseDirs(state, "")
	t.Cleanup(func() { UseDirs("", "") })
	legacy := filepath.Join(root, "cache", "nurix", "omemo.db")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("keys"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := CryptoPath("omemo.db")
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(state, "omemo.db") {
		t.Fatalf("path = %q", path)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "keys" {
		t.Fatal("store not moved")
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("legacy store left behind")
	}
}
