// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// EventType classifies client events pushed to the TUI.
type EventType int

const (
	EventConnected EventType = iota
	EventDisconnected
	EventError
	EventRoster
	EventPresence
	EventMessage
	EventMessageUpdate // correction or receipt/marker update
	EventStatus
	EventChatState
	EventRoom
	EventInvite
	EventBlocklist
	EventBookmarks
	EventAttention
	EventOccupants
	EventReaction // XEP-0444: Chat.Target, Chat.Reactions
	EventRetract  // XEP-0424 / XEP-0425: Chat.Target, Chat.ModeratedBy
)

// RosterItem is a contact or room shown in the roster pane.
type RosterItem struct {
	JID          string
	Name         string
	Subscription string
	Groups       []string
	Presence     string // available, away, xa, dnd, unavailable
	Show         string
	Status       string
	IsRoom       bool
	Subject      string
	HasAvatar    bool
}

// BookmarkInfo is a conference bookmark for the TUI.
type BookmarkInfo struct {
	JID      string
	Name     string
	Nick     string
	Autojoin bool
}

// ChatMessage is a chat or groupchat line.
type ChatMessage struct {
	ID          string
	StanzaID    string // XEP-0359 id assigned by the room or the archive
	ReplaceID   string
	ReplyTo     string // XEP-0461 target id
	URL         string // XEP-0066 out-of-band URL
	Mention     bool
	Target      string   // message a reaction or retraction refers to
	Reactions   []string // XEP-0444 full set from this sender
	ModeratedBy string   // XEP-0425 moderator, for a retraction sent by the room
	ConvJID     string   // conversation key (bare JID or room bare)
	From        string
	To          string
	Nick        string
	OccupantID  string // XEP-0421 when present
	Body        string
	Out         bool
	Carbon      bool
	IsMUC       bool
	IsHistory   bool
	IsMe        bool
	IsURL       bool
	Time        time.Time
	Receipt     string // "", "requested", "received"
	Displayed   bool

	// Encryption (OMEMO)
	Encrypted     bool // ciphertext was OMEMO
	Decrypted     bool // successfully decrypted
	Undecryptable bool // OMEMO present but decrypt failed
	PlaintextHint bool // sent/received as cleartext while OMEMO preferred
	OX            bool // OpenPGP for XMPP (XEP-0374)
}

// ChatStateEvent reports peer composing/paused/active.
type ChatStateEvent struct {
	From  string
	Conv  string // chat the state belongs to: a bare JID or a room
	Who   string // a bare JID in a direct chat, a nick in a room
	State string // active, composing, paused, inactive, gone
}

// OccupantInfo is a MUC participant for the TUI list.
type OccupantInfo struct {
	Nick        string
	OccupantID  string
	RealJID     string
	Role        string
	Affiliation string
	Available   bool
}

// InviteEvent is a MUC invitation.
type InviteEvent struct {
	Room   string
	From   string
	Reason string
}

// Event is pushed on Client.Events for the TUI to consume.
type Event struct {
	Type      EventType
	Message   string
	Roster    []RosterItem
	Item      RosterItem
	Chat      ChatMessage
	ChatState ChatStateEvent
	Invite    InviteEvent
	Blocked   []string
	Bookmarks []BookmarkInfo
	Occupants []OccupantInfo
	Err       error
}

func randomID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
