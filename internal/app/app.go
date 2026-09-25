package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gitlab.com/nurinet/nurix/internal/command"
	"gitlab.com/nurinet/nurix/internal/config"
	"gitlab.com/nurinet/nurix/internal/ui"
	xmppclient "gitlab.com/nurinet/nurix/internal/xmpp"
)

type focusPane int

const (
	focusRoster focusPane = iota
	focusChat
	focusInput
)

type promptKind int

const (
	promptNone promptKind = iota
	promptPassword
	promptJoinRoom
	promptLeaveConfirm
	promptUpload
	promptBlock
	promptUnblock
	promptSubject
	promptCorrect
)

type storedMsg struct {
	ID        string
	Body      string
	Out       bool
	Nick      string
	Carbon    bool
	History   bool
	IsMe      bool
	IsURL     bool
	Receipt   string
	Displayed bool
	Time      time.Time
}

// Model is the root Bubble Tea model.
type Model struct {
	cfg      config.Config
	theme    ui.Theme
	registry *command.Registry
	client   *xmppclient.Client
	log      *slog.Logger
	ctx      context.Context

	width, height int
	rosterVisible bool
	focus         focusPane
	status        string
	peerState     string
	connected     bool
	helpOpen      bool

	roster       []xmppclient.RosterItem
	rosterCursor int
	activeJID    string

	messages  map[string][]storedMsg
	lastOutID map[string]string
	viewport  viewport.Model
	input     textinput.Model
	composing bool
	composeAt time.Time

	paletteOpen   bool
	paletteQuery  textinput.Model
	paletteItems  []command.Command
	paletteCursor int

	prompt     promptKind
	promptIn   textinput.Model
	promptHint string
	blocked    []string
	pendingInv string
}

// New constructs the app model.
func New(cfg config.Config, theme ui.Theme, client *xmppclient.Client, log *slog.Logger) Model {
	in := textinput.New()
	in.Placeholder = "message… (/me, Enter send)"
	in.CharLimit = 4000
	in.Width = 40

	pq := textinput.New()
	pq.Placeholder = "Filter commands…"
	pq.CharLimit = 200
	pq.Width = 40

	pr := textinput.New()
	pr.CharLimit = 1024
	pr.Width = 48

	m := Model{
		cfg:           cfg,
		theme:         theme,
		registry:      command.NewRegistry(),
		client:        client,
		log:           log,
		ctx:           context.Background(),
		rosterVisible: true,
		focus:         focusRoster,
		status:        "ready — Ctrl+P palette, ? help",
		messages:      make(map[string][]storedMsg),
		lastOutID:     make(map[string]string),
		viewport:      viewport.New(40, 10),
		input:         in,
		paletteQuery:  pq,
		promptIn:      pr,
	}
	m.registerCommands()
	m.paletteItems = m.registry.All()
	return m
}

