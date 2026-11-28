// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/IMetZach/NuriX/internal/command"
	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/xmpp"
)

// registerCommands fills the palette. Ids and titles follow NuriMat where XMPP
// has the same feature. Commands only XMPP has come after, in their own categories.
func registerCommands(r *command.Registry) {
	for _, c := range []command.Command{
		{ID: "login", Title: "Log in", Description: "JID and password", Category: "Account", Aliases: []string{"login", "connect"}},
		{ID: "join", Title: "Join room", Description: "Join a MUC room@service[/nick]", Category: "Rooms", Aliases: []string{"join", "muc"}},
		{ID: "toggle-left", Title: "Toggle left sidebar", Description: "Show or hide direct messages and group chats", Category: "View"},
		{ID: "toggle-right", Title: "Toggle right sidebar", Description: "Show or hide members", Category: "View"},
		{ID: "quit", Title: "Quit", Description: "Leave nurix", Category: "App", Aliases: []string{"exit"}},
		{ID: "reload", Title: "Reload UI", Description: "Redraw the screen at the current terminal size", Category: "App"},
		{ID: "leave", Title: "Leave room", Description: "Leave the open room", Category: "Rooms"},
		{ID: "forget", Title: "Forget room", Description: "Leave the open room, drop its bookmark and history", Category: "Rooms"},
		{ID: "invite", Title: "Invite", Description: "Invite a JID to the open room (XEP-0249)", Category: "Rooms"},
		{ID: "kick", Title: "Kick", Description: "Remove a person from the open room", Category: "Rooms"},
		{ID: "ban", Title: "Ban", Description: "Bar a person from the open room", Category: "Rooms"},
		{ID: "create", Title: "Create room", Description: "Create a room on your server's group chat service", Category: "Rooms"},
		{ID: "direct", Title: "New direct message", Description: "Add a contact and start a chat", Category: "Rooms"},
		{ID: "redact", Title: "Redact message", Description: "Retract the selected message (XEP-0424), or moderate it (XEP-0425)", Category: "Messages"},
		{ID: "reply", Title: "Reply", Description: "Quote the selected message (XEP-0461)", Category: "Messages"},
		{ID: "edit", Title: "Edit", Description: "Correct the selected message (XEP-0308)", Category: "Messages"},
		{ID: "react", Title: "React", Description: "Toggle a reaction on the selected message (XEP-0444)", Category: "Messages"},
		{ID: "history", Title: "Fetch more history", Description: "Load earlier messages from the archive (XEP-0313)", Category: "Messages"},
		{ID: "presence-online", Title: "Online", Description: "Set presence to available", Category: "Presence"},
		{ID: "presence-away", Title: "Away", Description: "Set presence to away", Category: "Presence"},
		{ID: "presence-xa", Title: "Extended away", Description: "Set presence to extended away", Category: "Presence"},
		{ID: "presence-dnd", Title: "Do not disturb", Description: "Set presence to do not disturb", Category: "Presence"},
		{ID: "status-text", Title: "Status text", Description: "Set the presence status line", Category: "Presence"},
		{ID: "upload", Title: "Upload file", Description: "Send a local file (XEP-0363)", Category: "Messages"},
		{ID: "download", Title: "Download file", Description: "Save the selected file into the cache", Category: "Messages"},
		{ID: "save-message", Title: "Save message", Description: "Write the selected message to a text file", Category: "Messages"},
		{ID: "verify", Title: "Verify user", Description: "Trust the OMEMO identity of the open contact", Category: "Encryption"},
		{ID: "distrust", Title: "Distrust user", Description: "Distrust the OMEMO identity of the open contact", Category: "Encryption"},
		{ID: "fingerprints", Title: "Fingerprints", Description: "Your OMEMO fingerprint and the open contact's", Category: "Encryption"},
		{ID: "devices", Title: "Devices", Description: "OMEMO devices of the open contact", Category: "Encryption"},
		{ID: "omemo-require", Title: "Require OMEMO", Description: "Refuse plaintext with the open contact, or allow it again", Category: "Encryption"},
		{ID: "omemo-regenerate", Title: "Regenerate OMEMO keys", Description: "Replace your OMEMO identity (destructive)", Category: "Encryption"},
		{ID: "ox-fingerprint", Title: "OX fingerprint", Description: "Your OpenPGP fingerprint", Category: "Encryption"},
		{ID: "ox-publish", Title: "Publish OX key", Description: "Publish your OpenPGP key to PEP", Category: "Encryption"},
		{ID: "ox-fetch-peer", Title: "Fetch OX key", Description: "Download the open contact's OpenPGP key", Category: "Encryption"},
		{ID: "ox-prefer", Title: "Prefer OX", Description: "Use OX instead of OMEMO with the open contact", Category: "Encryption"},
		{ID: "ignore", Title: "Ignore user", Description: "Block a person (XEP-0191)", Category: "Messages"},
		{ID: "unignore", Title: "Unignore", Description: "Unblock a person", Category: "Messages"},
		{ID: "favourite", Title: "Favourite", Description: "Sort this chat to the top of its band", Category: "Rooms"},
		{ID: "low-priority", Title: "Low priority", Description: "Sort this chat to the bottom of its band", Category: "Rooms"},
		{ID: "clear-tag", Title: "Clear tag", Description: "Remove favourite and low priority", Category: "Rooms"},
		{ID: "search", Title: "Search", Description: "Search the open chat", Category: "Messages"},
		{ID: "mutual", Title: "Mutual rooms", Description: "Rooms you share with a person", Category: "Rooms"},
		{ID: "report", Title: "Report message", Description: "Report the sender of the selected message as spam (XEP-0377)", Category: "Messages"},
		{ID: "about", Title: "About", Description: "Name, version, source, and license", Category: "App"},
		{ID: "url-grabber", Title: "Toggle URL grabber", Description: "Save links from this chat", Category: "Rooms"},
		{ID: "disconnect", Title: "Disconnect", Description: "Close the XMPP session", Category: "Account"},
		{ID: "set-subject", Title: "Set subject", Description: "Change the open room's subject", Category: "Rooms"},
		{ID: "set-mood", Title: "Set mood", Description: "Publish a mood (XEP-0107)", Category: "Presence"},
		{ID: "clear-mood", Title: "Clear mood", Description: "Remove your published mood", Category: "Presence"},
		{ID: "fetch-mood", Title: "Contact mood", Description: "Show the open contact's mood", Category: "Presence"},
		{ID: "bookmark-room", Title: "Bookmark room", Description: "Save the open room to PEP bookmarks (XEP-0402)", Category: "Rooms"},
		{ID: "remove-bookmark", Title: "Remove bookmark", Description: "Delete the open room's bookmark", Category: "Rooms"},
		{ID: "list-bookmarks", Title: "Bookmarks", Description: "List PEP bookmarks", Category: "Rooms"},
		{ID: "list-adhoc", Title: "Ad-hoc commands", Description: "List commands on your server (XEP-0050)", Category: "Account"},
		{ID: "run-adhoc", Title: "Run ad-hoc command", Description: "Run a command node on your server", Category: "Account"},
		{ID: "fetch-avatar", Title: "Fetch avatar", Description: "Download the open contact's avatar", Category: "Rooms"},
		{ID: "last-activity", Title: "Last activity", Description: "When the open contact was last active (XEP-0012)", Category: "Rooms"},
		{ID: "send-attention", Title: "Attention", Description: "Nudge the open contact (XEP-0224)", Category: "Messages"},
	} {
		r.Register(c)
	}
}

