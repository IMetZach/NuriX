// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package mcp is the stdio Model Context Protocol server.
// The SDK is github.com/modelcontextprotocol/go-sdk (Apache-2.0, residual MIT).
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMetZach/NuriX/internal/config"
	"github.com/IMetZach/NuriX/internal/xmpp"
)

// ErrDisabled means a headless launch was asked for while [mcp] enabled is false.
var ErrDisabled = errors.New("MCP is disabled")

// Check reports whether a headless launch may start. A false result is the
// reason a headless process exits before the terminal UI.
func Check(enabled bool) error {
	if !enabled {
		return ErrDisabled
	}
	return nil
}

type bridge struct {
	client  *xmppclient.Client
	account config.Account
}

// Serve speaks MCP on stdin and stdout until ctx ends. Logs stay with logger.
func Serve(ctx context.Context, client *xmppclient.Client, account config.Account, version string, logger *slog.Logger) error {
	if version == "" {
		version = "unknown"
	}
	b := &bridge{client: client, account: account}
	server := mcp.NewServer(&mcp.Implementation{Name: "nurix", Version: version}, &mcp.ServerOptions{
		Logger:       logger,
		Instructions: "NuriX local XMPP tools. The password for login is an argument and is not written to config.toml.",
	})
	b.register(server)
	return server.Run(ctx, &mcp.StdioTransport{})
}

func (b *bridge) register(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: "status", Description: "Account JID, bound resource, and whether the XMPP session is connected."}, b.status)
	mcp.AddTool(server, &mcp.Tool{Name: "list_chats", Description: "Contacts and joined rooms: JID, label, room, and encrypted."}, b.listChats)
	mcp.AddTool(server, &mcp.Tool{Name: "list_messages", Description: "Recent messages in one chat."}, b.listMessages)
	mcp.AddTool(server, &mcp.Tool{Name: "list_members", Description: "Occupants of a joined room, or the contact and you in a direct chat."}, b.listMembers)
	mcp.AddTool(server, &mcp.Tool{Name: "send_message", Description: "Send a chat message, or a groupchat message to a joined room. A body starting with /me is an action."}, b.sendMessage)
	mcp.AddTool(server, &mcp.Tool{Name: "join_room", Description: "Join a MUC room, room@service with an optional /nick."}, b.joinRoom)
	mcp.AddTool(server, &mcp.Tool{Name: "leave_room", Description: "Leave a joined MUC room."}, b.leaveRoom)
	mcp.AddTool(server, &mcp.Tool{Name: "login", Description: "Connect with a password. The password is not written to config.toml."}, b.login)
}

type statusOut struct {
	JID       string `json:"jid"`
	Resource  string `json:"resource"`
	Connected bool   `json:"connected"`
}

func (b *bridge) status(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, statusOut, error) {
	out := statusOut{JID: b.account.JID, Connected: b.client.Connected()}
	if full := b.client.LocalJID(); full != "" {
		if i := strings.IndexByte(full, '/'); i >= 0 {
			out.JID, out.Resource = full[:i], full[i+1:]
		}
	}
	return textResult(out), out, nil
}

type chatView struct {
	JID       string `json:"jid"`
	Label     string `json:"label"`
	Room      bool   `json:"room"`
	Encrypted bool   `json:"encrypted"`
}

type chatsOut struct {
	Chats []chatView `json:"chats"`
}

func (b *bridge) listChats(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, chatsOut, error) {
	out := chatsOut{Chats: b.chats()}
	return textResult(out), out, nil
}