func (m *Model) registerCommands() {
	cmds := []command.Command{
		{ID: "quit", Title: "Quit", Description: "Exit nurix", Category: "App", Aliases: []string{"exit", "q"}},
		{ID: "help", Title: "Help", Description: "Toggle help overlay", Category: "App", Aliases: []string{"?"}},
		{ID: "toggle-roster", Title: "Toggle Roster", Description: "Show or hide the roster pane", Category: "UI", Aliases: []string{"roster"}},
		{ID: "focus-chat", Title: "Focus Chat Input", Description: "Focus the message composer", Category: "UI"},
		{ID: "connect", Title: "Connect", Description: "Connect to XMPP account", Category: "Account", Aliases: []string{"login"}},
		{ID: "disconnect", Title: "Disconnect", Description: "Disconnect from XMPP", Category: "Account"},
		{ID: "reconnect", Title: "Reconnect", Description: "Reconnect using saved credentials", Category: "Account"},
		{ID: "join-room", Title: "Join Room", Description: "Join a MUC (room@service[/nick])", Category: "Room", Aliases: []string{"join", "muc"}},
		{ID: "leave-room", Title: "Leave Room", Description: "Leave the active MUC", Category: "Room", Aliases: []string{"leave"}},
		{ID: "set-subject", Title: "Set Subject", Description: "Set active room subject", Category: "Room"},
		{ID: "fetch-history", Title: "Fetch History", Description: "Load MAM history for active chat", Category: "Chat", Aliases: []string{"mam", "history"}},
		{ID: "upload-file", Title: "Upload File", Description: "HTTP upload a file to active chat", Category: "Chat", Aliases: []string{"upload"}},
		{ID: "block", Title: "Block JID", Description: "Add a JID to the blocklist", Category: "Account"},
		{ID: "unblock", Title: "Unblock JID", Description: "Remove a JID from the blocklist", Category: "Account"},
		{ID: "show-blocklist", Title: "Show Blocklist", Description: "List blocked JIDs", Category: "Account"},
		{ID: "correct-last", Title: "Correct Last Message", Description: "Edit your last outgoing message", Category: "Chat", Aliases: []string{"correct"}},
		{ID: "mark-displayed", Title: "Mark Displayed", Description: "Send displayed marker for last inbound", Category: "Chat"},
	}
	for _, c := range cmds {
		m.registry.Register(c)
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(waitEvent(m.client), tickCompose())
}

type xmppEventMsg xmppclient.Event
type composeTickMsg time.Time
type doneMsg struct {
	err error
	ok  string
}

func waitEvent(c *xmppclient.Client) tea.Cmd {
	return func() tea.Msg {
		return xmppEventMsg(<-c.Events())
	}
}

func tickCompose() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg { return composeTickMsg(t) })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil
	case xmppEventMsg:
		m.applyEvent(xmppclient.Event(msg))
		return m, waitEvent(m.client)
	case composeTickMsg:
		var cmds []tea.Cmd
		cmds = append(cmds, tickCompose())
		if m.composing && time.Since(m.composeAt) > 3*time.Second && m.activeJID != "" {
			m.composing = false
			jid := m.activeJID
			client := m.client
			ctx := m.ctx
			cmds = append(cmds, func() tea.Msg {
				_ = client.SendChatState(ctx, jid, "paused")
				return nil
			})
		}
		return m, tea.Batch(cmds...)
	case doneMsg:
		if msg.err != nil {
			m.status = "error: " + msg.err.Error()
		} else if msg.ok != "" {
			m.status = msg.ok
		}
		return m, nil
	case tea.KeyMsg:
		if m.prompt != promptNone {
			return m.updatePrompt(msg)
		}
		if m.paletteOpen {
			return m.updatePalette(msg)
		}
		if m.helpOpen {
			if s := msg.String(); s == "?" || s == "esc" || s == "q" {
				m.helpOpen = false
			}
			return m, nil
		}
		return m.updateMain(msg)
	}
	return m, nil
}

func (m Model) updatePrompt(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.prompt = promptNone
		m.promptIn.Blur()
		m.status = "cancelled"
		return m, nil
	case "enter":
		val := strings.TrimSpace(m.promptIn.Value())
		kind := m.prompt
		m.prompt = promptNone
		m.promptIn.Blur()
		m.promptIn.SetValue("")
		return m.finishPrompt(kind, val)
	}
	var cmd tea.Cmd
	m.promptIn, cmd = m.promptIn.Update(msg)
	return m, cmd
}

