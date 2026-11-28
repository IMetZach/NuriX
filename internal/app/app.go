// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gitlab.com/nurinet/nurix/internal/command"
	"gitlab.com/nurinet/nurix/internal/config"
	"gitlab.com/nurinet/nurix/internal/storage"
	"gitlab.com/nurinet/nurix/internal/ui"
	"gitlab.com/nurinet/nurix/internal/xmpp"
)

type focus int

const (
	focusRooms focus = iota
	focusInput
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayHelp
	overlayPalette
	overlaySwitch
	overlayPrompt
	overlayPick
	overlayAbout
	overlayFind
)

type promptKind int

const (
	promptNone promptKind = iota
	promptJID
	promptPassword
	promptJoin
	promptAction
)

// member is one row of the right sidebar.
type member struct {
	ID       string
	Label    string
	Presence string
	RealJID  string
	Self     bool
}

// Model is the NuriX terminal UI. Its layout, keys, and overlays follow NuriMat.
type Model struct {
	cfg      config.Config
	theme    ui.Theme
	styles   ui.Styles
	registry *command.Registry
	client   *xmppclient.Client
	log      *slog.Logger

	width  int
	height int
	status string
	focus  focus

	chats     []Chat
	lines     []sideLine
	cursor    int
	activeID  string
	messages  []storage.Message
	members   []member
	markers   []storage.Marker
	reactions []storage.Reaction
	unread    map[string]storage.Unread
	blocked   map[string]bool
	typing    map[string]map[string]time.Time
	selected  string
	readSent  string
	replyTo   string
	editOf    string
	typingOn  bool
	lastKey   time.Time
	action    string
	pending   string

	input textinput.Model

	overlay    overlayKind
	prompt     promptKind
	promptIn   textinput.Model
	paletteIn  textinput.Model
	switchIn   textinput.Model
	commands   []command.Command
	picked     int
	switchHit  []Chat
	pickTitle  string
	pickKind   string
	pickItems  []string
	pickIDs    []string
	findIn     textinput.Model
	findKind   string
	findTitle  string
	findAll    []string
	findAllIDs []string
	findItems  []string
	findIDs    []string

	fetched          map[string]bool
	connected        bool
	manualDisconnect bool
	reconnectAttempt int
	pendingInvite    string
}

type connectResult struct{ err error }
type askPassword struct{}
type reconnectTick struct{}
type joined struct{ jid string }
type typingPulse struct{}
type typingExpired struct{}

type pickList struct {
	kind  string
	title string
	items []string
	ids   []string
}

// New builds the model and registers the palette.
func New(cfg config.Config, theme ui.Theme, client *xmppclient.Client, log *slog.Logger) Model {
	in := textinput.New()
	in.Placeholder = "message"
	in.CharLimit = 4000
	in.Width = 40
	in = styleComposer(in, theme)

	palette := textinput.New()
	palette.Placeholder = "Filter commands"
	palette.CharLimit = 200
	palette.Width = 40

	switcher := textinput.New()
	switcher.Placeholder = "Jump to a chat"
	switcher.CharLimit = 200
	switcher.Width = 40

	prompt := textinput.New()
	prompt.CharLimit = 1024
	prompt.Width = 48

	find := textinput.New()
	find.Placeholder = "Filter"
	find.CharLimit = 200
	find.Width = 40

	m := Model{
		cfg:       cfg,
		theme:     theme,
		styles:    ui.NewStyles(theme),
		registry:  command.NewRegistry(),
		client:    client,
		log:       log,
		status:    "not connected",
		focus:     focusRooms,
		input:     in,
		paletteIn: palette,
		switchIn:  switcher,
		promptIn:  prompt,
		findIn:    find,
		typing:    map[string]map[string]time.Time{},
		blocked:   map[string]bool{},
		fetched:   map[string]bool{},
	}
	registerCommands(m.registry)
	m.reload()
	return m
}

func (m Model) ctx() context.Context { return context.Background() }

// Init connects when the account and password are known, or asks for the password.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.waitEvents()}
	if _, ok := m.cfg.PrimaryAccount(); ok {
		if pass := os.Getenv("NURIX_PASSWORD"); pass != "" {
			cmds = append(cmds, m.connectCmd(pass))
		} else {
			cmds = append(cmds, func() tea.Msg { return askPassword{} })
		}
	} else {
		cmds = append(cmds, func() tea.Msg { return askPassword{} })
	}
	return tea.Batch(cmds...)
}