func (m Model) allow(id string) bool {
	connected := m.client.Connected()
	chat, open := m.activeChat()
	room := open && chat.Room
	joined := room && m.client.IsJoinedRoom(chat.JID)
	direct := open && !chat.Room
	omemo := m.client.OMEMOEnabled()
	ox := m.client.OXEnabled()
	switch id {
	case "login":
		return !connected
	case "toggle-left", "toggle-right", "quit", "reload", "about":
		return true
	case "join", "presence-online", "presence-away", "presence-xa", "presence-dnd", "status-text",
		"set-mood", "clear-mood", "list-bookmarks", "list-adhoc", "run-adhoc", "disconnect":
		return connected
	case "leave", "invite", "set-subject", "bookmark-room", "remove-bookmark", "forget":
		return connected && joined
	case "kick":
		role, _ := m.client.RoomRole(m.activeID)
		return connected && joined && role == "moderator"
	case "ban":
		_, aff := m.client.RoomRole(m.activeID)
		return connected && joined && (aff == "admin" || aff == "owner")
	case "create":
		return connected && m.client.MUCService() != ""
	case "direct":
		return connected
	case "download":
		msg, ok := m.selectedMessage()
		return connected && ok && msg.URL != "" && !msg.Retracted
	case "favourite", "low-priority", "clear-tag":
		return open
	case "mutual":
		return connected && open
	case "report":
		msg, ok := m.selectedMessage()
		return connected && ok && !msg.Out
	case "history", "search":
		return connected && open
	case "save-message":
		msg, ok := m.selectedMessage()
		return ok && !msg.Retracted
	case "reply", "react":
		msg, ok := m.selectedMessage()
		return connected && ok && !msg.Retracted
	case "edit":
		msg, ok := m.selectedMessage()
		return connected && ok && msg.Out && !msg.Retracted
	case "redact":
		msg, ok := m.selectedMessage()
		return connected && ok && !msg.Retracted && (msg.Out || (joined && m.moderator()))
	case "upload":
		return connected && open && m.client.UploadAvailable()
	case "url-grabber":
		return open
	case "verify":
		return connected && omemo && open
	case "distrust", "devices", "omemo-require":
		return connected && omemo && direct
	case "fingerprints", "omemo-regenerate":
		return connected && omemo
	case "ox-fingerprint", "ox-publish":
		return connected && ox
	case "ox-fetch-peer", "ox-prefer":
		return connected && ox && direct
	case "ignore":
		return connected && open
	case "unignore":
		return connected && len(m.blocked) > 0
	case "fetch-mood", "fetch-avatar", "last-activity", "send-attention":
		return connected && direct
	default:
		return true
	}
}