func (m Model) finishPrompt(kind promptKind, val string) (tea.Model, tea.Cmd) {
	client, ctx := m.client, m.ctx
	switch kind {
	case promptPassword:
		return m, m.connectCmd(val)
	case promptJoinRoom:
		if val == "" {
			m.status = "room JID required"
			return m, nil
		}
		nick := ""
		room := val
		if i := strings.LastIndex(val, "/"); i > 0 {
			room, nick = val[:i], val[i+1:]
		}
		return m, func() tea.Msg {
			err := client.JoinRoom(ctx, room, nick)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "joined " + room}
		}
	case promptUpload:
		if val == "" || m.activeJID == "" {
			m.status = "path and active chat required"
			return m, nil
		}
		jid := m.activeJID
		return m, func() tea.Msg {
			err := client.UploadFile(ctx, jid, val)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "uploaded"}
		}
	case promptBlock:
		if val == "" {
			val = m.activeJID
		}
		if val == "" {
			m.status = "JID required"
			return m, nil
		}
		return m, func() tea.Msg {
			err := client.Block(ctx, val)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "blocked " + val}
		}
	case promptUnblock:
		if val == "" {
			m.status = "JID required"
			return m, nil
		}
		return m, func() tea.Msg {
			err := client.Unblock(ctx, val)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "unblocked " + val}
		}
	case promptSubject:
		if m.activeJID == "" {
			return m, nil
		}
		jid := m.activeJID
		return m, func() tea.Msg {
			err := client.SetRoomSubject(ctx, jid, val)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "subject set"}
		}
	case promptCorrect:
		id := m.lastOutID[m.activeJID]
		if id == "" || val == "" {
			m.status = "nothing to correct"
			return m, nil
		}
		jid := m.activeJID
		return m, func() tea.Msg {
			err := client.SendCorrection(ctx, jid, id, val)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "corrected"}
		}
	}
	return m, nil
}

func (m Model) updatePalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.paletteOpen = false
		m.paletteQuery.Blur()
		return m, nil
	case "up", "ctrl+k":
		if m.paletteCursor > 0 {
			m.paletteCursor--
		}
		return m, nil
	case "down", "ctrl+j":
		if m.paletteCursor < len(m.paletteItems)-1 {
			m.paletteCursor++
		}
		return m, nil
	case "enter":
		if len(m.paletteItems) == 0 {
			return m, nil
		}
		id := m.paletteItems[m.paletteCursor].ID
		m.paletteOpen = false
		m.paletteQuery.Blur()
		m.paletteQuery.SetValue("")
		return m.runCommand(id)
	}
	var c tea.Cmd
	m.paletteQuery, c = m.paletteQuery.Update(msg)
	m.paletteItems = m.registry.Filter(m.paletteQuery.Value())
	if m.paletteCursor >= len(m.paletteItems) {
		m.paletteCursor = 0
	}
	return m, c
}