type xmppEvent xmppclient.Event

func (m Model) waitEvents() tea.Cmd {
	ch := m.client.Events()
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return xmppEvent(ev)
	}
}

func (m Model) connectCmd(password string) tea.Cmd {
	acct, _ := m.cfg.PrimaryAccount()
	client := m.client
	return func() tea.Msg {
		return connectResult{err: client.Connect(context.Background(), acct.JID, password, acct.Resource)}
	}
}

func (m Model) sendCmd(body string) tea.Cmd {
	conv, client := m.activeID, m.client
	editOf := m.editOf
	parent, replying := m.messageByID(m.replyTo)
	return func() tea.Msg {
		var err error
		switch {
		case editOf != "":
			err = client.SendCorrection(context.Background(), conv, editOf, body)
		case replying:
			err = client.SendReply(context.Background(), conv, parent, body)
		default:
			err = client.SendChat(context.Background(), conv, body)
		}
		if err != nil {
			return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
		}
		return nil
	}
}

// Update handles keys, client events, and login results.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		return m.onKey(strings.ToLower(msg.String()), msg)
	case xmppEvent:
		var extra tea.Cmd
		m, extra = m.onEvent(xmppclient.Event(msg))
		cmds := []tea.Cmd{m.waitEvents(), extra}
		m, read := m.markRead()
		cmds = append(cmds, read, m.lazyHistory())
		return m, tea.Batch(cmds...)
	case typingExpired:
		return m, nil
	case typingPulse:
		if !m.typingOn || m.activeID == "" {
			return m, nil
		}
		if time.Since(m.lastKey) < pausedAfter {
			return m, m.armTyping()
		}
		m.typingOn = false
		return m, m.chatStateCmd(m.activeID, "paused")
	case connectResult:
		return m.onConnect(msg)
	case askPassword:
		return m.beginLogin()
	case reconnectTick:
		return m.doReconnect()
	case joined:
		m.activeID = msg.jid
		m.reload()
		m.status = m.client.StatusLine()
		return m.focusComposer()
	case pickList:
		return m.openPick(msg), nil
	default:
		if name, ok := chordFromCSIString(fmt.Sprint(msg)); ok {
			return m.onKey(name, tea.KeyMsg{})
		}
	}
	return m, nil
}

func (m Model) onConnect(msg connectResult) (tea.Model, tea.Cmd) {
	if msg.err == nil {
		m.connected = true
		m.manualDisconnect = false
		m.reconnectAttempt = 0
		m.status = m.client.StatusLine()
		m.reload()
		return m, nil
	}
	m.status = msg.err.Error()
	if m.reconnectAttempt > 0 && !m.manualDisconnect {
		m.reconnectAttempt++
		return m, m.scheduleReconnect()
	}
	return m, nil
}

func (m Model) onEvent(ev xmppclient.Event) (Model, tea.Cmd) {
	var cmd tea.Cmd
	switch ev.Type {
	case xmppclient.EventConnected:
		m.connected = true
		m.status = m.client.StatusLine()
	case xmppclient.EventDisconnected:
		m.connected = false
		m.status = "not connected"
		if !m.manualDisconnect {
			if _, _, _, ok := m.client.SavedCredentials(); ok {
				m.reconnectAttempt++
				m.status = fmt.Sprintf("disconnected · reconnecting in %s", reconnectDelay(m.reconnectAttempt))
				cmd = m.scheduleReconnect()
			}
		}
	case xmppclient.EventError:
		if ev.Message != "" {
			m.status = ev.Message
		} else if ev.Err != nil {
			m.status = ev.Err.Error()
		}
	case xmppclient.EventStatus:
		if ev.Message != "" {
			m.status = ev.Message
		}
	case xmppclient.EventChatState:
		m.noteChatState(ev.ChatState)
		if ev.ChatState.State == "composing" {
			cmd = tea.Tick(typingTimeout+time.Second, func(time.Time) tea.Msg { return typingExpired{} })
		}
	case xmppclient.EventBlocklist:
		m.blocked = map[string]bool{}
		for _, j := range ev.Blocked {
			m.blocked[j] = true
		}
	case xmppclient.EventInvite:
		m.pendingInvite = ev.Invite.Room
		m.status = "invited to " + ev.Invite.Room + " · Join room in the palette"
	case xmppclient.EventAttention:
		m.status = ev.Message
		cmd = func() tea.Msg {
			_, _ = fmt.Fprint(os.Stderr, "\a")
			return nil
		}
	case xmppclient.EventRoom:
		if ev.Message != "" {
			m.status = ev.Message
		}
	default:
		if ev.Type == xmppclient.EventMessage && !ev.Chat.Out && !ev.Chat.IsHistory {
			m.clearTyping(ev.Chat.ConvJID, typingKey(ev.Chat))
		}
		if line := m.client.StatusLine(); line != "not connected" {
			m.status = line
		}
	}
	m.reload()
	return m, cmd
}

func reconnectDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	sec := 1 << (attempt - 1)
	if sec > 30 {
		sec = 30
	}
	return time.Duration(sec) * time.Second
}

func (m Model) scheduleReconnect() tea.Cmd {
	return tea.Tick(reconnectDelay(m.reconnectAttempt), func(time.Time) tea.Msg { return reconnectTick{} })
}

func (m Model) doReconnect() (tea.Model, tea.Cmd) {
	if m.client.Connected() || m.manualDisconnect {
		return m, nil
	}
	acct, pass, res, ok := m.client.SavedCredentials()
	if !ok {
		return m, nil
	}
	m.status = fmt.Sprintf("reconnecting (attempt %d)", m.reconnectAttempt)
	client := m.client
	return m, func() tea.Msg {
		return connectResult{err: client.Connect(context.Background(), acct, pass, res)}
	}
}

func (m Model) onKey(name string, key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if name == "ctrl+c" {
		return m, tea.Quit
	}
	if matchKey(name, m.cfg.Keybindings.PrevMessage) {
		return m.moveMessage(-1), nil
	}
	if matchKey(name, m.cfg.Keybindings.NextMessage) {
		return m.moveMessage(1), nil
	}
	if matchKey(name, m.cfg.Keybindings.ToggleRoomList) {
		return m.toggleLeft(), nil
	}
	if matchKey(name, m.cfg.Keybindings.ToggleMembers) {
		return m.toggleRight(), nil
	}
	if m.overlay != overlayNone {
		return m.overlayKey(name, key)
	}
	if matchKey(name, m.cfg.Keybindings.CommandPalette) {
		return m.openPalette()
	}
	if m.isSwitcher(name) {
		return m.openSwitcher()
	}
	if matchKey(name, m.cfg.Keybindings.NextRoom) {
		return m.nextRoom()
	}
	if matchKey(name, m.cfg.Keybindings.Reply) {
		return m.startReply()
	}
	if matchKey(name, m.cfg.Keybindings.Edit) {
		return m.startEdit()
	}
	if matchKey(name, m.cfg.Keybindings.React) {
		return m.openEmoji()
	}
	if matchKey(name, m.cfg.Keybindings.Redact) {
		return m.redactSelected()
	}
	if id, ok := m.boundCommand(name); ok && m.allow(id) {
		return m.runCommand(id)
	}
	if m.focus == focusInput {
		return m.composerKey(name, key)
	}
	switch name {
	case "q":
		return m, tea.Quit
	case "?", "shift+/":
		return m.openHelp(), nil
	case "j", "down":
		m.cursor = move(m.cursor, 1, len(m.flat()))
		return m, nil
	case "k", "up":
		m.cursor = move(m.cursor, -1, len(m.flat()))
		return m, nil
	case "[":
		return m.moveMessage(-1), nil
	case "]":
		return m.moveMessage(1), nil
	case "enter", "i":
		return m.openCursor(true)
	case "tab":
		return m.focusComposer()
	}
	return m, nil
}

