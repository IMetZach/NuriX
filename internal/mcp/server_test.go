// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMetZach/NuriX/internal/config"
	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/xmpp"
)

func TestHeadlessDisabled(t *testing.T) {
	if err := Check(false); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err: %v", err)
	}
	if Check(true) != nil {
		t.Fatal("enabled check failed")
	}
}

func session(t *testing.T, client *xmppclient.Client) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	clientRead, serverWrite := io.Pipe()
	serverRead, clientWrite := io.Pipe()
	t.Cleanup(func() {
		clientRead.Close()
		serverWrite.Close()
		serverRead.Close()
		clientWrite.Close()
	})
	b := &bridge{client: client, account: config.Account{JID: "me@example.com"}}
	server := mcp.NewServer(&mcp.Implementation{Name: "nurix", Version: "test"}, nil)
	b.register(server)
	go func() {
		_ = server.Run(ctx, &mcp.IOTransport{Reader: serverRead, Writer: serverWrite})
	}()
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, &mcp.IOTransport{Reader: clientRead, Writer: clientWrite}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func call[T any](t *testing.T, s *mcp.ClientSession, name string, args any) (T, *mcp.CallToolResult) {
	t.Helper()
	var out T
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Content) == 0 {
		t.Fatalf("%s: empty result", name)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content: %T", res.Content[0])
	}
	if !res.IsError {
		if err := json.Unmarshal([]byte(text.Text), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out, res
}

func TestListChatsAndMessages(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "nurix.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_ = db.SetChatName("ada@example.com", "Ada", false)
	_ = db.UpsertMessage(storage.Message{Conv: "ada@example.com", ID: "m1", Sender: "ada@example.com", Body: "hello", Timestamp: 5})
	_ = db.TouchChat("ada@example.com", false, 5)
	client := xmppclient.New(nil)
	client.UseDB(db)
	s := session(t, client)

	chats, _ := call[chatsOut](t, s, "list_chats", nil)
	if len(chats.Chats) != 1 || chats.Chats[0].JID != "ada@example.com" || chats.Chats[0].Label != "Ada" || chats.Chats[0].Room {
		t.Fatalf("chats = %+v", chats)
	}
	msgs, _ := call[messagesOut](t, s, "list_messages", map[string]any{"chat": "ada@example.com"})
	if len(msgs.Messages) != 1 || msgs.Messages[0].Body != "hello" {
		t.Fatalf("messages = %+v", msgs)
	}
	st, _ := call[statusOut](t, s, "status", nil)
	if st.Connected || st.JID != "me@example.com" {
		t.Fatalf("status = %+v", st)
	}
	if _, res := call[chatOut](t, s, "send_message", map[string]any{"chat": "ada@example.com", "body": "hi"}); !res.IsError {
		t.Fatal("send while offline should be a tool error")
	}
}