func (m Model) updateMain(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+p" {
		m.paletteOpen = true
		m.paletteQuery.SetValue("")
		m.paletteItems = m.registry.All()
		m.paletteCursor = 0
		m.paletteQuery.Focus()
		return m, textinput.Blink
	}
	if key == "?" {
		m.helpOpen = true
		return m, nil
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	if m.focus == focusInput {
		switch key {
		case "esc":
			m.focus = focusChat
			m.input.Blur()
			return m, nil
		case "enter":
			return m.sendInput()
		case "tab":
			m.focus = focusRoster
			m.input.Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if !m.composing && m.activeJID != "" {
			m.composing = true
			m.composeAt = time.Now()
			jid, client, ctx := m.activeJID, m.client, m.ctx
			return m, tea.Batch(cmd, func() tea.Msg {
				_ = client.SendChatState(ctx, jid, "composing")
				return nil
			})
		}
		m.composeAt = time.Now()
		return m, cmd
	}

	switch key {
	case "q":
		return m, tea.Quit
	case "tab":
		m.cycleFocus()
		return m, nil
	case "i", "enter":
		if m.activeJID != "" {
			m.focus = focusInput
			m.input.Focus()
			return m, textinput.Blink
		}
	case "j", "down":
		if m.focus == focusRoster && m.rosterCursor < len(m.roster)-1 {
			m.rosterCursor++
			return m, m.selectRoster()
		}
	case "k", "up":
		if m.focus == focusRoster && m.rosterCursor > 0 {
			m.rosterCursor--
			return m, m.selectRoster()
		}
	case "r":
		m.rosterVisible = !m.rosterVisible
		m.layout()
	case "e":
		return m.runCommand("correct-last")
	}
	return m, nil
}

func (m Model) sendInput() (tea.Model, tea.Cmd) {
	body := strings.TrimSpace(m.input.Value())
	if body == "" || m.activeJID == "" {
		return m, nil
	}
	m.input.SetValue("")
	m.composing = false
	jid, client, ctx := m.activeJID, m.client, m.ctx
	return m, func() tea.Msg {
		err := client.SendChat(ctx, jid, body)
		if err != nil {
			return doneMsg{err: err}
		}
		return nil
	}
}

func (m *Model) cycleFocus() {
	switch m.focus {
	case focusRoster:
		m.focus = focusChat
		m.input.Blur()
	case focusChat:
		m.focus = focusInput
		m.input.Focus()
	default:
		m.focus = focusRoster
		m.input.Blur()
	}
}

func (m *Model) selectRoster() tea.Cmd {
	if m.rosterCursor < 0 || m.rosterCursor >= len(m.roster) {
		return nil
	}
	m.activeJID = m.roster[m.rosterCursor].JID
	m.peerState = ""
	m.refreshChat()
	// Mark last inbound displayed + lazy hint for history.
	var lastIn string
	for i := len(m.messages[m.activeJID]) - 1; i >= 0; i-- {
		if !m.messages[m.activeJID][i].Out {
			lastIn = m.messages[m.activeJID][i].ID
			break
		}
	}
	jid, client, ctx := m.activeJID, m.client, m.ctx
	if lastIn == "" {
		return nil
	}
	return func() tea.Msg {
		_ = client.SendDisplayed(ctx, jid, lastIn)
		return nil
	}
}

func (m *Model) refreshChat() {
	lines := make([]string, 0, len(m.messages[m.activeJID]))
	for _, msg := range m.messages[m.activeJID] {
		lines = append(lines, formatMsg(msg))
	}
	m.viewport.SetContent(strings.Join(lines, "\n"))
	m.viewport.GotoBottom()
}

func formatMsg(msg storedMsg) string {
	ts := msg.Time.Format("15:04")
	if msg.IsMe {
		nick := msg.Nick
		if nick == "" {
			if msg.Out {
				nick = "you"
			} else {
				nick = "them"
			}
		}
		action := strings.TrimPrefix(msg.Body, "/me ")
		return fmt.Sprintf("%s * %s %s", ts, nick, action)
	}
	prefix := "←"
	if msg.Out {
		prefix = "→"
	}
	if msg.Carbon {
		prefix = "⇄"
	}
	if msg.History {
		prefix = "⏳" + prefix
	}
	who := ""
	if msg.Nick != "" {
		who = msg.Nick + ": "
	}
	suffix := ""
	if msg.Out && msg.Receipt == "received" {
		suffix = " ✓"
	} else if msg.Out && msg.Receipt == "requested" {
		suffix = " …"
	}
	if msg.Displayed && msg.Out {
		suffix = " ✓✓"
	}
	body := msg.Body
	if msg.IsURL {
		body = "[link] " + body
	}
	return fmt.Sprintf("%s %s %s%s%s", ts, prefix, who, body, suffix)
}

func (m *Model) applyEvent(ev xmppclient.Event) {
	switch ev.Type {
	case xmppclient.EventConnected:
		m.connected = true
		m.status = ev.Message
	case xmppclient.EventDisconnected:
		m.connected = false
		m.status = ev.Message
	case xmppclient.EventError:
		m.status = "error: " + ev.Message
	case xmppclient.EventStatus:
		m.status = ev.Message
	case xmppclient.EventRoster, xmppclient.EventPresence, xmppclient.EventRoom:
		if ev.Roster != nil {
			m.roster = ev.Roster
			sort.Slice(m.roster, func(i, j int) bool {
				if m.roster[i].IsRoom != m.roster[j].IsRoom {
					return !m.roster[i].IsRoom && m.roster[j].IsRoom
				}
				return displayName(m.roster[i]) < displayName(m.roster[j])
			})
			if m.activeJID == "" && len(m.roster) > 0 {
				m.rosterCursor = 0
				_ = m.selectRoster()
			}
		}
		if ev.Message != "" {
			m.status = ev.Message
		}
	case xmppclient.EventBlocklist:
		m.blocked = ev.Blocked
		if ev.Roster != nil {
			m.roster = ev.Roster
		}
		m.status = fmt.Sprintf("blocklist: %d", len(m.blocked))
	case xmppclient.EventInvite:
		m.pendingInv = ev.Invite.Room
		m.status = "invite: " + ev.Invite.Room + " — Palette → Join Room"
	case xmppclient.EventChatState:
		if ev.ChatState.From == m.activeJID {
			m.peerState = ev.ChatState.State
		}
	case xmppclient.EventMessage:
		m.storeMessage(ev.Chat)
	case xmppclient.EventMessageUpdate:
		m.updateMessage(ev.Chat)
	}
}

func (m *Model) storeMessage(chat xmppclient.ChatMessage) {
	key := chat.ConvJID
	if key == "" {
		key = chat.From
		if chat.Out {
			key = chat.To
		}
	}
	sm := storedMsg{
		ID: chat.ID, Body: chat.Body, Out: chat.Out, Nick: chat.Nick,
		Carbon: chat.Carbon, History: chat.IsHistory, IsMe: chat.IsMe, IsURL: chat.IsURL,
		Receipt: chat.Receipt, Time: chat.Time,
	}
	if sm.Time.IsZero() {
		sm.Time = time.Now()
	}
	if chat.IsHistory {
		m.messages[key] = append([]storedMsg{sm}, m.messages[key]...)
	} else {
		m.messages[key] = append(m.messages[key], sm)
	}
	if chat.Out && chat.ID != "" {
		m.lastOutID[key] = chat.ID
	}
	if key == m.activeJID {
		m.refreshChat()
	}
	if !chat.Out && !chat.IsHistory {
		m.status = "message from " + key
	}
}

func (m *Model) updateMessage(chat xmppclient.ChatMessage) {
	if chat.ReplaceID != "" {
		key := chat.ConvJID
		list := m.messages[key]
		// Drop duplicate line emitted from body before replace child was seen.
		if chat.ID != "" {
			filtered := list[:0]
			for _, sm := range list {
				if sm.ID != chat.ID {
					filtered = append(filtered, sm)
				}
			}
			list = filtered
		}
		for i := range list {
			if list[i].ID == chat.ReplaceID {
				list[i].Body = chat.Body
				if chat.ID != "" {
					list[i].ID = chat.ID
				}
				m.messages[key] = list
				if chat.Out {
					m.lastOutID[key] = list[i].ID
				}
				if key == m.activeJID {
					m.refreshChat()
				}
				return
			}
		}
		m.messages[key] = list
		if key == m.activeJID {
			m.refreshChat()
		}
		return
	}
	// Receipt / displayed by ID across conversations.
	for key, list := range m.messages {
		for i := range list {
			if list[i].ID == chat.ID {
				if chat.Receipt != "" {
					list[i].Receipt = chat.Receipt
				}
				if chat.Displayed {
					list[i].Displayed = true
				}
				m.messages[key] = list
				if key == m.activeJID {
					m.refreshChat()
				}
				return
			}
		}
	}
}

func displayName(item xmppclient.RosterItem) string {
	if item.Name != "" {
		return item.Name
	}
	return item.JID
}

func (m Model) runCommand(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "quit":
		return m, tea.Quit
	case "help":
		m.helpOpen = !m.helpOpen
		return m, nil
	case "toggle-roster":
		m.rosterVisible = !m.rosterVisible
		m.layout()
		return m, nil
	case "focus-chat":
		m.focus = focusInput
		m.input.Focus()
		return m, textinput.Blink
	case "connect":
		return m.beginConnect(false)
	case "reconnect":
		return m.beginConnect(true)
	case "disconnect":
		_ = m.client.Disconnect()
		m.status = "disconnecting…"
		return m, nil
	case "join-room":
		m.prompt = promptJoinRoom
		m.promptHint = "room@conference.example[/nick]"
		m.promptIn.EchoMode = textinput.EchoNormal
		if m.pendingInv != "" {
			m.promptIn.SetValue(m.pendingInv)
		}
		m.promptIn.Focus()
		return m, textinput.Blink
	case "leave-room":
		if m.activeJID == "" {
			m.status = "no active room"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			err := client.LeaveRoom(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "left " + jid}
		}
	case "set-subject":
		m.prompt = promptSubject
		m.promptHint = "new room subject"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.Focus()
		return m, textinput.Blink
	case "fetch-history":
		if m.activeJID == "" {
			m.status = "select a chat first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		m.status = "fetching history…"
		return m, func() tea.Msg {
			err := client.FetchHistory(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "history loaded"}
		}
	case "upload-file":
		if !m.client.UploadAvailable() {
			m.status = "no upload service"
			return m, nil
		}
		m.prompt = promptUpload
		m.promptHint = "path to file"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.Focus()
		return m, textinput.Blink
	case "block":
		m.prompt = promptBlock
		m.promptHint = "jid to block (empty = active)"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.Focus()
		return m, textinput.Blink
	case "unblock":
		m.prompt = promptUnblock
		m.promptHint = "jid to unblock"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.Focus()
		return m, textinput.Blink
	case "show-blocklist":
		if len(m.blocked) == 0 {
			m.status = "blocklist empty"
		} else {
			m.status = "blocked: " + strings.Join(m.blocked, ", ")
		}
		return m, nil
	case "correct-last":
		if m.lastOutID[m.activeJID] == "" {
			m.status = "no outgoing message to correct"
			return m, nil
		}
		m.prompt = promptCorrect
		m.promptHint = "corrected message text"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.Focus()
		return m, textinput.Blink
	case "mark-displayed":
		list := m.messages[m.activeJID]
		var lastIn string
		for i := len(list) - 1; i >= 0; i-- {
			if !list[i].Out {
				lastIn = list[i].ID
				break
			}
		}
		if lastIn == "" {
			m.status = "no inbound message"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			_ = client.SendDisplayed(ctx, jid, lastIn)
			return doneMsg{ok: "displayed sent"}
		}
	}
	m.status = "unknown command: " + id
	return m, nil
}

func (m Model) beginConnect(reconnect bool) (tea.Model, tea.Cmd) {
	if m.client.Connected() {
		m.status = "already connected"
		return m, nil
	}
	if reconnect {
		if acct, pass, res, ok := m.client.SavedCredentials(); ok {
			_ = res
			client, ctx := m.client, m.ctx
			return m, func() tea.Msg {
				err := client.Connect(ctx, acct, pass, res)
				return doneMsg{err: err, ok: "reconnected"}
			}
		}
		if pass := os.Getenv("NURIX_PASSWORD"); pass != "" {
			return m, m.connectCmd(pass)
		}
	}
	if _, ok := m.cfg.PrimaryAccount(); !ok {
		m.status = "no account in config"
		return m, nil
	}
	if pass := os.Getenv("NURIX_PASSWORD"); pass != "" {
		return m, m.connectCmd(pass)
	}
	m.prompt = promptPassword
	m.promptHint = "account password"
	m.promptIn.EchoMode = textinput.EchoPassword
	m.promptIn.EchoCharacter = '•'
	m.promptIn.SetValue("")
	m.promptIn.Focus()
	return m, textinput.Blink
}

func (m Model) connectCmd(password string) tea.Cmd {
	acct, _ := m.cfg.PrimaryAccount()
	client, ctx := m.client, m.ctx
	return func() tea.Msg {
		err := client.Connect(ctx, acct.JID, password, acct.Resource)
		if err != nil {
			return doneMsg{err: err}
		}
		return doneMsg{ok: "connected"}
	}
}

func (m *Model) layout() {
	rosterW := 0
	if m.rosterVisible {
		rosterW = m.cfg.UI.RosterWidth
		if rosterW < 16 {
			rosterW = 16
		}
		if rosterW > m.width/2 {
			rosterW = m.width / 2
		}
	}
	chatW := m.width - rosterW - 1
	if chatW < 20 {
		chatW = 20
	}
	chatH := m.height - 4
	if chatH < 3 {
		chatH = 3
	}
	m.viewport.Width = chatW - 2
	m.viewport.Height = chatH - 2
	m.input.Width = chatW - 4
}

func (m Model) View() string {
	if m.width == 0 {
		return "loading…"
	}
	if m.prompt != promptNone {
		return m.viewPrompt()
	}
	main := m.viewMain()
	if m.paletteOpen {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.viewPalette(),
			lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(m.theme.Background))
	}
	if m.helpOpen {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.viewHelp(),
			lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(m.theme.Background))
	}
	return main
}

