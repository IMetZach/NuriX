// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/IMetZach/NuriX/internal/command"
	"github.com/IMetZach/NuriX/internal/storage"
	"github.com/IMetZach/NuriX/internal/xmpp"
)

func (m Model) visibleCommands() []command.Command {
	var out []command.Command
	for _, cmd := range m.registry.Filter(m.paletteIn.Value()) {
		if m.allow(cmd.ID) {
			out = append(out, cmd)
		}
	}
	return out
}

func (m Model) activeChat() (Chat, bool) {
	for _, c := range m.chats {
		if c.JID == m.activeID {
			return c, true
		}
	}
	return Chat{}, false
}

func (m Model) activeRoom() bool {
	c, ok := m.activeChat()
	return ok && c.Room
}

func (m Model) chatEncrypted() bool {
	c, ok := m.activeChat()
	return ok && c.Encrypted
}

func (m Model) urlGrabbing() bool {
	return m.activeID != "" && m.client.Grabbing(m.activeID)
}

func (m Model) visibleMessages() []storage.Message {
	var out []storage.Message
	for _, msg := range m.messages {
		if !msg.Out && msg.Sender != "" && m.blocked[bareJID(msg.Sender)] && !msg.MUC {
			continue
		}
		out = append(out, msg)
	}
	return out
}

func (m Model) messageIndex() int {
	visible := m.visibleMessages()
	if len(visible) == 0 {
		return 0
	}
	for i, msg := range visible {
		if msg.ID == m.selected {
			return i
		}
	}
	return len(visible) - 1
}

func (m Model) selectedMessage() (storage.Message, bool) {
	visible := m.visibleMessages()
	if len(visible) == 0 {
		return storage.Message{}, false
	}
	return visible[m.messageIndex()], true
}

func (m Model) moveMessage(delta int) Model {
	visible := m.visibleMessages()
	if len(visible) == 0 {
		return m
	}
	next := m.messageIndex() + delta
	if next < 0 {
		next = 0
	}
	if next >= len(visible) {
		next = len(visible) - 1
	}
	m.selected = visible[next].ID
	return m
}

func (m *Model) selectMessage(id string) bool {
	for _, msg := range m.visibleMessages() {
		if msg.ID == id {
			m.selected = id
			return true
		}
	}
	return false
}

// markRead clears the badge of the open chat and sends an XEP-0333 displayed
// marker for its newest incoming message.
func (m Model) markRead() (Model, tea.Cmd) {
	db := m.client.DB()
	if m.activeID != "" && db != nil {
		_ = db.ClearUnread(m.activeID)
		delete(m.unread, m.activeID)
	}
	if m.activeID == "" || len(m.messages) == 0 || !m.cfg.Features.Receipts {
		return m, nil
	}
	var last storage.Message
	for i := len(m.messages) - 1; i >= 0; i-- {
		if !m.messages[i].Out {
			last = m.messages[i]
			break
		}
	}
	if last.ID == "" || last.ID == m.readSent || strings.HasPrefix(last.ID, "nurix-") {
		return m, nil
	}
	m.readSent = last.ID
	conv, id, client := m.activeID, last.ID, m.client
	return m, func() tea.Msg {
		_ = client.SendDisplayed(context.Background(), conv, id)
		return nil
	}
}

// typingTimeout drops a typing notice when the person sends nothing newer.
const typingTimeout = 30 * time.Second

// pausedAfter is how long the composer may sit still before NuriX sends
// paused. XEP-0085 asks not to repeat composing, so it is sent once.
const pausedAfter = 5 * time.Second

func (m Model) armTyping() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return typingPulse{} })
}

// chatStateCmd sends an XEP-0085 chat state when typing notices are on.
func (m Model) chatStateCmd(conv, state string) tea.Cmd {
	if conv == "" || !m.cfg.Features.Typing {
		return nil
	}
	client := m.client
	return func() tea.Msg {
		_ = client.SendChatState(context.Background(), conv, state)
		return nil
	}
}

