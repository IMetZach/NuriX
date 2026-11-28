// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/IMetZach/NuriX/internal/config"
	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/ui"
	"github.com/IMetZach/NuriX/internal/xmpp"
)

func modelWithChat(t *testing.T, msgs []storage.Message) (Model, *storage.DB) {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "nurix.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, msg := range msgs {
		if err := db.UpsertMessage(msg); err != nil {
			t.Fatal(err)
		}
		_ = db.TouchChat(msg.Conv, msg.MUC, msg.Timestamp)
	}
	_ = db.SetChatName("bob@example.com", "Bob", false)
	client := xmppclient.New(nil)
	client.UseDB(db)
	cfg := config.Default()
	cfg.Path = filepath.Join(t.TempDir(), "config.toml")
	m := New(cfg, ui.MonokaiNeon(), client, nil)
	m.width, m.height = 140, 30
	return m, db
}

func TestTranscriptMarks(t *testing.T) {
	conv := "bob@example.com"
	m, db := modelWithChat(t, []storage.Message{
		{Conv: conv, ID: "1", Sender: conv, Body: "first", Timestamp: 1},
		{Conv: conv, ID: "2", Sender: conv, Body: "/me waves", Timestamp: 2},
		{Conv: conv, ID: "3", Sender: conv, Body: "fixed", Edited: true, Timestamp: 3},
		{Conv: conv, ID: "4", Sender: conv, Body: "answer", ReplyTo: "1", Timestamp: 4},
		{Conv: conv, ID: "5", Sender: conv, Retracted: true, Timestamp: 5},
	})
	_ = db.SetReactions(conv, "1", "me@example.com", []string{"👍"})
	_ = db.SetReactions(conv, "1", conv, []string{"👍", "🎉"})
	_ = db.SetMarker(conv, conv, "3")
	m.reload()
	var rows []string
	for _, r := range m.transcript(100, m.messageIndex()) {
		rows = append(rows, ansi.Strip(r.text))
	}
	got := strings.Join(rows, "\n")
	for _, want := range []string{
		"Bob: first  👍 2  🎉 1",
		"* Bob waves",
		"Bob: fixed (edited) · read by Bob",
		"Bob: ↩ Bob: first — answer",
		"Bob: [retracted]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
}

func TestSelectionFollowsNewestAndMoves(t *testing.T) {
	conv := "bob@example.com"
	m, _ := modelWithChat(t, []storage.Message{
		{Conv: conv, ID: "1", Sender: conv, Body: "a", Timestamp: 1},
		{Conv: conv, ID: "2", Sender: conv, Body: "b", Timestamp: 2},
	})
	if m.selected != "2" {
		t.Fatalf("selected = %q", m.selected)
	}
	m = m.moveMessage(-1)
	if m.selected != "1" {
		t.Fatalf("after move = %q", m.selected)
	}
	m = m.moveMessage(-1)
	if m.selected != "1" {
		t.Fatalf("clamped = %q", m.selected)
	}
}

func TestEditOnlyOwnMessages(t *testing.T) {
	conv := "bob@example.com"
	m, _ := modelWithChat(t, []storage.Message{
		{Conv: conv, ID: "1", Sender: conv, Body: "theirs", Timestamp: 1},
	})
	next, _ := m.startEdit()
	if nm := next.(Model); nm.editOf != "" || !strings.Contains(nm.status, "own") {
		t.Fatalf("edit of someone else's message: %+v", nm.status)
	}
	if m.allow("edit") {
		t.Fatal("edit allowed on someone else's message")
	}
}

func TestEmojiChoicesFilter(t *testing.T) {
	labels, keys := emojiChoices("thumbs")
	if len(keys) != 2 || keys[0] != "👍" || !strings.Contains(labels[0], "thumbs up") {
		t.Fatalf("choices = %v %v", labels, keys)
	}
}

func TestFavouriteSortsFirst(t *testing.T) {
	m, db := modelWithChat(t, []storage.Message{
		{Conv: "bob@example.com", ID: "1", Sender: "bob@example.com", Body: "a", Timestamp: 10},
		{Conv: "ann@example.com", ID: "2", Sender: "ann@example.com", Body: "b", Timestamp: 20},
	})
	if m.flat()[0].JID != "ann@example.com" {
		t.Fatalf("recency first = %+v", m.flat())
	}
	_ = db.SetTag("bob@example.com", tagFavourite)
	m.reload()
	if m.flat()[0].JID != "bob@example.com" {
		t.Fatalf("favourite first = %+v", m.flat())
	}
}

func TestRoomOnlyCommandsHiddenInDirectChat(t *testing.T) {
	m, _ := modelWithChat(t, []storage.Message{{Conv: "bob@example.com", ID: "1", Sender: "bob@example.com", Body: "a", Timestamp: 1}})
	for _, id := range []string{"kick", "ban", "forget", "invite", "leave", "create", "edit", "download"} {
		if m.allow(id) {
			t.Fatalf("%s allowed in an offline direct chat", id)
		}
	}
	for _, id := range []string{"about", "favourite", "url-grabber", "toggle-left"} {
		if !m.allow(id) {
			t.Fatalf("%s hidden", id)
		}
	}
}

func TestComposingSentOnceThenPaused(t *testing.T) {
	m, _ := modelWithChat(t, []storage.Message{{Conv: "bob@example.com", ID: "1", Sender: "bob@example.com", Body: "a", Timestamp: 1}})
	m.cfg.Features.Typing = true
	m.input.SetValue("h")
	next, cmd := m.syncTyping(nil)
	m = next.(Model)
	if !m.typingOn || cmd == nil {
		t.Fatal("composing not started")
	}
	if _, again := m.syncTyping(nil); again != nil {
		t.Fatal("composing sent twice")
	}
	m.lastKey = m.lastKey.Add(-pausedAfter)
	next, cmd = m.Update(typingPulse{})
	if m = next.(Model); m.typingOn || cmd == nil {
		t.Fatal("paused not sent after the composer sat still")
	}
}