func (m Model) viewPrompt() string {
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(m.theme.Accent).Padding(1, 2).Width(min(56, m.width-4))
	title := m.promptHint
	if m.prompt == promptPassword {
		acct, _ := m.cfg.PrimaryAccount()
		title = "Connect as " + acct.JID
	}
	body := fmt.Sprintf("%s\n\n%s\n\nEnter confirm · Esc cancel", title, m.promptIn.View())
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box.Render(body))
}

func (m Model) viewMain() string {
	border := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(m.theme.Border).Foreground(m.theme.Foreground)
	rosterW := 0
	var rosterView string
	if m.rosterVisible {
		rosterW = m.cfg.UI.RosterWidth
		if rosterW < 16 {
			rosterW = 16
		}
		rosterView = border.Width(rosterW).Height(m.height - 2).Render(m.viewRoster(rosterW - 2))
	}
	title := m.activeJID
	if title == "" {
		title = "no chat selected"
	}
	if m.peerState == "composing" {
		title += "  (composing…)"
	} else if m.peerState == "paused" {
		title += "  (paused)"
	}
	for _, r := range m.roster {
		if r.JID == m.activeJID && r.IsRoom && r.Subject != "" {
			title += " — " + r.Subject
			break
		}
	}
	chatInner := lipgloss.JoinVertical(lipgloss.Left,
		m.viewport.View(),
		lipgloss.NewStyle().Foreground(m.theme.Cyan).Render(strings.Repeat("─", max(0, m.viewport.Width))),
		m.input.View(),
	)
	chatW := m.width - rosterW
	if rosterW > 0 {
		chatW--
	}
	if chatW < 20 {
		chatW = 20
	}
	chatBox := border.Width(chatW - 1).Height(m.height - 2).Render(
		lipgloss.JoinVertical(lipgloss.Left,
			lipgloss.NewStyle().Bold(true).Foreground(m.theme.Magenta).Render(" "+title),
			chatInner,
		),
	)
	var body string
	if m.rosterVisible {
		body = lipgloss.JoinHorizontal(lipgloss.Top, rosterView, chatBox)
	} else {
		body = chatBox
	}
	conn, connColor := "offline", m.theme.RosterOffline
	if m.connected {
		conn, connColor = "online", m.theme.RosterActive
	}
	status := lipgloss.NewStyle().Width(m.width).Background(m.theme.StatusBG).Foreground(m.theme.StatusFG).
		Render(fmt.Sprintf(" NuriX │ %s │ %s │ %s",
			lipgloss.NewStyle().Foreground(connColor).Render(conn), m.status, shortFocus(m.focus)))
	return lipgloss.JoinVertical(lipgloss.Left, body, status)
}

