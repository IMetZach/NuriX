// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var urlPattern = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"']+`)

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

// GrabDir is $HOME/NuriNet/NuriX.
func GrabDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "NuriNet", "NuriX"), nil
}

// ResolveGrabDir expands a configured directory. Empty uses GrabDir.
func ResolveGrabDir(custom string) (string, error) {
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

func (m Model) grabDirectory() (string, error) {
	return ResolveGrabDir(m.cfg.Paths.URLGrabber)
}

func (m Model) grabbing(jid string) bool {
	if jid == "" {
		return false
	}
	if m.store != nil {
		on, found, err := m.store.URLGrab(jid)
		if err == nil && found {
			return on
		}
	}
	return m.cfg.Features.URLGrabber
}

func (m *Model) noteGrab(jid, body string) {
	if jid == "" || strings.TrimSpace(body) == "" || !m.grabbing(jid) {
		return
	}
	found := ExtractURLs(body)
	if len(found) == 0 {
		return
	}
	dir, err := m.grabDirectory()
	if err != nil {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	label := jid
	for _, item := range m.roster {
		if item.JID == jid {
			label = displayName(item)
			break
		}
	}
	stem := fileStem(label, jid)
	path := filepath.Join(dir, stem+".txt")
	if err := appendNewURLs(path, found); err != nil && m.log != nil {
		m.log.Info("url grabber", "err", err)
	}
}

func fileStem(label, jid string) string {
	stem := sanitizeStem(label)
	if stem == "" || stem == "." || stem == ".." {
		stem = sanitizeStem(jid)
	}
	if stem == "" {
		return "chat"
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
			line = strings.TrimSpace(line)
			if line != "" {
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