func (m Model) syncTyping(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	want := m.activeID != "" && strings.TrimSpace(m.input.Value()) != ""
	if want == m.typingOn {
		return m, cmd
	}
	if !want && !m.typingOn {
		return m, cmd
	}
	m.typingOn = want
	if want {
		return m, tea.Batch(cmd, m.chatStateCmd(m.activeID, "composing"), m.armTyping())
	}
	return m, tea.Batch(cmd, m.chatStateCmd(m.activeID, "active"))
}

func typingKey(cm xmppclient.ChatMessage) string {
	if cm.IsMUC {
		return cm.Nick
	}
	return cm.From
}

func (m *Model) noteChatState(st xmppclient.ChatStateEvent) {
	conv, who := st.Conv, st.Who
	if conv == "" {
		conv = st.From
	}
	if who == "" {
		who = st.From
	}
	if st.State == "composing" {
		if m.typing[conv] == nil {
			m.typing[conv] = map[string]time.Time{}
		}
		m.typing[conv][who] = time.Now()
		return
	}
	m.clearTyping(conv, who)
}

func (m *Model) clearTyping(conv, who string) {
	if m.typing[conv] != nil {
		delete(m.typing[conv], who)
	}
}

func (m Model) typingText() string {
	if m.activeID == "" {
		return ""
	}
	var names []string
	for who, at := range m.typing[m.activeID] {
		if time.Since(at) > typingTimeout {
			continue
		}
		if m.activeRoom() {
			if who == m.client.RoomNick(m.activeID) {
				continue
			}
			names = append(names, who)
			continue
		}
		names = append(names, m.labelFor(who))
	}
	sort.Strings(names)
	return typingLine(names)
}

// typingLine is the row above the composer.
func typingLine(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0] + " is typing"
	case 2:
		return names[0] + " and " + names[1] + " are typing"
	default:
		return names[0] + ", " + names[1] + ", and others are typing"
	}
}

func (m Model) presenceStyle(presence string) lipgloss.Style {
	color := m.theme.Foreground
	switch presence {
	case "available", "chat", "":
		color = m.theme.RosterActive
	case "away", "xa":
		color = m.theme.RosterAway
	case "dnd":
		color = m.theme.Magenta
	default:
		color = m.theme.RosterOffline
	}
	return lipgloss.NewStyle().Foreground(color).Background(m.theme.Background)
}

func (m Model) ask(action, title string) (tea.Model, tea.Cmd) {
	next, cmd := m.openPrompt(promptAction, title)
	nm := next.(Model)
	nm.action = action
	return nm, cmd
}

// run starts fn in the background and reports ok, or the error, on the status line.
func (m Model) run(status, ok string, fn func(context.Context) error) (tea.Model, tea.Cmd) {
	m, cmd := m.closeOverlay()
	m.status = status
	return m, tea.Batch(cmd, func() tea.Msg {
		if err := fn(context.Background()); err != nil {
			return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
		}
		return xmppEvent{Type: xmppclient.EventStatus, Message: ok}
	})
}

func (m Model) openMembers(kind, title string) (tea.Model, tea.Cmd) {
	var labels, ids []string
	for _, mem := range m.members {
		if mem.Self || mem.ID == "" {
			continue
		}
		label := mem.Label
		if mem.RealJID != "" && mem.RealJID != mem.Label {
			label += "  " + mem.RealJID
		}
		labels = append(labels, label)
		ids = append(ids, mem.ID)
	}
	return m.openFind(kind, title, labels, ids)
}

func (m Model) openFind(kind, title string, labels, ids []string) (tea.Model, tea.Cmd) {
	m.overlay = overlayFind
	m.findKind = kind
	m.findTitle = title
	m.findAll = labels
	m.findAllIDs = ids
	m.findIn.SetValue("")
	m.picked = 0
	m.applyFind("")
	return m, m.findIn.Focus()
}

func (m *Model) applyFind(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		m.findItems = append([]string(nil), m.findAll...)
		m.findIDs = append([]string(nil), m.findAllIDs...)
		return
	}
	q := strings.ToLower(query)
	m.findItems = m.findItems[:0]
	m.findIDs = m.findIDs[:0]
	for i, label := range m.findAll {
		id := ""
		if i < len(m.findAllIDs) {
			id = m.findAllIDs[i]
		}
		if strings.Contains(strings.ToLower(label), q) || strings.Contains(strings.ToLower(id), q) {
			m.findItems = append(m.findItems, label)
			m.findIDs = append(m.findIDs, id)
		}
	}
}