func shortFocus(f focusPane) string {
	switch f {
	case focusRoster:
		return "roster"
	case focusChat:
		return "chat"
	case focusInput:
		return "input"
	default:
		return ""
	}
}

func (m Model) viewRoster(width int) string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(m.theme.Cyan).Render("Roster"))
	b.WriteString("\n")
	if len(m.roster) == 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(m.theme.Comment).Render("  (empty)"))
		return b.String()
	}
	shownRoomHdr := false
	for i, item := range m.roster {
		if item.IsRoom && !shownRoomHdr {
			b.WriteString(lipgloss.NewStyle().Foreground(m.theme.Purple).Render("Rooms"))
			b.WriteString("\n")
			shownRoomHdr = true
		}
		name := displayName(item)
		if len(name) > width-4 {
			name = name[:max(0, width-4)]
		}
		marker := presenceMarker(item.Presence)
		if item.IsRoom {
			marker = "#"
		}
		line := fmt.Sprintf("%s %s", marker, name)
		style := lipgloss.NewStyle().Foreground(presenceColor(m.theme, item.Presence))
		if i == m.rosterCursor {
			style = style.Bold(true).Background(m.theme.Selection).Foreground(m.theme.Foreground)
		}
		b.WriteString(style.Render(line))
		b.WriteString("\n")
	}
	return b.String()
}

