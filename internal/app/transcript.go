// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"

	"github.com/IMetZach/NuriX/internal/command"
	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/ui"
)

type transcriptRow struct {
	msg  int
	text string
}

// transcript lays out the visible messages. sel is the selected message,
// drawn on the selection background.
func (m Model) transcript(width, sel int) []transcriptRow {
	visible := m.visibleMessages()
	if len(visible) == 0 {
		return nil
	}
	byRef := map[string]storage.Message{}
	for _, msg := range m.messages {
		byRef[msg.ID] = msg
		if msg.StanzaID != "" {
			byRef[msg.StanzaID] = msg
		}
	}
	readers := map[string][]string{}
	self := m.client.Self()
	for _, mk := range m.markers {
		if mk.Sender == self {
			continue
		}
		readers[mk.ID] = append(readers[mk.ID], m.labelFor(mk.Sender))
	}
	contentW := width - 2
	if contentW < 1 {
		contentW = width
	}
	var out []transcriptRow
	for i, msg := range visible {
		base := m.styles.Room
		if i == sel {
			base = m.styles.Selected
		}
		label := m.senderLabel(msg)
		labelStyle := base.Foreground(ui.NickColor(m.colorKey(msg)))
		if msg.Mention {
			labelStyle = m.styles.Mention.Background(base.GetBackground())
		}
		body := msg.Body
		emote := strings.HasPrefix(body, "/me ")
		var head string
		if emote {
			body = strings.TrimPrefix(body, "/me ")
			head = base.Render("* ") + labelStyle.Render(label)
		} else {
			head = labelStyle.Render(label) + base.Render(":")
		}
		if msg.ReplyTo != "" {
			parent := byRef[msg.ReplyTo]
			head += base.Render(" " + quoteLead(m.senderLabel(parent), parent.Body))
		}
		prose := func(s string) string { return base.Render(s) }
		if m.cfg.UI.MessageStyle {
			prose = func(s string) string { return ui.StyleMessage(s, base) }
		}
		if msg.Retracted {
			body = "[retracted]"
			prose = func(s string) string { return m.styles.Dim.Background(base.GetBackground()).Render(s) }
		}
		lines := ui.Layout(head, body, contentW, prose)
		suffix := ""
		if msg.Edited {
			suffix += " (edited)"
		}
		if msg.LocalPath != "" {
			suffix += " (" + msg.LocalPath + ")"
		}
		suffix += reactionSuffix(m.reactionCounts(msg)) + receiptSuffix(readers[msg.ID])
		lines = addSuffix(lines, suffix)
		for _, line := range lines {
			out = append(out, transcriptRow{msg: i, text: line})
		}
	}
	return out
}

// senderLabel is the name drawn before a message: the room nick, the roster
// name of a contact, or your own localpart.
func (m Model) senderLabel(msg storage.Message) string {
	if msg.Sender == "" && msg.Nick == "" {
		return ""
	}
	if msg.MUC {
		if msg.Nick != "" {
			return msg.Nick
		}
		if i := strings.LastIndexByte(msg.Sender, '/'); i >= 0 {
			return msg.Sender[i+1:]
		}
		return msg.Sender
	}
	if msg.Out {
		return localpart(m.client.Self())
	}
	return m.labelFor(msg.Sender)
}

func (m Model) labelFor(jid string) string {
	for _, c := range m.chats {
		if c.JID == bareJID(jid) {
			return chatLabel(c)
		}
	}
	if strings.Contains(jid, "/") && strings.HasPrefix(jid, m.activeID+"/") {
		return strings.TrimPrefix(jid, m.activeID+"/")
	}
	return localpart(jid)
}

func (m Model) colorKey(msg storage.Message) string {
	if msg.MUC {
		return m.senderLabel(msg)
	}
	if msg.Out {
		return m.client.Self()
	}
	return msg.Sender
}

func (m Model) reactionCounts(msg storage.Message) []reactionCount {
	counts := map[string]int{}
	var order []string
	for _, r := range m.reactions {
		if r.Target != msg.ID && (msg.StanzaID == "" || r.Target != msg.StanzaID) {
			continue
		}
		if counts[r.Emoji] == 0 {
			order = append(order, r.Emoji)
		}
		counts[r.Emoji]++
	}
	out := make([]reactionCount, len(order))
	for i, key := range order {
		out[i] = reactionCount{Key: key, N: counts[key]}
	}
	return out
}

type reactionCount struct {
	Key string
	N   int
}

// reactionSuffix is the count list appended to a message line.
func reactionSuffix(counts []reactionCount) string {
	if len(counts) == 0 {
		return ""
	}
	parts := make([]string, len(counts))
	for i, c := range counts {
		parts[i] = c.Key + " " + itoa(c.N)
	}
	return "  " + strings.Join(parts, "  ")
}

// receiptSuffix is the displayed marker appended to a message line.
func receiptSuffix(names []string) string {
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return " · read by " + strings.Join(names, ", ")
}

// quoteLead is the start of a reply line.
func quoteLead(parentLabel, parentBody string) string {
	snippet := oneLine(strings.TrimPrefix(parentBody, "/me "), 40)
	switch {
	case parentLabel == "" && snippet == "":
		return "↩"
	case parentLabel == "":
		return "↩ " + snippet + " —"
	case snippet == "":
		return "↩ " + parentLabel + " —"
	default:
		return "↩ " + parentLabel + ": " + snippet + " —"
	}
}

