// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var urlPattern = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"']+`)

// UseURLGrabber sets the default for chats that have no explicit choice.
func (c *Client) UseURLGrabber(on bool) {
	c.grabMu.Lock()
	c.urlGrabDefault = on
	c.grabMu.Unlock()
}

// Grabbing reports whether this chat appends URLs. An explicit choice wins
// over the config default.
func (c *Client) Grabbing(conv string) bool {
	if conv == "" {
		return false
	}
	if db := c.DB(); db != nil {
		if on, found, err := db.URLGrab(conv); err == nil && found {
			return on
		}
	}
	c.grabMu.Lock()
	defer c.grabMu.Unlock()
	return c.urlGrabDefault
}

// ToggleURLGrab flips the explicit choice for one chat and returns the new state.
func (c *Client) ToggleURLGrab(conv string) (bool, error) {
	if conv == "" {
		return false, errors.New("no chat open")
	}
	db := c.DB()
	if db == nil {
		return false, errors.New("no message store")
	}
	next := !c.Grabbing(conv)
	if err := db.SetURLGrab(conv, next); err != nil {
		return false, err
	}
	return next, nil
}

func (c *Client) grabURLs(conv, label, body string) {
	if conv == "" || strings.TrimSpace(body) == "" || !c.Grabbing(conv) {
		return
	}
	found := ExtractURLs(body)
	if len(found) == 0 {
		return
	}
	if err := c.appendGrabbed(conv, label, found); err != nil {
		c.log.Info("url grabber", "err", err)
	}
}

func (c *Client) appendGrabbed(conv, label string, urls []string) error {
	dir, err := c.grabDirectory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	stem, err := c.grabStem(conv, label, dir)
	if err != nil {
		return err
	}
	return appendNewURLs(filepath.Join(dir, stem+".txt"), urls)
}

func (c *Client) grabStem(conv, label, dir string) (string, error) {
	db := c.DB()
	if db == nil {
		return FileStem(label, conv), nil
	}
	if name, ok, err := db.URLFile(conv); err != nil {
		return "", err
	} else if ok && name != "" {
		return name, nil
	}
	owners, err := db.URLFileOwners()
	if err != nil {
		return "", err
	}
	stem := ChooseStem(label, conv, owners, func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name+".txt"))
		return err == nil
	})
	if err := db.SetURLFile(conv, stem); err != nil {
		return "", err
	}
	return stem, nil
}

// UseSaveDirs sets the URL grabber directory and the saved-message directory.
// An empty message directory uses the grabber directory. An empty grabber
// directory uses GrabDir.
func (c *Client) UseSaveDirs(grab, messages string) {
	c.grabMu.Lock()
	c.grabDir = strings.TrimSpace(grab)
	c.messageDir = strings.TrimSpace(messages)
	c.grabMu.Unlock()
}

func (c *Client) grabDirectory() (string, error) {
	c.grabMu.Lock()
	dir := c.grabDir
	c.grabMu.Unlock()
	if dir != "" {
		return dir, nil
	}
	return GrabDir()
}

func (c *Client) messageDirectory() (string, error) {
	c.grabMu.Lock()
	dir := c.messageDir
	if dir == "" {
		dir = c.grabDir
	}
	c.grabMu.Unlock()
	if dir != "" {
		return dir, nil
	}
	return GrabDir()
}

// GrabDir is $HOME/NuriNet/NuriX.
func GrabDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "NuriNet", "NuriX"), nil
}

// ResolveDir expands a configured directory. Empty uses GrabDir. A leading
// ~ is the home directory. A relative path is inside the home directory.
func ResolveDir(custom string) (string, error) {
	custom = strings.TrimSpace(custom)
	if custom == "" {
		return GrabDir()
	}
	if custom == "~" || strings.HasPrefix(custom, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if custom == "~" {
			return home, nil
		}
		return filepath.Clean(filepath.Join(home, custom[2:])), nil
	}
	if filepath.IsAbs(custom) {
		return filepath.Clean(custom), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Clean(filepath.Join(home, custom)), nil
}

// ExtractURLs returns http and https URLs in the order they appear.
func ExtractURLs(body string) []string {
	raw := urlPattern.FindAllString(body, -1)
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		item = strings.TrimRight(item, ".,;:!?)]}")
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

// FileStem is a single path segment for a chat name.
func FileStem(label, conv string) string {
	stem := sanitizeStem(label)
	if stem == "" || stem == "." || stem == ".." {
		stem = sanitizeStem(conv)
	}
	if stem == "" {
		return "chat"
	}
	return stem
}

// ChooseStem picks the file stem for a chat. An existing assignment is kept.
// A stem already used by another chat, or a file this chat does not own, gains the JID.
func ChooseStem(label, conv string, owned map[string]string, exists func(string) bool) string {
	for name, owner := range owned {
		if owner == conv && name != "" {
			return name
		}
	}
	stem := FileStem(label, conv)
	owner, taken := owned[stem]
	if (taken && owner != conv) || (!taken && exists != nil && exists(stem)) {
		extra := sanitizeStem(conv)
		if extra == "" {
			extra = "chat"
		}
		stem = stem + "-" + extra
	}
	return stem
}

func sanitizeStem(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:<>"|?*`, r) {
			b.WriteByte('-')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.Trim(b.String(), " .-")
	runes := []rune(out)
	if len(runes) > 80 {
		out = strings.TrimRight(string(runes[:80]), " .-")
	}
	if !utf8.ValidString(out) {
		return ""
	}
	return out
}

func appendNewURLs(path string, urls []string) error {
	seen := map[string]bool{}
	if raw, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				seen[line] = true
			}
		}
	}
	var fresh []string
	for _, item := range urls {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		fresh = append(fresh, item)
	}
	if len(fresh) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, item := range fresh {
		if _, err := f.WriteString(item + "\n"); err != nil {
			return err
		}
	}
	return nil
}
