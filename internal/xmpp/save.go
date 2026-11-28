// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/IMetZach/NuriX/internal/storage"
)

// SaveMessage writes one message to <message id>.txt in the message directory.
// Saving the same message again replaces the file.
func (c *Client) SaveMessage(msg storage.Message) (string, error) {
	name, err := MessageFileName(msg.ID)
	if err != nil {
		return "", err
	}
	dir, err := c.messageDirectory()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(MessageText(msg)), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// MessageFileName is the message id plus .txt. A slash would leave the
// directory, so that id is refused.
func MessageFileName(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" || id == "." || id == ".." {
		return "", errors.New("message has no id")
	}
	if strings.ContainsAny(id, "/\\\x00") {
		return "", errors.New("message id is not a file name")
	}
	name := id + ".txt"
	if filepath.Base(name) != name {
		return "", errors.New("message id is not a file name")
	}
	return name, nil
}

// MessageText is the file body for a saved message.
func MessageText(msg storage.Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\nChat: %s\nMessage: %s\n", msg.Sender, msg.Conv, msg.ID)
	if msg.Timestamp > 0 {
		fmt.Fprintf(&b, "Time: %s\n", time.UnixMilli(msg.Timestamp).UTC().Format(time.RFC3339))
	}
	b.WriteByte('\n')
	b.WriteString(msg.Body)
	if !strings.HasSuffix(msg.Body, "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}