func presenceMarker(p string) string {
	switch p {
	case "available", "":
		return "●"
	case "away", "xa":
		return "◐"
	case "dnd":
		return "⊗"
	default:
		return "○"
	}
}

func presenceColor(t ui.Theme, p string) lipgloss.Color {
	switch p {
	case "available", "":
		return t.RosterActive
	case "away", "xa", "dnd":
		return t.RosterAway
	default:
		return t.RosterOffline
	}
}

func (m Model) viewPalette() string {
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(m.theme.Magenta).
		Background(m.theme.PaletteBG).Padding(1, 2).Width(min(72, m.width-4))
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(m.theme.Magenta).Render("NuriX Command Palette"),
		m.paletteQuery.View(),
		"",
	}
	for i, c := range m.paletteItems {
		if i >= 14 {
			break
		}
		line := fmt.Sprintf("%-20s %s", c.Title, c.Description)
		style := lipgloss.NewStyle().Foreground(m.theme.Foreground)
		if i == m.paletteCursor {
			style = style.Foreground(m.theme.PaletteBG).Background(m.theme.PaletteSelected).Bold(true)
		}
		lines = append(lines, style.Render(line))
	}
	if len(m.paletteItems) == 0 {
		lines = append(lines, lipgloss.NewStyle().Foreground(m.theme.Comment).Render("no matches"))
	}
	return box.Render(strings.Join(lines, "\n"))
}

func (m Model) viewHelp() string {
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(m.theme.Cyan).Padding(1, 2).Width(min(64, m.width-4))
	text := `NuriX Help (Phase 1)

Ctrl+P     Command Palette
?          Toggle help
Tab        Cycle focus
j/k ↑↓     Roster navigation
i/Enter    Focus message input
e          Correct last outgoing
r          Toggle roster
q/Ctrl+C   Quit

Palette: Connect, Reconnect, Join/Leave Room,
Fetch History, Upload File, Block/Unblock,
Correct Last, Mark Displayed

/me action   action-line rendering
Password: prompt or NURIX_PASSWORD`
	return box.Render(text)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// BuiltinThemesDir resolves themes shipped with the binary.
func BuiltinThemesDir() string {
	candidates := []string{"themes", filepath.Join("..", "themes")}
	if exe, err := os.Executable(); err == nil {
		candidates = append([]string{filepath.Join(filepath.Dir(exe), "themes")}, candidates...)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	return "themes"
}