func (m Model) runCommand(id string) (tea.Model, tea.Cmd) {
	client, conv := m.client, m.activeID
	switch id {
	case "login":
		m, cmd := m.closeOverlay()
		next, login := m.beginLogin()
		return next, tea.Batch(cmd, login)
	case "join":
		m, _ := m.closeOverlay()
		next, cmd := m.openPrompt(promptJoin, "Room JID (room@service[/nick])")
		if m.pendingInvite != "" {
			nm := next.(Model)
			nm.promptIn.SetValue(m.pendingInvite)
			return nm, cmd
		}
		return next, cmd
	case "leave":
		return m.run("leaving", "left "+conv, func(ctx context.Context) error { return client.LeaveRoom(ctx, conv) })
	case "invite":
		return m.ask("invite", "JID to invite")
	case "redact":
		return m.redactSelected()
	case "forget":
		return m.run("forgetting", "forgot "+conv, func(ctx context.Context) error { return client.ForgetRoom(ctx, conv) })
	case "kick":
		return m.openMembers("kick", "Kick")
	case "ban":
		return m.openMembers("ban", "Ban")
	case "create":
		return m.ask("create", "Room name or room@service")
	case "direct":
		return m.ask("direct", "JID (user@server)")
	case "download":
		msg, _ := m.selectedMessage()
		m, cmd := m.closeOverlay()
		m.status = "downloading"
		return m, tea.Batch(cmd, func() tea.Msg {
			path, err := client.Download(context.Background(), msg)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			return xmppEvent{Type: xmppclient.EventStatus, Message: path}
		})
	case "favourite", "low-priority", "clear-tag":
		tag := map[string]string{"favourite": tagFavourite, "low-priority": tagLow, "clear-tag": ""}[id]
		m, cmd := m.closeOverlay()
		if db := client.DB(); db != nil {
			if err := db.SetTag(conv, tag); err != nil {
				m.status = err.Error()
			}
		}
		m.reload()
		return m, cmd
	case "mutual":
		if m.activeRoom() {
			return m.openMembers("mutual", "Mutual rooms")
		}
		return m.chooseFind("mutual", conv)
	case "report":
		return m.ask("report", "Reason")
	case "save-message":
		msg, ok := m.selectedMessage()
		m, cmd := m.closeOverlay()
		if !ok {
			m.status = "no message selected"
			return m, cmd
		}
		if path, err := client.SaveMessage(msg); err != nil {
			m.status = err.Error()
		} else {
			m.status = "saved " + path
		}
		return m, cmd
	case "reply":
		return m.startReply()
	case "edit":
		return m.startEdit()
	case "react":
		return m.openEmoji()
	case "history":
		return m.run("loading history", "history loaded", func(ctx context.Context) error { return client.Backfill(ctx, conv) })
	case "presence-online", "presence-away", "presence-xa", "presence-dnd":
		show := strings.TrimPrefix(id, "presence-")
		if show == "online" {
			show = ""
		}
		_, status := client.CurrentPresence()
		return m.run("setting presence", "presence "+xmppclient.PresenceLabel(show), func(ctx context.Context) error {
			return client.SetPresence(ctx, show, status)
		})
	case "status-text":
		next, cmd := m.ask("status-text", "Status text")
		_, status := client.CurrentPresence()
		nm := next.(Model)
		nm.promptIn.SetValue(status)
		return nm, cmd
	case "upload":
		return m.ask("upload", "File path")
	case "verify", "distrust":
		if id == "verify" && m.activeRoom() {
			return m.openMembers("verify", "Verify")
		}
		trusted := id == "verify"
		ok := "verified " + conv
		if !trusted {
			ok = "distrusted " + conv
		}
		return m.run("updating trust", ok, func(ctx context.Context) error { return client.OMEMOSetTrust(ctx, conv, 0, trusted) })
	case "fingerprints":
		m, cmd := m.closeOverlay()
		direct := !m.activeRoom()
		return m, tea.Batch(cmd, func() tea.Msg {
			ctx := context.Background()
			local, err := client.OMEMOLocalFingerprint(ctx)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			items, ids := []string{"you  " + local}, []string{"self"}
			if direct && conv != "" {
				if fp, err := client.OMEMOContactFingerprint(ctx, conv, 0); err == nil {
					items, ids = append(items, localpart(conv)+"  "+fp), append(ids, conv)
				}
			}
			return pickList{kind: "info", title: "Fingerprints", items: items, ids: ids}
		})
	case "devices":
		m, cmd := m.closeOverlay()
		m.status = "loading devices"
		return m, tea.Batch(cmd, func() tea.Msg {
			devices, err := client.OMEMOListDevices(context.Background(), conv)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			items := make([]string, len(devices))
			ids := make([]string, len(devices))
			for i, d := range devices {
				items[i] = fmt.Sprintf("device %d", d)
				ids[i] = fmt.Sprint(d)
			}
			return pickList{kind: "info", title: "Devices", items: items, ids: ids}
		})
	case "omemo-require":
		m, _ := m.closeOverlay()
		next := !client.OMEMOIsRequired(conv)
		if err := client.OMEMOSetRequired(conv, next); err != nil {
			m.status = err.Error()
		} else if next {
			m.status = "OMEMO required with " + conv
		} else {
			m.status = "OMEMO optional with " + conv
		}
		m.reload()
		return m, nil
	case "omemo-regenerate":
		return m.ask("omemo-regenerate", "Type yes to replace your OMEMO keys")
	case "ox-fingerprint":
		m, _ := m.closeOverlay()
		if fp, err := client.OXFingerprint(); err != nil {
			m.status = err.Error()
		} else {
			m.status = "OX " + fp
		}
		return m, nil
	case "ox-publish":
		return m.run("publishing OX key", "OX key published", client.OXPublish)
	case "ox-fetch-peer":
		return m.run("fetching OX key", "OX key fetched for "+conv, func(ctx context.Context) error { return client.OXFetchPeer(ctx, conv) })
	case "ox-prefer":
		m, _ := m.closeOverlay()
		if err := client.OXSetPrefer(conv, true); err != nil {
			m.status = err.Error()
		} else {
			m.status = "OX preferred with " + conv
		}
		return m, nil
	case "ignore":
		if m.activeRoom() {
			return m.openMembers("ignore", "Ignore")
		}
		return m.run("ignoring", "ignored "+conv, func(ctx context.Context) error { return client.Block(ctx, conv) })
	case "unignore":
		var items, ids []string
		for j := range m.blocked {
			items, ids = append(items, j), append(ids, j)
		}
		return m.openPick(pickList{kind: "unignore", title: "Unignore", items: items, ids: ids}), nil
	case "search":
		return m.ask("search", "Search")
	case "about":
		m, _ := m.closeOverlay()
		m.overlay = overlayAbout
		return m, nil
	case "url-grabber":
		m, _ := m.closeOverlay()
		on, err := client.ToggleURLGrab(conv)
		switch {
		case err != nil:
			m.status = err.Error()
		case on:
			m.status = "url grabber on"
		default:
			m.status = "url grabber off"
		}
		return m, nil
	case "disconnect":
		m, _ := m.closeOverlay()
		m.manualDisconnect = true
		_ = client.Disconnect()
		m.status = "not connected"
		return m, nil
	case "set-subject":
		return m.ask("set-subject", "Subject")
	case "set-mood":
		return m.ask("set-mood", "Mood and optional text, e.g. happy coffee")
	case "clear-mood":
		return m.run("clearing mood", "mood cleared", func(ctx context.Context) error { return client.SetMood(ctx, "", "") })
	case "fetch-mood":
		m, cmd := m.closeOverlay()
		return m, tea.Batch(cmd, func() tea.Msg {
			mood, text, err := client.FetchMood(context.Background(), conv)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			line := localpart(conv) + " is " + mood
			if text != "" {
				line += " · " + text
			}
			return xmppEvent{Type: xmppclient.EventStatus, Message: line}
		})
	case "bookmark-room":
		name := displayLabel(Chat{JID: conv})
		if c, ok := m.activeChat(); ok {
			name = chatLabel(c)
		}
		return m.run("bookmarking", "bookmarked "+conv, func(ctx context.Context) error {
			return client.PublishBookmark(ctx, conv, name, client.RoomNick(conv), true)
		})
	case "remove-bookmark":
		return m.run("removing bookmark", "bookmark removed", func(ctx context.Context) error { return client.DeleteBookmark(ctx, conv) })
	case "list-bookmarks":
		m, cmd := m.closeOverlay()
		return m, tea.Batch(cmd, func() tea.Msg {
			list, err := client.FetchBookmarks(context.Background())
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			items := make([]string, len(list))
			ids := make([]string, len(list))
			for i, b := range list {
				items[i] = b.JID
				if b.Name != "" {
					items[i] = b.Name + "  " + b.JID
				}
				if b.Autojoin {
					items[i] += " · autojoin"
				}
				ids[i] = b.JID
			}
			return pickList{kind: "bookmark", title: "Bookmarks", items: items, ids: ids}
		})
	case "list-adhoc":
		domain := domainOf(client.Self())
		m, cmd := m.closeOverlay()
		return m, tea.Batch(cmd, func() tea.Msg {
			cmds, err := client.FetchAdHocCommands(context.Background(), domain)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			items := make([]string, len(cmds))
			ids := make([]string, len(cmds))
			for i, c := range cmds {
				items[i] = c.Node
				if c.Name != "" {
					items[i] = c.Name + "  " + c.Node
				}
				ids[i] = c.Node
			}
			return pickList{kind: "adhoc", title: "Ad-hoc commands", items: items, ids: ids}
		})
	case "run-adhoc":
		return m.ask("run-adhoc", "Command node")
	case "fetch-avatar":
		return m.run("fetching avatar", "avatar saved to "+storage.AvatarPath(conv), func(ctx context.Context) error {
			_, err := client.FetchAvatar(ctx, conv)
			return err
		})
	case "last-activity":
		m, cmd := m.closeOverlay()
		return m, tea.Batch(cmd, func() tea.Msg {
			r, err := client.QueryLastActivity(context.Background(), conv)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			return xmppEvent{Type: xmppclient.EventStatus, Message: localpart(conv) + " · " + xmppclient.FormatLastActivity(r)}
		})
	case "send-attention":
		return m.run("sending attention", "attention sent to "+conv, func(ctx context.Context) error { return client.SendAttention(ctx, conv) })
	case "toggle-left":
		m, _ := m.closeOverlay()
		return m.toggleLeft(), nil
	case "toggle-right":
		m, _ := m.closeOverlay()
		return m.toggleRight(), nil
	case "quit":
		return m, tea.Quit
	case "reload":
		m, _ := m.closeOverlay()
		m.status = "reloaded"
		return m, tea.Sequence(func() tea.Msg { return tea.ClearScreen() }, tea.WindowSize())
	default:
		return m.closeOverlay()
	}
}