func (m Model) findKey(name string, key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch name {
	case "up":
		m.picked = move(m.picked, -1, len(m.findItems))
		return m, nil
	case "down":
		m.picked = move(m.picked, 1, len(m.findItems))
		return m, nil
	case "enter":
		if m.picked < 0 || m.picked >= len(m.findIDs) {
			return m, nil
		}
		return m.chooseFind(m.findKind, m.findIDs[m.picked])
	}
	var cmd tea.Cmd
	m.findIn, cmd = m.findIn.Update(key)
	m.applyFind(m.findIn.Value())
	if m.picked >= len(m.findItems) {
		m.picked = 0
	}
	return m, cmd
}

func (m Model) openPick(list pickList) Model {
	m.overlay = overlayPick
	m.pickKind = list.kind
	m.pickTitle = list.title
	m.pickItems = list.items
	m.pickIDs = list.ids
	m.picked = 0
	return m
}

func (m Model) pickKey(name string) (tea.Model, tea.Cmd) {
	switch name {
	case "up":
		m.picked = move(m.picked, -1, len(m.pickItems))
		return m, nil
	case "down":
		m.picked = move(m.picked, 1, len(m.pickItems))
		return m, nil
	case "enter":
		if m.picked < 0 || m.picked >= len(m.pickIDs) {
			return m, nil
		}
		return m.choosePick(m.pickKind, m.pickIDs[m.picked])
	default:
		return m, nil
	}
}

func (m Model) messageByID(id string) (storage.Message, bool) {
	if id == "" {
		return storage.Message{}, false
	}
	for _, msg := range m.messages {
		if msg.ID == id {
			return msg, true
		}
	}
	return storage.Message{}, false
}

// moderator reports whether you may moderate the open room.
func (m Model) moderator() bool {
	role, _ := m.client.RoomRole(m.activeID)
	return role == "moderator"
}

func (m Model) startReply() (tea.Model, tea.Cmd) {
	msg, ok := m.selectedMessage()
	m.overlay = overlayNone
	if !ok || msg.Retracted {
		m.status = "no message selected"
		return m, nil
	}
	m.replyTo = msg.ID
	m.editOf = ""
	m.input.Placeholder = "reply"
	return m.focusComposer()
}

func (m Model) startEdit() (tea.Model, tea.Cmd) {
	msg, ok := m.selectedMessage()
	m.overlay = overlayNone
	if !ok {
		m.status = "no message selected"
		return m, nil
	}
	if !msg.Out || msg.Retracted {
		m.status = "only your own message can be edited"
		return m, nil
	}
	m.editOf = msg.ID
	m.replyTo = ""
	m.input.Placeholder = "edit"
	m.input.SetValue(msg.Body)
	m.input.CursorEnd()
	return m.focusComposer()
}

func (m Model) openEmoji() (tea.Model, tea.Cmd) {
	if msg, ok := m.selectedMessage(); !ok || msg.Retracted {
		m.status = "no message selected"
		m.overlay = overlayNone
		return m, nil
	}
	labels, keys := emojiChoices("")
	return m.openFind("react", "React", labels, keys)
}

// redactSelected retracts your own message, or moderates someone else's
// when you moderate the room.
func (m Model) redactSelected() (tea.Model, tea.Cmd) {
	msg, ok := m.selectedMessage()
	if !ok || msg.Retracted {
		m, cmd := m.closeOverlay()
		m.status = "no message selected"
		return m, cmd
	}
	client, conv := m.client, m.activeID
	if msg.Out {
		return m.run("retracting", "retracted", func(ctx context.Context) error { return client.Retract(ctx, conv, msg) })
	}
	if m.activeRoom() && m.moderator() {
		return m.run("moderating", "moderated", func(ctx context.Context) error { return client.Moderate(ctx, conv, msg, "") })
	}
	m, cmd := m.closeOverlay()
	m.status = "only your own message can be retracted"
	return m, cmd
}