func (m Model) composerKey(name string, key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch name {
	case "enter":
		body := m.input.Value()
		m.input.SetValue("")
		send := m.sendCmd(body)
		m.replyTo = ""
		m.editOf = ""
		m.input.Placeholder = "message"
		m.typingOn = false
		if m.activeID == "" || strings.TrimSpace(body) == "" {
			return m, m.chatStateCmd(m.activeID, "active")
		}
		return m, send
	case "esc", "tab":
		conv := m.activeID
		wasTyping := m.typingOn
		m.typingOn = false
		m.input.Blur()
		m.focus = focusRooms
		if wasTyping {
			return m, m.chatStateCmd(conv, "paused")
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(key)
	m.lastKey = time.Now()
	return m.syncTyping(cmd)
}

func (m Model) overlayKey(name string, key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if name == "esc" || (m.overlay == overlayPalette && matchKey(name, m.cfg.Keybindings.CommandPalette)) || (m.overlay == overlaySwitch && m.isSwitcher(name)) || (m.overlay == overlayHelp && (name == "?" || name == "shift+/")) {
		return m.closeOverlay()
	}
	switch m.overlay {
	case overlayPalette:
		return m.paletteKey(name, key)
	case overlaySwitch:
		return m.switchKey(name, key)
	case overlayPrompt:
		return m.promptKey(name, key)
	case overlayPick:
		return m.pickKey(name)
	case overlayFind:
		return m.findKey(name, key)
	default:
		return m, nil
	}
}

func (m Model) paletteKey(name string, key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch name {
	case "up":
		m.picked = move(m.picked, -1, len(m.commands))
		return m, nil
	case "down":
		m.picked = move(m.picked, 1, len(m.commands))
		return m, nil
	case "enter":
		if m.picked < 0 || m.picked >= len(m.commands) {
			return m, nil
		}
		return m.runCommand(m.commands[m.picked].ID)
	}
	var cmd tea.Cmd
	m.paletteIn, cmd = m.paletteIn.Update(key)
	m.commands = m.visibleCommands()
	if m.picked >= len(m.commands) {
		m.picked = 0
	}
	return m, cmd
}

func (m Model) switchKey(name string, key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch name {
	case "up":
		m.picked = move(m.picked, -1, len(m.switchHit))
		return m, nil
	case "down":
		m.picked = move(m.picked, 1, len(m.switchHit))
		return m, nil
	case "enter":
		if m.picked < 0 || m.picked >= len(m.switchHit) {
			return m, nil
		}
		m.activeID = m.switchHit[m.picked].JID
		m.reload()
		m, cmd := m.closeOverlay()
		m, read := m.markRead()
		focused, focusCmd := m.focusComposer()
		return focused, tea.Batch(cmd, focusCmd, read, focused.lazyHistory())
	}
	var cmd tea.Cmd
	m.switchIn, cmd = m.switchIn.Update(key)
	m.switchHit = filterChats(m.chats, m.switchIn.Value())
	if m.picked >= len(m.switchHit) {
		m.picked = 0
	}
	return m, cmd
}

func (m Model) promptKey(name string, key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if name == "enter" {
		value := strings.TrimSpace(m.promptIn.Value())
		m.promptIn.SetValue("")
		return m.submitPrompt(value)
	}
	var cmd tea.Cmd
	m.promptIn, cmd = m.promptIn.Update(key)
	return m, cmd
}

func (m Model) submitPrompt(value string) (tea.Model, tea.Cmd) {
	if value == "" && m.action != "status-text" && m.action != "block" {
		return m, nil
	}
	switch m.prompt {
	case promptJID:
		m.cfg.SetPrimaryJID(value)
		if err := m.cfg.Save(); err != nil {
			m.status = err.Error()
		}
		return m.beginLogin()
	case promptPassword:
		m, cmd := m.closeOverlay()
		m.manualDisconnect = false
		m.status = "logging in"
		return m, tea.Batch(cmd, m.connectCmd(value))
	case promptJoin:
		m, cmd := m.closeOverlay()
		m.status = "joining"
		return m, tea.Batch(cmd, m.joinCmd(value))
	case promptAction:
		return m.submitAction(value)
	default:
		return m.closeOverlay()
	}
}

func (m Model) joinCmd(value string) tea.Cmd {
	client := m.client
	room, nick := value, ""
	if i := strings.LastIndex(value, "/"); i > 0 {
		room, nick = value[:i], value[i+1:]
	}
	return func() tea.Msg {
		if err := client.JoinRoom(context.Background(), room, nick); err != nil {
			return xmppEvent{Type: xmppclient.EventError, Err: err, Message: err.Error()}
		}
		return joined{jid: bareJID(room)}
	}
}

func (m Model) beginLogin() (tea.Model, tea.Cmd) {
	if _, ok := m.cfg.PrimaryAccount(); !ok {
		return m.openPrompt(promptJID, "JID (user@server)")
	}
	return m.openPrompt(promptPassword, "Password")
}

func (m Model) openPrompt(kind promptKind, title string) (tea.Model, tea.Cmd) {
	m.overlay = overlayPrompt
	m.prompt = kind
	m.promptIn.Placeholder = title
	m.promptIn.SetValue("")
	m.promptIn.EchoMode = textinput.EchoNormal
	if kind == promptPassword {
		m.promptIn.EchoMode = textinput.EchoPassword
	}
	return m, m.promptIn.Focus()
}

func (m Model) openPalette() (tea.Model, tea.Cmd) {
	m.overlay = overlayPalette
	m.picked = 0
	m.paletteIn.SetValue("")
	m.commands = m.visibleCommands()
	return m, m.paletteIn.Focus()
}

func (m Model) openSwitcher() (tea.Model, tea.Cmd) {
	m.overlay = overlaySwitch
	m.picked = 0
	m.switchIn.SetValue("")
	m.switchHit = filterChats(m.chats, "")
	return m, m.switchIn.Focus()
}

func (m Model) openHelp() Model {
	m.overlay = overlayHelp
	return m
}

func (m Model) closeOverlay() (Model, tea.Cmd) {
	m.overlay = overlayNone
	m.prompt = promptNone
	m.paletteIn.Blur()
	m.switchIn.Blur()
	m.promptIn.Blur()
	m.findIn.Blur()
	m.action = ""
	m.promptIn.EchoMode = textinput.EchoNormal
	m.promptIn.SetValue("")
	return m, nil
}

func (m Model) focusComposer() (Model, tea.Cmd) {
	m.focus = focusInput
	return m, m.input.Focus()
}

func (m Model) toggleLeft() Model {
	m.cfg.UI.ShowRoomList = !m.cfg.UI.ShowRoomList
	if err := m.cfg.Save(); err != nil {
		m.status = err.Error()
	}
	return m
}

func (m Model) toggleRight() Model {
	m.cfg.UI.ShowMembers = !m.cfg.UI.ShowMembers
	if err := m.cfg.Save(); err != nil {
		m.status = err.Error()
	}
	return m
}

func (m Model) nextRoom() (Model, tea.Cmd) {
	flat := m.flat()
	if len(flat) == 0 {
		return m, nil
	}
	m.cursor = (m.cursor + 1) % len(flat)
	return m.openCursor(false)
}

func (m Model) openCursor(composer bool) (Model, tea.Cmd) {
	flat := m.flat()
	if m.cursor < 0 || m.cursor >= len(flat) {
		return m, nil
	}
	m.activeID = flat[m.cursor].JID
	m.reload()
	m, read := m.markRead()
	history := m.lazyHistory()
	if composer {
		focused, cmd := m.focusComposer()
		return focused, tea.Batch(cmd, read, history)
	}
	return m, tea.Batch(read, history)
}

// lazyHistory fetches the newest archive page once per session for an open
// chat that has nothing stored yet.
func (m Model) lazyHistory() tea.Cmd {
	conv := m.activeID
	if conv == "" || len(m.messages) > 0 || !m.cfg.Features.MAM || !m.client.Connected() || m.fetched[conv] {
		return nil
	}
	if c, ok := m.activeChat(); ok && c.Room && !m.client.IsJoinedRoom(conv) {
		return nil
	}
	m.fetched[conv] = true
	client := m.client
	return func() tea.Msg {
		if err := client.FetchHistory(context.Background(), conv); err != nil {
			return xmppEvent{Type: xmppclient.EventStatus, Message: "history: " + err.Error()}
		}
		return nil
	}
}

func (m *Model) reload() {
	var stored []storage.Chat
	db := m.client.DB()
	if db != nil {
		stored, _ = db.Chats()
	}
	m.chats = buildChats(m.client.Roster(), stored, m.client.Self())
	for i := range m.chats {
		if db != nil && !m.chats[i].Room {
			m.chats[i].Encrypted = m.client.WouldEncrypt(m.chats[i].JID)
		}
		if m.chats[i].Name == "" && db != nil {
			if name := db.ChatName(m.chats[i].JID); name != "" {
				m.chats[i].Name = name
			}
		}
	}
	m.lines = sidebarLines(m.chats)
	flat := m.flat()
	prev := m.activeID
	found := -1
	for i, c := range flat {
		if c.JID == m.activeID {
			found = i
			break
		}
	}
	if found < 0 && len(flat) > 0 {
		found = 0
		m.activeID = flat[0].JID
	}
	if found < 0 {
		m.activeID = ""
		m.cursor = 0
		m.loadActive(prev)
		return
	}
	m.cursor = found
	m.loadActive(prev)
}

func (m *Model) loadActive(prev string) {
	db := m.client.DB()
	m.unread = nil
	if db != nil {
		m.unread, _ = db.ListUnread()
	}
	if m.activeID != prev {
		m.readSent = ""
		m.selected = ""
		m.typingOn = false
		m.replyTo = ""
		m.editOf = ""
		m.input.Placeholder = "message"
	}
	follow := m.selected == "" || m.activeID != prev
	if !follow {
		for i, msg := range m.messages {
			if msg.ID == m.selected && i == len(m.messages)-1 {
				follow = true
				break
			}
		}
	}
	if m.activeID == "" || db == nil {
		m.messages = nil
		m.members = nil
		m.markers = nil
		m.reactions = nil
		m.selected = ""
		return
	}
	m.messages, _ = db.Messages(m.activeID, 500)
	m.markers, _ = db.Markers(m.activeID)
	m.reactions, _ = db.Reactions(m.activeID)
	m.members = m.loadMembers()
	found := false
	for _, msg := range m.messages {
		if msg.ID == m.selected {
			found = true
			break
		}
	}
	if follow || !found {
		if n := len(m.messages); n > 0 {
			m.selected = m.messages[n-1].ID
		} else {
			m.selected = ""
		}
	}
}

func (m Model) loadMembers() []member {
	chat, ok := m.activeChat()
	if !ok {
		return nil
	}
	if chat.Room {
		if !m.client.IsJoinedRoom(chat.JID) {
			return nil
		}
		self := m.client.RoomNick(chat.JID)
		var out []member
		for _, o := range m.client.RoomOccupants(chat.JID) {
			out = append(out, member{ID: chat.JID + "/" + o.Nick, Label: o.Nick, Presence: "available", RealJID: o.RealJID, Self: o.Nick == self})
		}
		return out
	}
	selfPresence := "unavailable"
	if m.client.Connected() {
		show, _ := m.client.CurrentPresence()
		selfPresence = show
		if selfPresence == "" {
			selfPresence = "available"
		}
	}
	out := []member{{ID: chat.JID, Label: chatLabel(chat), Presence: chat.Presence, RealJID: chat.JID}}
	if self := m.client.Self(); self != "" {
		out = append(out, member{ID: self, Label: localpart(self), Presence: selfPresence, RealJID: self, Self: true})
	}
	return out
}

func (m Model) flat() []Chat {
	byJID := make(map[string]Chat, len(m.chats))
	for _, c := range m.chats {
		byJID[c.JID] = c
	}
	var out []Chat
	for _, line := range m.lines {
		if !line.selectable() {
			continue
		}
		if c, ok := byJID[line.JID]; ok {
			out = append(out, c)
		}
	}
	return out
}

func (m Model) isSwitcher(name string) bool {
	return matchKey(name, m.cfg.Keybindings.QuickSwitcher) || name == "cmd+k" || name == "super+k"
}

func matchKey(name, binding string) bool {
	return binding != "" && strings.EqualFold(name, binding)
}

// boundCommand matches a [keybindings.commands] chord. A plain key matches only
// when the sidebar is focused, so it does not eat a letter in the composer.
// A chord that contains "+" matches while typing, the same as reply and react.
func (m Model) boundCommand(name string) (string, bool) {
	for _, id := range command.IDs {
		binding := m.cfg.Keybindings.Commands[id]
		if !matchKey(name, binding) {
			continue
		}
		if !strings.Contains(binding, "+") && m.focus == focusInput {
			return "", false
		}
		return id, true
	}
	return "", false
}

func move(cur, delta, n int) int {
	if n <= 0 {
		return 0
	}
	next := cur + delta
	if next < 0 {
		return n - 1
	}
	if next >= n {
		return 0
	}
	return next
}

func bareJID(s string) string {
	if i := strings.IndexByte(s, '/'); i >= 0 {
		return s[:i]
	}
	return s
}

func localpart(jid string) string {
	jid = bareJID(jid)
	if at := strings.IndexByte(jid, '@'); at > 0 {
		return jid[:at]
	}
	return jid
}

// View draws the three columns, or an overlay on top of them.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "nurix\n" + m.status
	}
	main := m.mainView()
	if m.overlay == overlayNone {
		return main
	}
	box := m.overlayView()
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) mainView() string {
	leftW, centerW, rightW, bodyH := m.columns()
	parts := make([]string, 0, 3)
	if leftW > 0 {
		parts = append(parts, ui.Pane(m.leftBody(leftW, bodyH), leftW, bodyH, m.theme.Border, m.theme.Background, m.theme.Foreground))
	}
	parts = append(parts, ui.Pane(m.centerBody(centerW, bodyH), centerW, bodyH, m.theme.Border, m.theme.Background, m.theme.Foreground))
	if rightW > 0 {
		parts = append(parts, ui.Pane(m.rightBody(rightW, bodyH), rightW, bodyH, m.theme.Border, m.theme.Background, m.theme.Foreground))
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	statusText := m.status
	if m.chatEncrypted() {
		statusText += " · encrypted"
	}
	if m.urlGrabbing() {
		statusText += " · url grabber on"
	}
	status := m.styles.Status.Width(m.width).Render(ui.Fit(statusText, m.width))
	return lipgloss.JoinVertical(lipgloss.Left, body, status)
}

func (m Model) columns() (left, center, right, bodyH int) {
	bodyH = m.height - 1
	if bodyH < 1 {
		bodyH = 1
	}
	total := m.width
	if total < 1 {
		return 0, 1, 0, bodyH
	}
	if m.cfg.UI.ShowRoomList {
		left = m.cfg.UI.RoomListWidth
	}
	if m.cfg.UI.ShowMembers {
		right = m.cfg.UI.MemberListWidth
	}
	center = total - left - right
	if center < 10 {
		need := 10 - center
		if right >= need {
			right -= need
			need = 0
		} else {
			need -= right
			right = 0
		}
		if need > 0 {
			if left > need {
				left -= need
			} else {
				left = 0
			}
		}
		center = total - left - right
	}
	if center < 1 {
		center = 1
	}
	return left, center, right, bodyH
}

func inner(outer int) int {
	if outer >= 3 {
		return outer - 2
	}
	if outer < 1 {
		return 1
	}
	return outer
}

func (m Model) leftBody(outerW, outerH int) string {
	w, h := inner(outerW), inner(outerH)
	byJID := map[string]Chat{}
	for _, c := range m.chats {
		byJID[c.JID] = c
	}
	var rows []string
	selectable := 0
	cursorRow := 0
	for _, line := range m.lines {
		text := line.Text
		badge := false
		if line.selectable() {
			if u, ok := m.unread[line.JID]; ok && u.Count > 0 {
				text += " (" + itoa(u.Count) + ")"
				badge = u.Highlight
			}
		}
		bg := m.theme.Background
		style := m.styles.Room
		if line.selectable() && selectable == m.cursor {
			bg = m.theme.Selection
			style = m.styles.Selected
			cursorRow = len(rows)
		} else if badge {
			style = m.styles.Mention
		}
		prefix, marks := "", 0
		if line.selectable() {
			prefix, marks = m.markPrefix(byJID[line.JID], bg)
		}
		remain := w - marks
		if remain < 1 {
			remain = 1
		}
		switch line.Kind {
		case lineHeader:
			rows = append(rows, m.paint(m.styles.Header, line.Text, w))
		case lineGap:
			rows = append(rows, m.paint(m.styles.Room, "", w))
		case lineDim:
			rows = append(rows, m.paint(m.styles.Dim, line.Text, w))
		default:
			selectable++
			rows = append(rows, prefix+m.paint(style, text, remain))
		}
	}
	if h > 0 && len(rows) > h {
		start := 0
		if cursorRow >= h {
			start = cursorRow - h + 1
		}
		if start > len(rows)-h {
			start = len(rows) - h
		}
		rows = rows[start:]
	}
	return ui.Lines(rows, w, h)
}

func (m Model) rightBody(outerW, outerH int) string {
	w, h := inner(outerW), inner(outerH)
	rows := []string{m.paint(m.styles.Header, "Members", w)}
	if len(m.members) == 0 {
		rows = append(rows, m.paint(m.styles.Dim, "  —", w))
	}
	for _, mem := range m.members {
		label := presenceMark(mem.Presence) + mem.Label
		if mem.RealJID != "" && m.blocked[bareJID(mem.RealJID)] {
			label += " ignored"
		}
		rows = append(rows, m.paint(m.presenceStyle(mem.Presence), label, w))
	}
	return ui.Lines(rows, w, h)
}

// presenceMark is the right-sidebar glyph for an XMPP presence.
func presenceMark(presence string) string {
	switch presence {
	case "available", "chat", "":
		return "● "
	case "away", "xa":
		return "○ "
	case "dnd":
		return "◌ "
	default:
		return "· "
	}
}

func (m Model) centerBody(outerW, outerH int) string {
	w, h := inner(outerW), inner(outerH)
	rows := []string{m.roomHeading(w)}
	typing := m.typingText()
	reserved := 2
	if typing != "" {
		reserved = 3
	}
	msgH := h - reserved
	if msgH < 0 {
		msgH = 0
	}
	sel := m.messageIndex()
	lines := m.transcript(w, sel)
	if msgH > 0 {
		first, last := -1, -1
		for i, line := range lines {
			if line.msg == sel {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		start := 0
		if len(lines) > msgH && last >= 0 {
			if last-first+1 > msgH {
				start = first
			} else {
				start = last - msgH + 1
			}
			if start < 0 {
				start = 0
			}
			if start > len(lines)-msgH {
				start = len(lines) - msgH
			}
		}
		end := start + msgH
		if end > len(lines) {
			end = len(lines)
		}
		for i := start; i < end; i++ {
			text := lines[i].text
			if w >= 2 {
				gutter := "  "
				if lines[i].msg == sel && (i == start || lines[i-1].msg != sel) {
					gutter = "› "
				}
				text = gutter + text
			}
			if lines[i].msg == sel {
				text = m.paint(m.styles.Selected, text, w)
			} else {
				text = m.paint(m.styles.Room, text, w)
			}
			rows = append(rows, text)
		}
		for len(rows) < h-reserved+1 {
			rows = append(rows, m.paint(m.styles.Room, "", w))
		}
	}
	if typing != "" {
		rows = append(rows, m.paint(m.styles.Dim, typing, w))
	}
	input := m.input
	input.Width = w
	if m.focus != focusInput {
		input.Blur()
	}
	rows = append(rows, composerLine(input, w, m.styles.Room))
	return ui.Lines(rows, w, h)
}

func (m Model) roomHeading(width int) string {
	if m.activeID == "" {
		return m.paint(m.styles.Title, m.status, width)
	}
	chat, _ := m.activeChat()
	label := displayLabel(chat)
	if chat.JID == "" {
		label = m.activeID
	}
	if chat.Room && chat.Subject != "" {
		label += " · " + chat.Subject
	}
	if m.replyTo != "" {
		label += " · reply"
	}
	if m.editOf != "" {
		label += " · edit"
	}
	prefix, marks := m.markPrefix(chat, m.theme.Background)
	remain := width - marks
	if remain < 1 {
		remain = 1
	}
	return prefix + m.paint(m.styles.Title, label, remain)
}

func (m Model) markPrefix(chat Chat, bg lipgloss.Color) (string, int) {
	var parts []string
	if chat.Encrypted {
		parts = append(parts, m.styles.EncryptMark.Background(bg).Render(ui.Diamond+" "))
	}
	if chat.Tag == tagFavourite {
		parts = append(parts, m.styles.FavMark.Background(bg).Render(ui.Diamond+" "))
	}
	prefix := strings.Join(parts, "")
	return prefix, lipgloss.Width(prefix)
}

func (m Model) paint(style lipgloss.Style, text string, width int) string {
	return ui.Paint(style, text, width)
}

// styleComposer keeps the message field on the theme background. The text
// input otherwise resets to the terminal color.
func styleComposer(in textinput.Model, theme ui.Theme) textinput.Model {
	text := lipgloss.NewStyle().Foreground(theme.Foreground).Background(theme.Background)
	in.PromptStyle = text
	in.TextStyle = text
	in.PlaceholderStyle = lipgloss.NewStyle().Foreground(theme.Comment).Background(theme.Background)
	in.Cursor.Style = text
	in.Cursor.TextStyle = text
	return in
}

// composerLine draws the message field and pads the rest of the row with the
// theme background.
func composerLine(input textinput.Model, width int, pad lipgloss.Style) string {
	view := input.View()
	used := lipgloss.Width(view)
	if used >= width {
		return ui.Fit(view, width)
	}
	return view + pad.Render(strings.Repeat(" ", width-used))
}

func itoa(n int) string {
	if n < 0 {
		return "0"
	}
	return fmt.Sprintf("%d", n)
}

// BuiltinThemesDir finds the shipped themes directory.
func BuiltinThemesDir() string {
	candidates := []string{"themes", filepath.Join("..", "themes")}
	if exe, err := os.Executable(); err == nil {
		candidates = append([]string{
			filepath.Join(filepath.Dir(exe), "themes"),
			filepath.Join(filepath.Dir(exe), "..", "themes"),
		}, candidates...)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	return "themes"
}