func (m Model) submitAction(value string) (tea.Model, tea.Cmd) {
	action := m.action
	client, conv := m.client, m.activeID
	switch action {
	case "invite":
		return m.run("inviting", "invited "+value, func(ctx context.Context) error { return client.InviteToRoom(ctx, conv, value, "") })
	case "status-text":
		show, _ := client.CurrentPresence()
		return m.run("setting status", "status updated", func(ctx context.Context) error { return client.SetPresence(ctx, show, value) })
	case "upload":
		return m.run("uploading", "uploaded", func(ctx context.Context) error { return client.UploadFile(ctx, conv, value) })
	case "omemo-regenerate":
		if !strings.EqualFold(value, "yes") {
			m, cmd := m.closeOverlay()
			m.status = "OMEMO keys kept"
			return m, cmd
		}
		return m.run("regenerating OMEMO keys", "OMEMO keys regenerated", client.OMEMORegenerateKeys)
	case "search":
		m, cmd := m.closeOverlay()
		db := client.DB()
		if db == nil {
			return m, cmd
		}
		hits, err := db.Search(conv, value, 50)
		if err != nil {
			m.status = err.Error()
			return m, cmd
		}
		items := make([]string, len(hits))
		ids := make([]string, len(hits))
		for i, hit := range hits {
			items[i] = m.senderLabel(hit) + ": " + oneLine(hit.Body, 60)
			ids[i] = hit.ID
		}
		return m.openPick(pickList{kind: "search", title: "Search", items: items, ids: ids}), cmd
	case "set-subject":
		return m.run("setting subject", "subject set", func(ctx context.Context) error { return client.SetRoomSubject(ctx, conv, value) })
	case "create":
		m, cmd := m.closeOverlay()
		m.status = "creating"
		return m, tea.Batch(cmd, func() tea.Msg {
			room, err := client.CreateRoom(context.Background(), value)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			return joined{jid: room}
		})
	case "direct":
		m, cmd := m.closeOverlay()
		m.status = "opening"
		return m, tea.Batch(cmd, func() tea.Msg {
			bare, err := client.AddContact(context.Background(), value)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			return joined{jid: bare}
		})
	case "report":
		msg, ok := m.selectedMessage()
		if !ok {
			return m.closeOverlay()
		}
		who, by := msg.Sender, ""
		if msg.MUC {
			by = conv
			if real := m.realJIDOf(msg.Sender); real != "" {
				who = real
			}
		} else {
			by = client.Self()
		}
		stanzaID := msg.StanzaID
		return m.run("reporting", "report sent", func(ctx context.Context) error { return client.Report(ctx, who, stanzaID, by, value) })
	case "set-mood":
		mood, text := value, ""
		if i := strings.IndexAny(value, " \t"); i > 0 {
			mood, text = value[:i], strings.TrimSpace(value[i:])
		}
		return m.run("setting mood", "mood published", func(ctx context.Context) error { return client.SetMood(ctx, mood, text) })
	case "run-adhoc":
		domain := domainOf(client.Self())
		m, cmd := m.closeOverlay()
		return m, tea.Batch(cmd, func() tea.Msg {
			out, err := client.ExecuteAdHoc(context.Background(), domain, value)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			return xmppEvent{Type: xmppclient.EventStatus, Message: out}
		})
	default:
		return m.closeOverlay()
	}
}