// chats lists the live roster and joined rooms, then direct chats the store
// knows that are not on the roster.
func (b *bridge) chats() []chatView {
	db := b.client.DB()
	self := b.client.Self()
	seen := map[string]bool{}
	var out []chatView
	add := func(jid, name string, room bool) {
		if jid == "" || jid == self || seen[jid] {
			return
		}
		seen[jid] = true
		label := strings.TrimSpace(name)
		if label == "" || label == jid {
			label = jid
			if db != nil {
				label = db.ChatName(jid)
			}
		}
		v := chatView{JID: jid, Label: label, Room: room}
		if !room {
			v.Encrypted = b.client.WouldEncrypt(jid)
		}
		out = append(out, v)
	}
	for _, item := range b.client.Roster() {
		add(item.JID, item.Name, item.IsRoom)
	}
	if db != nil {
		if stored, err := db.Chats(); err == nil {
			for _, c := range stored {
				if !c.Room && c.LastActivity > 0 {
					add(c.JID, c.Name, false)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Room != out[j].Room {
			return !out[i].Room
		}
		return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
	})
	return out
}

type chatIn struct {
	Chat string `json:"chat" jsonschema:"bare JID of a contact or a room"`
}

type messageView struct {
	ID        string `json:"id"`
	Sender    string `json:"sender"`
	Body      string `json:"body"`
	Out       bool   `json:"out"`
	Edited    bool   `json:"edited,omitempty"`
	Retracted bool   `json:"retracted,omitempty"`
	ReplyTo   string `json:"reply_to,omitempty"`
}

type messagesIn struct {
	Chat  string `json:"chat" jsonschema:"bare JID of a contact or a room"`
	Limit int    `json:"limit,omitempty" jsonschema:"how many recent messages, default 30"`
}

type messagesOut struct {
	Messages []messageView `json:"messages"`
}

func (b *bridge) listMessages(_ context.Context, _ *mcp.CallToolRequest, in messagesIn) (*mcp.CallToolResult, messagesOut, error) {
	if strings.TrimSpace(in.Chat) == "" {
		return toolErr[messagesOut](errors.New("chat required"))
	}
	db := b.client.DB()
	if db == nil {
		return toolErr[messagesOut](errors.New("no message store"))
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	msgs, err := db.Messages(in.Chat, limit)
	if err != nil {
		return toolErr[messagesOut](err)
	}
	out := messagesOut{Messages: make([]messageView, 0, len(msgs))}
	for _, m := range msgs {
		out.Messages = append(out.Messages, messageView{
			ID: m.ID, Sender: m.Sender, Body: m.Body, Out: m.Out,
			Edited: m.Edited, Retracted: m.Retracted, ReplyTo: m.ReplyTo,
		})
	}
	return textResult(out), out, nil
}

type memberView struct {
	Nick    string `json:"nick,omitempty"`
	JID     string `json:"jid,omitempty"`
	Role    string `json:"role,omitempty"`
	Present bool   `json:"present"`
}

type membersOut struct {
	Members []memberView `json:"members"`
}

func (b *bridge) listMembers(_ context.Context, _ *mcp.CallToolRequest, in chatIn) (*mcp.CallToolResult, membersOut, error) {
	if strings.TrimSpace(in.Chat) == "" {
		return toolErr[membersOut](errors.New("chat required"))
	}
	var out membersOut
	if b.client.IsJoinedRoom(in.Chat) {
		for _, o := range b.client.RoomOccupants(in.Chat) {
			out.Members = append(out.Members, memberView{Nick: o.Nick, JID: o.RealJID, Role: o.Role, Present: o.Available})
		}
		return textResult(out), out, nil
	}
	present := false
	for _, item := range b.client.Roster() {
		if item.JID == in.Chat {
			present = item.Presence != "unavailable" && item.Presence != ""
		}
	}
	out.Members = append(out.Members, memberView{JID: in.Chat, Present: present})
	if self := b.client.Self(); self != "" {
		out.Members = append(out.Members, memberView{JID: self, Present: b.client.Connected()})
	}
	return textResult(out), out, nil
}

type sendIn struct {
	Chat string `json:"chat" jsonschema:"bare JID of a contact or a joined room"`
	Body string `json:"body" jsonschema:"message text"`
}

type chatOut struct {
	Chat string `json:"chat"`
}

func (b *bridge) sendMessage(ctx context.Context, _ *mcp.CallToolRequest, in sendIn) (*mcp.CallToolResult, chatOut, error) {
	if strings.TrimSpace(in.Chat) == "" || strings.TrimSpace(in.Body) == "" {
		return toolErr[chatOut](errors.New("chat and body required"))
	}
	if err := b.client.SendChat(ctx, in.Chat, in.Body); err != nil {
		return toolErr[chatOut](err)
	}
	out := chatOut{Chat: in.Chat}
	return textResult(out), out, nil
}

type joinIn struct {
	Room string `json:"room" jsonschema:"room@service, optionally /nick"`
}

func (b *bridge) joinRoom(ctx context.Context, _ *mcp.CallToolRequest, in joinIn) (*mcp.CallToolResult, chatOut, error) {
	room, nick := strings.TrimSpace(in.Room), ""
	if i := strings.LastIndex(room, "/"); i > 0 {
		room, nick = room[:i], room[i+1:]
	}
	if room == "" {
		return toolErr[chatOut](errors.New("room required"))
	}
	if err := b.client.JoinRoom(ctx, room, nick); err != nil {
		return toolErr[chatOut](err)
	}
	out := chatOut{Chat: room}
	return textResult(out), out, nil
}

type roomIn struct {
	Room string `json:"room" jsonschema:"room@service"`
}

func (b *bridge) leaveRoom(ctx context.Context, _ *mcp.CallToolRequest, in roomIn) (*mcp.CallToolResult, chatOut, error) {
	if strings.TrimSpace(in.Room) == "" {
		return toolErr[chatOut](errors.New("room required"))
	}
	if err := b.client.LeaveRoom(ctx, in.Room); err != nil {
		return toolErr[chatOut](err)
	}
	out := chatOut{Chat: in.Room}
	return textResult(out), out, nil
}

type loginIn struct {
	Password string `json:"password" jsonschema:"password; not stored in config.toml"`
}

func (b *bridge) login(ctx context.Context, _ *mcp.CallToolRequest, in loginIn) (*mcp.CallToolResult, statusOut, error) {
	if in.Password == "" {
		return toolErr[statusOut](errors.New("password required"))
	}
	if strings.TrimSpace(b.account.JID) == "" {
		return toolErr[statusOut](errors.New("account jid required in config.toml"))
	}
	if !b.client.Connected() {
		// The session outlives this call, so it does not take the request context.
		if err := b.client.Connect(context.Background(), b.account.JID, in.Password, b.account.Resource); err != nil {
			return toolErr[statusOut](err)
		}
	}
	return b.status(ctx, nil, struct{}{})
}

func textResult(out any) *mcp.CallToolResult {
	raw, err := json.Marshal(out)
	if err != nil {
		raw = []byte("{}")
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}
}

func toolErr[Out any](err error) (*mcp.CallToolResult, Out, error) {
	var zero Out
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}, zero, nil
}