func oneLine(text string, max int) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	if max > 0 && len([]rune(text)) > max {
		return string([]rune(text)[:max]) + "…"
	}
	return text
}

func addSuffix(rows []string, suffix string) []string {
	if suffix == "" {
		return rows
	}
	if len(rows) == 0 {
		return []string{strings.TrimSpace(suffix)}
	}
	last := rows[len(rows)-1]
	if ui.IsFrame(last) {
		return append(rows, strings.TrimSpace(suffix))
	}
	rows[len(rows)-1] = last + suffix
	return rows
}

func (m Model) overlayView() string {
	switch m.overlay {
	case overlayHelp:
		return m.helpBox()
	case overlayPalette:
		return m.listBox("Commands", m.paletteIn, commandTitles(m.commands), m.picked)
	case overlaySwitch:
		return m.listBox("Jump", m.switchIn, chatTitles(m.switchHit), m.picked)
	case overlayPrompt:
		return m.promptBox()
	case overlayPick:
		return m.pickBox()
	case overlayAbout:
		return m.aboutBox()
	case overlayFind:
		return m.listBox(m.findTitle, m.findIn, m.findItems, m.picked)
	default:
		return ""
	}
}

func (m Model) helpBox() string {
	k := m.cfg.Keybindings
	lines := []string{
		"Keys",
		"",
		formatKeyLine(k.ToggleRoomList, "hide the left sidebar"),
		formatKeyLine(k.ToggleMembers, "hide the right sidebar"),
		formatKeyLine(k.CommandPalette, "command palette"),
		formatKeyLine(k.QuickSwitcher+"  cmd+k", "quick switcher"),
		formatKeyLine("?", "this help"),
		formatKeyLine("q", "quit"),
		formatKeyLine(k.NextRoom, "next chat"),
		formatKeyLine("j / k", "move in the chat list"),
		formatKeyLine(k.PrevMessage+" / "+k.NextMessage, "select a message"),
		formatKeyLine("[ / ]", "select a message, when the chat list is focused"),
		formatKeyLine(k.Reply, "reply to the selected message"),
		formatKeyLine(k.Edit, "edit the selected message"),
		formatKeyLine(k.React, "react to the selected message"),
		formatKeyLine(k.Redact, "retract the selected message"),
		formatKeyLine("enter", "open a chat, or send"),
	}
	for _, id := range command.IDs {
		chord := k.Commands[id]
		if chord == "" {
			continue
		}
		title := id
		if cmd, ok := m.registry.Get(id); ok && cmd.Title != "" {
			title = cmd.Title
		}
		lines = append(lines, formatKeyLine(chord, title))
	}
	lines = append(lines,
		"",
		"A cyan diamond marks an encrypted chat. A yellow diamond marks a favourite.",
		"OMEMO and OX live in the palette.",
		"",
		"Esc closes this overlay.",
	)
	return m.styles.Overlay.Width(52).Render(strings.Join(lines, "\n"))
}

func (m Model) promptBox() string {
	title := m.promptIn.Placeholder
	in := m.promptIn
	in.Width = 46
	body := title + "\n\n" + in.View() + "\n\nEnter to continue · Esc to cancel"
	return m.styles.Overlay.Width(52).Render(body)
}

func (m Model) aboutBox() string {
	lines := []string{
		"NuriX",
		Version(),
		"https://github.com/IMetZach/NuriX",
		"GPL-3.0-or-later",
	}
	return m.styles.Overlay.Render(strings.Join(lines, "\n"))
}

func (m Model) listBox(title string, input textinput.Model, items []string, picked int) string {
	in := input
	in.Width = 46
	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString(in.View())
	b.WriteString("\n\n")
	if len(items) == 0 {
		b.WriteString(m.styles.Dim.Render("nothing matches"))
	}
	limit := len(items)
	if limit > 10 {
		limit = 10
	}
	start := 0
	if picked >= limit {
		start = picked - limit + 1
	}
	for i := start; i < len(items) && i < start+limit; i++ {
		line := ui.Fit(items[i], 46)
		if i == picked {
			line = m.styles.OverlayOn.Render(line)
		}
		b.WriteByte('\n')
		b.WriteString(line)
	}
	b.WriteString("\n\nEsc closes")
	return m.styles.Overlay.Width(52).Render(b.String())
}

func (m Model) pickBox() string {
	var b strings.Builder
	b.WriteString(m.pickTitle)
	b.WriteString("\n\n")
	if len(m.pickItems) == 0 {
		b.WriteString(m.styles.Dim.Render("nothing to show"))
	}
	limit := len(m.pickItems)
	if limit > 10 {
		limit = 10
	}
	start := 0
	if m.picked >= limit {
		start = m.picked - limit + 1
	}
	for i := start; i < len(m.pickItems) && i < start+limit; i++ {
		line := ui.Fit(m.pickItems[i], 46)
		if i == m.picked {
			line = m.styles.OverlayOn.Render(line)
		}
		b.WriteByte('\n')
		b.WriteString(line)
	}
	b.WriteString("\n\nEnter selects · Esc closes")
	return m.styles.Overlay.Width(52).Render(b.String())
}

func commandTitles(cmds []command.Command) []string {
	out := make([]string, len(cmds))
	for i, c := range cmds {
		out[i] = c.Title
	}
	return out
}

func chatTitles(chats []Chat) []string {
	out := make([]string, len(chats))
	for i, c := range chats {
		out[i] = displayLabel(c)
	}
	return out
}