func (m Model) chooseFind(kind, id string) (tea.Model, tea.Cmd) {
	client := m.client
	switch kind {
	case "react":
		msg, ok := m.selectedMessage()
		if !ok {
			return m.closeOverlay()
		}
		conv := m.activeID
		return m.run("reacting", m.client.StatusLine(), func(ctx context.Context) error {
			return client.ToggleReaction(ctx, conv, msg, id)
		})
	case "kick":
		nick := id[strings.LastIndexByte(id, '/')+1:]
		room := m.activeID
		return m.run("kicking", "kicked "+nick, func(ctx context.Context) error { return client.Kick(ctx, room, nick, "") })
	case "ban":
		target, room := m.realJIDOf(id), m.activeID
		return m.run("banning", "banned "+target, func(ctx context.Context) error { return client.Ban(ctx, room, target, "") })
	case "verify":
		target := m.realJIDOf(id)
		if target == "" {
			m, cmd := m.closeOverlay()
			m.status = "this room hides that person's JID"
			return m, cmd
		}
		return m.run("updating trust", "verified "+target, func(ctx context.Context) error { return client.OMEMOSetTrust(ctx, target, 0, true) })
	case "mutual":
		target := m.realJIDOf(id)
		m, cmd := m.closeOverlay()
		if target == "" {
			m.status = "this room hides that person's JID"
			return m, cmd
		}
		var items, ids []string
		for _, room := range client.SharedRooms(target) {
			label := localpart(room)
			for _, c := range m.chats {
				if c.JID == room {
					label = chatLabel(c)
				}
			}
			items, ids = append(items, label), append(ids, room)
		}
		return m.openPick(pickList{kind: "mutual", title: "Mutual rooms", items: items, ids: ids}), cmd
	case "ignore":
		target := m.realJIDOf(id)
		if target == "" {
			m, cmd := m.closeOverlay()
			m.status = "this room hides that person's JID"
			return m, cmd
		}
		return m.run("ignoring", "ignored "+target, func(ctx context.Context) error { return client.Block(ctx, target) })
	default:
		return m.closeOverlay()
	}
}

func (m Model) choosePick(kind, id string) (tea.Model, tea.Cmd) {
	client := m.client
	switch kind {
	case "unignore":
		return m.run("unignoring", "unignored "+id, func(ctx context.Context) error { return client.Unblock(ctx, id) })
	case "search":
		m, cmd := m.closeOverlay()
		if m.selectMessage(id) {
			m.status = "selected"
		} else {
			m.status = "not in the loaded messages"
		}
		return m, cmd
	case "bookmark":
		m, cmd := m.closeOverlay()
		m.status = "joining"
		return m, tea.Batch(cmd, m.joinCmd(id))
	case "mutual":
		m, cmd := m.closeOverlay()
		m.activeID = id
		m.reload()
		return m, cmd
	case "adhoc":
		domain := domainOf(client.Self())
		m, cmd := m.closeOverlay()
		return m, tea.Batch(cmd, func() tea.Msg {
			out, err := client.ExecuteAdHoc(context.Background(), domain, id)
			if err != nil {
				return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
			}
			return xmppEvent{Type: xmppclient.EventStatus, Message: out}
		})
	default:
		return m.closeOverlay()
	}
}

// realJIDOf maps a member id to a bare JID that blocking can use.
func (m Model) realJIDOf(id string) string {
	for _, mem := range m.members {
		if mem.ID == id && mem.RealJID != "" {
			return bareJID(mem.RealJID)
		}
	}
	if !strings.Contains(id, "/") {
		return id
	}
	return ""
}

func domainOf(jid string) string {
	jid = bareJID(jid)
	if at := strings.IndexByte(jid, '@'); at >= 0 {
		return jid[at+1:]
	}
	return jid
}
