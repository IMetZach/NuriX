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
	"gitlab.com/nurinet/nurix/internal/storage"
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
	promptSearch
	promptAdhoc
	promptRegenConfirm
	promptStatusText
	promptInvite
	promptMood
)

type storedMsg struct {
	ID            string
	Body          string
	Out           bool
	Nick          string
	Carbon        bool
	History       bool
	IsMe          bool
	IsURL         bool
	Receipt       string
	Displayed     bool
	Time          time.Time
	Encrypted     bool
	Decrypted     bool
	Undecryptable bool
	PlaintextHint bool
}

// Model is the root Bubble Tea model.
type Model struct {
	cfg      config.Config
	theme    ui.Theme
	registry *command.Registry
	client   *xmppclient.Client
	log      *slog.Logger
	ctx      context.Context

	width, height  int
	rosterVisible  bool
	membersVisible bool
	focus          focusPane
	status         string
	peerState      string
	connected      bool
	helpOpen       bool

	roster       []xmppclient.RosterItem
	rosterCursor int
	activeJID    string
	occupants    []xmppclient.OccupantInfo // participants for active MUC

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

	switchOpen   bool
	switchQuery  textinput.Model
	switchItems  []xmppclient.RosterItem
	switchCursor int
	recent       map[string]time.Time

	prompt     promptKind
	promptIn   textinput.Model
	promptHint string
	blocked    []string
	pendingInv string
	bookmarks  []xmppclient.BookmarkInfo

	store            *storage.Store
	manualDisconnect bool
	reconnecting     bool
	reconnectAttempt int
	unread           map[string]int
	ownPresence      string // show value for status bar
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

	sq := textinput.New()
	sq.Placeholder = "Jump to a chat"
	sq.CharLimit = 200
	sq.Width = 40

	store, err := storage.Open()
	if err != nil && log != nil {
		log.Warn("message store", "err", err)
	}

	m := Model{
		cfg:            cfg,
		theme:          theme,
		registry:       command.NewRegistry(),
		client:         client,
		log:            log,
		ctx:            context.Background(),
		rosterVisible:  cfg.UI.ShowRoomList,
		membersVisible: cfg.UI.ShowMembers,
		focus:          focusRoster,
		status:         "ready — Ctrl+P palette, ? help",
		messages:       make(map[string][]storedMsg),
		lastOutID:      make(map[string]string),
		unread:         make(map[string]int),
		ownPresence:    "online",
		viewport:       viewport.New(40, 10),
		input:          in,
		paletteQuery:   pq,
		switchQuery:    sq,
		recent:         map[string]time.Time{},
		promptIn:       pr,
		store:          store,
	}
	m.client.SetOMEMOEnabled(cfg.Features.OMEMO)
	m.client.SetOXEnabled(cfg.Features.OX)
	m.registerCommands()
	m.paletteItems = m.registry.All()
	return m
}

func (m *Model) registerCommands() {
	cmds := []command.Command{
		{ID: "quit", Title: "Quit", Description: "Exit nurix", Category: "App", Aliases: []string{"exit", "q"}},
		{ID: "help", Title: "Help", Description: "Toggle help overlay", Category: "App", Aliases: []string{"?"}},
		{ID: "toggle-roster", Title: "Toggle left sidebar", Description: "Show or hide direct messages and group chats", Category: "View", Aliases: []string{"roster", "toggle-left"}},
		{ID: "toggle-right", Title: "Toggle right sidebar", Description: "Show or hide members", Category: "View"},
		{ID: "jump", Title: "Jump to chat", Description: "Quick switcher", Category: "View", Aliases: []string{"switch", "switcher"}},
		{ID: "url-grabber", Title: "Toggle URL grabber", Description: "Save links from this chat", Category: "Chat"},
		{ID: "focus-chat", Title: "Focus Chat Input", Description: "Focus the message composer", Category: "UI"},
		{ID: "connect", Title: "Connect", Description: "Connect to XMPP account", Category: "Account", Aliases: []string{"login"}},
		{ID: "disconnect", Title: "Disconnect", Description: "Disconnect from XMPP", Category: "Account"},
		{ID: "reconnect", Title: "Reconnect", Description: "Reconnect using saved credentials", Category: "Account"},
		{ID: "join-room", Title: "Join Room", Description: "Join a MUC (room@service[/nick])", Category: "Room", Aliases: []string{"join", "muc"}},
		{ID: "leave-room", Title: "Leave Room", Description: "Leave the active MUC", Category: "Room", Aliases: []string{"leave"}},
		{ID: "set-subject", Title: "Set Subject", Description: "Set active room subject", Category: "Room"},
		{ID: "fetch-history", Title: "Fetch History", Description: "Load MAM history for active chat", Category: "Chat", Aliases: []string{"mam", "history"}},
		{ID: "fetch-more-history", Title: "Fetch More History", Description: "Load older MAM page (RSM)", Category: "Chat"},
		{ID: "upload-file", Title: "Upload File", Description: "HTTP upload a file to active chat", Category: "Chat", Aliases: []string{"upload"}},
		{ID: "invite-room", Title: "Invite to Room", Description: "Send direct MUC invite for active room", Category: "Room"},
		{ID: "presence-available", Title: "Set Available", Description: "Set presence to available/online", Category: "Account"},
		{ID: "presence-away", Title: "Set Away", Description: "Set presence to away", Category: "Account"},
		{ID: "presence-xa", Title: "Set Extended Away", Description: "Set presence to xa", Category: "Account"},
		{ID: "presence-dnd", Title: "Set Do Not Disturb", Description: "Set presence to dnd", Category: "Account"},
		{ID: "set-status-text", Title: "Set Status Text", Description: "Set free-form presence status text", Category: "Account"},
		{ID: "set-mood", Title: "Set Mood", Description: "Publish PEP User Mood (XEP-0107)", Category: "XEP"},
		{ID: "clear-mood", Title: "Clear Mood", Description: "Clear published PEP mood", Category: "XEP"},
		{ID: "fetch-mood", Title: "Fetch Contact Mood", Description: "Fetch active contact PEP mood", Category: "XEP"},
		{ID: "block", Title: "Block JID", Description: "Add a JID to the blocklist", Category: "Account"},
		{ID: "unblock", Title: "Unblock JID", Description: "Remove a JID from the blocklist", Category: "Account"},
		{ID: "show-blocklist", Title: "Show Blocklist", Description: "List blocked JIDs", Category: "Account"},
		{ID: "correct-last", Title: "Correct Last Message", Description: "Edit your last outgoing message", Category: "Chat", Aliases: []string{"correct"}},
		{ID: "mark-displayed", Title: "Mark Displayed", Description: "Send displayed marker for last inbound", Category: "Chat"},
		{ID: "bookmark-room", Title: "Bookmark Room", Description: "Save active MUC to PEP bookmarks", Category: "Room"},
		{ID: "remove-bookmark", Title: "Remove Bookmark", Description: "Delete bookmark for active room", Category: "Room"},
		{ID: "list-bookmarks", Title: "List Bookmarks", Description: "Show PEP conference bookmarks", Category: "Room"},
		{ID: "search-messages", Title: "Search Messages", Description: "Search local message store", Category: "Chat", Aliases: []string{"search"}},
		{ID: "list-adhoc", Title: "List Ad-Hoc Commands", Description: "Discover ad-hoc commands on account domain", Category: "XEP"},
		{ID: "run-adhoc", Title: "Run Ad-Hoc Command", Description: "Execute ad-hoc command (node on domain)", Category: "XEP"},
		{ID: "fetch-avatar", Title: "Fetch Avatar", Description: "Download PEP/vcard avatar for active contact", Category: "Chat"},
		{ID: "view-avatar", Title: "View Avatar Path", Description: "Show cached avatar path for active contact", Category: "Chat"},
		{ID: "last-activity", Title: "Last Activity", Description: "Query idle/last-seen for active contact", Category: "Chat"},
		{ID: "send-attention", Title: "Send Attention", Description: "Nudge the active contact (XEP-0224)", Category: "Chat"},
		{ID: "omemo-fingerprint", Title: "Show Fingerprints", Description: "Local + active contact OMEMO fingerprints", Category: "Crypto"},
		{ID: "omemo-verify", Title: "Verify Contact", Description: "Mark active contact identity as trusted", Category: "Crypto"},
		{ID: "omemo-distrust", Title: "Distrust Contact", Description: "Mark active contact identity as untrusted", Category: "Crypto"},
		{ID: "omemo-devices", Title: "List Devices", Description: "List OMEMO devices for active contact", Category: "Crypto"},
		{ID: "omemo-require", Title: "Toggle OMEMO Required", Description: "Refuse plaintext for active contact", Category: "Crypto"},
		{ID: "omemo-regenerate", Title: "Regenerate Keys", Description: "Rotate local OMEMO identity (destructive)", Category: "Crypto"},
		{ID: "ox-fingerprint", Title: "OX Fingerprint", Description: "Show local OpenPGP fingerprint", Category: "Crypto"},
		{ID: "ox-publish", Title: "Publish OX Key", Description: "Publish OpenPGP public key to PEP", Category: "Crypto"},
		{ID: "ox-fetch-peer", Title: "Fetch Peer OX Key", Description: "Download active contact OX public key", Category: "Crypto"},
		{ID: "ox-prefer", Title: "Toggle Prefer OX", Description: "Prefer OX over OMEMO for active contact", Category: "Crypto"},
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
type reconnectMsg struct{}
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
		cmd := m.applyEvent(xmppclient.Event(msg))
		return m, tea.Batch(cmd, waitEvent(m.client))
	case reconnectMsg:
		return m.doReconnect()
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
			if m.reconnecting && !m.connected && !m.manualDisconnect {
				m.reconnectAttempt++
				delay := reconnectDelay(m.reconnectAttempt)
				m.status = fmt.Sprintf("reconnect failed — retry in %s", delay)
				return m, tea.Tick(delay, func(time.Time) tea.Msg { return reconnectMsg{} })
			}
		} else if msg.ok != "" {
			m.status = msg.ok
			if strings.HasPrefix(msg.ok, "presence: ") {
				m.ownPresence = strings.TrimPrefix(msg.ok, "presence: ")
			}
			if msg.ok == "connected" || msg.ok == "reconnected" {
				m.reconnecting = false
				m.reconnectAttempt = 0
				m.manualDisconnect = false
				m.ownPresence = "online"
			}
		}
		return m, nil
	case tea.KeyMsg:
		if m.prompt != promptNone {
			return m.updatePrompt(msg)
		}
		if m.paletteOpen {
			return m.updatePalette(msg)
		}
		if m.switchOpen {
			return m.updateSwitch(msg)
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
	case promptSearch:
		if val == "" {
			m.status = "query required"
			return m, nil
		}
		results, err := m.store.Search(val, 20)
		if err != nil {
			m.status = "search: " + err.Error()
			return m, nil
		}
		if len(results) == 0 {
			m.status = "no matches for " + val
			return m, nil
		}
		lines := make([]string, 0, len(results))
		for _, r := range results {
			snippet := r.Body
			if len(snippet) > 40 {
				snippet = snippet[:40] + "…"
			}
			lines = append(lines, fmt.Sprintf("%s [%s] %s", r.Time.Format("01-02 15:04"), r.Conv, snippet))
		}
		m.status = fmt.Sprintf("%d hits", len(results))
		m.viewport.SetContent(strings.Join(lines, "\n"))
		m.viewport.GotoTop()
		return m, nil
	case promptAdhoc:
		if val == "" {
			m.status = "command node required"
			return m, nil
		}
		domain := ""
		if local := m.client.LocalJID(); local != "" {
			if j, err := parseBareDomain(local); err == nil {
				domain = j
			}
		}
		if domain == "" {
			if acct, ok := m.cfg.PrimaryAccount(); ok {
				domain = domainOf(acct.JID)
			}
		}
		if domain == "" {
			m.status = "no domain for ad-hoc"
			return m, nil
		}
		node := val
		return m, func() tea.Msg {
			msg, err := client.ExecuteAdHoc(ctx, domain, node)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: msg}
		}
	case promptRegenConfirm:
		if strings.ToLower(val) != "yes" {
			m.status = "key regenerate cancelled"
			return m, nil
		}
		return m, func() tea.Msg {
			err := client.OMEMORegenerateKeys(ctx)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "omemo keys regenerated"}
		}
	case promptStatusText:
		show, _ := m.client.CurrentPresence()
		return m, func() tea.Msg {
			err := client.SetPresence(ctx, show, val)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "status text updated"}
		}
	case promptInvite:
		if val == "" {
			m.status = "invitee JID required"
			return m, nil
		}
		if m.activeJID == "" || !m.client.IsJoinedRoom(m.activeJID) {
			m.status = "select a joined room first"
			return m, nil
		}
		room := m.activeJID
		return m, func() tea.Msg {
			err := client.InviteToRoom(ctx, room, val, "")
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "invited " + val}
		}
	case promptMood:
		parts := strings.Fields(val)
		mood := ""
		text := ""
		if len(parts) > 0 {
			mood = parts[0]
			text = strings.TrimSpace(strings.TrimPrefix(val, parts[0]))
		}
		return m, func() tea.Msg {
			err := client.SetMood(ctx, mood, text)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "mood published"}
		}
	}
	return m, nil
}

func domainOf(jidStr string) string {
	if i := strings.Index(jidStr, "@"); i >= 0 && i+1 < len(jidStr) {
		rest := jidStr[i+1:]
		if j := strings.Index(rest, "/"); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	return jidStr
}

func parseBareDomain(full string) (string, error) {
	d := domainOf(full)
	if d == "" {
		return "", fmt.Errorf("no domain")
	}
	return d, nil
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
	if key == "ctrl+p" || key == m.cfg.Keybindings.CommandPalette {
		return m.openPalette()
	}
	if m.switcherKey(key) {
		return m.openSwitcher()
	}
	if key == m.cfg.Keybindings.ToggleRoomList || key == "ctrl+b" {
		m.rosterVisible = !m.rosterVisible
		m.layout()
		return m, nil
	}
	if key == m.cfg.Keybindings.ToggleMembers || key == "ctrl+shift+b" {
		m.membersVisible = !m.membersVisible
		m.layout()
		return m, nil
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
		if m.focus == focusRoster && m.rosterCursor < selectableCount(sidebarLines(m.roster))-1 {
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
	line, ok := chatAt(sidebarLines(m.roster), m.rosterCursor)
	if !ok {
		return nil
	}
	m.activeJID = line.JID
	m.peerState = ""
	if m.unread != nil {
		delete(m.unread, m.activeJID)
	}
	m.refreshOccupants()
	m.loadLocalHistory(m.activeJID)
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

func (m *Model) refreshOccupants() {
	if m.activeJID == "" || !m.client.IsJoinedRoom(m.activeJID) {
		m.occupants = nil
		return
	}
	m.occupants = m.client.RoomOccupants(m.activeJID)
}

func (m *Model) loadLocalHistory(conv string) {
	if m.store == nil || conv == "" {
		return
	}
	if len(m.messages[conv]) > 0 {
		return
	}
	rows, err := m.store.Recent(conv, 100)
	if err != nil || len(rows) == 0 {
		return
	}
	list := make([]storedMsg, 0, len(rows))
	for _, r := range rows {
		list = append(list, storedMsg{
			ID: r.ID, Body: r.Body, Out: r.Out, Nick: r.Nick, Time: r.Time, History: true,
		})
	}
	m.messages[conv] = list
}

func (m *Model) refreshChat() {
	lines := make([]string, 0, len(m.messages[m.activeJID]))
	for _, msg := range m.messages[m.activeJID] {
		lines = append(lines, m.formatMsg(msg))
	}
	m.viewport.SetContent(strings.Join(lines, "\n"))
	m.viewport.GotoBottom()
}

func (m Model) formatMsg(msg storedMsg) string {
	ts := msg.Time.Format("15:04")
	enc := ""
	if msg.Undecryptable {
		enc = "⚠ "
	} else if msg.Encrypted && msg.Decrypted {
		enc = "🔒 "
	} else if msg.PlaintextHint {
		enc = "🔓 "
	}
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
		colored := lipgloss.NewStyle().Foreground(ui.NickColor(nick)).Render(nick)
		return fmt.Sprintf("%s %s* %s %s", ts, enc, colored, action)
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
		who = lipgloss.NewStyle().Foreground(ui.NickColor(msg.Nick)).Render(msg.Nick) + ": "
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
	} else if !msg.Undecryptable {
		body = ui.StyleMessage(body, m.cfg.UI.MessageStyle)
	}
	return fmt.Sprintf("%s %s%s %s%s%s", ts, enc, prefix, who, body, suffix)
}

func (m *Model) applyEvent(ev xmppclient.Event) tea.Cmd {
	switch ev.Type {
	case xmppclient.EventConnected:
		m.connected = true
		m.reconnecting = false
		m.reconnectAttempt = 0
		m.manualDisconnect = false
		m.ownPresence = "online"
		m.status = ev.Message
	case xmppclient.EventDisconnected:
		m.connected = false
		m.ownPresence = "offline"
		m.status = ev.Message
		if m.manualDisconnect {
			m.reconnecting = false
			return nil
		}
		if _, _, _, ok := m.client.SavedCredentials(); !ok {
			return nil
		}
		m.reconnecting = true
		m.reconnectAttempt++
		delay := reconnectDelay(m.reconnectAttempt)
		m.status = fmt.Sprintf("disconnected — reconnect in %s (attempt %d)", delay, m.reconnectAttempt)
		return tea.Tick(delay, func(time.Time) tea.Msg { return reconnectMsg{} })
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
			if m.activeJID == "" && selectableCount(sidebarLines(m.roster)) > 0 {
				m.rosterCursor = 0
				_ = m.selectRoster()
			} else if m.activeJID != "" {
				m.rosterCursor = cursorForJID(sidebarLines(m.roster), m.activeJID)
			}
			m.refreshOccupants()
		}
		if ev.Message != "" {
			m.status = ev.Message
		}
	case xmppclient.EventOccupants:
		if ev.Message == m.activeJID {
			m.occupants = ev.Occupants
		}
	case xmppclient.EventBookmarks:
		m.bookmarks = ev.Bookmarks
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
		if !ev.Chat.Out && !ev.Chat.IsHistory {
			key := ev.Chat.ConvJID
			if key == "" {
				key = ev.Chat.From
			}
			if key != "" && key != m.activeJID {
				if m.unread == nil {
					m.unread = make(map[string]int)
				}
				m.unread[key]++
			}
		}
	case xmppclient.EventMessageUpdate:
		m.updateMessage(ev.Chat)
	case xmppclient.EventAttention:
		m.status = ev.Message
		return func() tea.Msg {
			_, _ = fmt.Fprint(os.Stderr, "\a")
			return nil
		}
	}
	return nil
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

func (m Model) doReconnect() (tea.Model, tea.Cmd) {
	if m.connected || m.manualDisconnect {
		return m, nil
	}
	acct, pass, res, ok := m.client.SavedCredentials()
	if !ok {
		m.status = "reconnect: no saved credentials"
		m.reconnecting = false
		return m, nil
	}
	m.status = fmt.Sprintf("reconnecting… (attempt %d)", m.reconnectAttempt)
	client, ctx := m.client, m.ctx
	return m, func() tea.Msg {
		err := client.Connect(ctx, acct, pass, res)
		if err != nil {
			return doneMsg{err: err}
		}
		return doneMsg{ok: "reconnected"}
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
	if m.recent == nil {
		m.recent = map[string]time.Time{}
	}
	when := chat.Time
	if when.IsZero() {
		when = time.Now()
	}
	m.recent[key] = when
	m.noteGrab(key, chat.Body)
	sm := storedMsg{
		ID: chat.ID, Body: chat.Body, Out: chat.Out, Nick: chat.Nick,
		Carbon: chat.Carbon, History: chat.IsHistory, IsMe: chat.IsMe, IsURL: chat.IsURL,
		Receipt: chat.Receipt, Time: chat.Time,
		Encrypted: chat.Encrypted, Decrypted: chat.Decrypted,
		Undecryptable: chat.Undecryptable, PlaintextHint: chat.PlaintextHint,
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
	if m.store != nil && chat.ID != "" && !chat.IsHistory {
		_ = m.store.Save(storage.Message{
			ID: chat.ID, Conv: key, Body: chat.Body, Nick: chat.Nick,
			Out: chat.Out, MUC: chat.IsMUC, Time: sm.Time,
		})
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
	if item.Name != "" && item.Name != item.JID {
		return item.Name
	}
	if item.IsRoom {
		if at := strings.IndexByte(item.JID, '@'); at > 0 {
			return item.JID[:at]
		}
	}
	if item.Name != "" {
		return item.Name
	}
	return item.JID
}

func (m Model) setPresenceCmd(show, status string) (tea.Model, tea.Cmd) {
	client, ctx := m.client, m.ctx
	return m, func() tea.Msg {
		err := client.SetPresence(ctx, show, status)
		if err != nil {
			return doneMsg{err: err}
		}
		label := xmppclient.PresenceLabel(show)
		return doneMsg{ok: "presence: " + label}
	}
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
	case "toggle-right":
		m.membersVisible = !m.membersVisible
		m.layout()
		return m, nil
	case "jump":
		return m.openSwitcher()
	case "url-grabber":
		return m.toggleGrab()
	case "focus-chat":
		m.focus = focusInput
		m.input.Focus()
		return m, textinput.Blink
	case "connect":
		return m.beginConnect(false)
	case "reconnect":
		return m.beginConnect(true)
	case "disconnect":
		m.manualDisconnect = true
		m.reconnecting = false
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
	case "fetch-more-history":
		if m.activeJID == "" {
			m.status = "select a chat first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		m.status = "fetching more history…"
		return m, func() tea.Msg {
			err := client.FetchMoreHistory(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "more history loaded"}
		}
	case "invite-room":
		if m.activeJID == "" || !m.client.IsJoinedRoom(m.activeJID) {
			m.status = "select a joined room first"
			return m, nil
		}
		m.prompt = promptInvite
		m.promptHint = "invitee JID"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.SetValue("")
		m.promptIn.Focus()
		return m, textinput.Blink
	case "presence-available":
		return m.setPresenceCmd("", "")
	case "presence-away":
		return m.setPresenceCmd("away", "")
	case "presence-xa":
		return m.setPresenceCmd("xa", "")
	case "presence-dnd":
		return m.setPresenceCmd("dnd", "")
	case "set-status-text":
		m.prompt = promptStatusText
		m.promptHint = "presence status text"
		m.promptIn.EchoMode = textinput.EchoNormal
		_, st := m.client.CurrentPresence()
		m.promptIn.SetValue(st)
		m.promptIn.Focus()
		return m, textinput.Blink
	case "set-mood":
		m.prompt = promptMood
		m.promptHint = "mood [text] (e.g. happy coffee)"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.SetValue("")
		m.promptIn.Focus()
		return m, textinput.Blink
	case "clear-mood":
		client, ctx := m.client, m.ctx
		return m, func() tea.Msg {
			err := client.SetMood(ctx, "", "")
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "mood cleared"}
		}
	case "fetch-mood":
		if m.activeJID == "" {
			m.status = "select a contact first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			mood, text, err := client.FetchMood(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			msg := "mood " + jid + ": " + mood
			if text != "" {
				msg += " — " + text
			}
			return doneMsg{ok: msg}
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
	case "bookmark-room":
		if m.activeJID == "" {
			m.status = "select a room first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		name := displayName(xmppclient.RosterItem{JID: jid})
		for _, r := range m.roster {
			if r.JID == jid {
				name = displayName(r)
				break
			}
		}
		return m, func() tea.Msg {
			err := client.PublishBookmark(ctx, jid, name, "", true)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "bookmarked " + jid}
		}
	case "remove-bookmark":
		if m.activeJID == "" {
			m.status = "select a room first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			err := client.DeleteBookmark(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "bookmark removed"}
		}
	case "list-bookmarks":
		client, ctx := m.client, m.ctx
		return m, func() tea.Msg {
			list, err := client.FetchBookmarks(ctx)
			if err != nil {
				return doneMsg{err: err}
			}
			if len(list) == 0 {
				return doneMsg{ok: "no bookmarks"}
			}
			parts := make([]string, 0, len(list))
			for _, b := range list {
				tag := ""
				if b.Autojoin {
					tag = " (autojoin)"
				}
				label := b.Name
				if label == "" {
					label = b.JID
				}
				parts = append(parts, label+tag)
			}
			return doneMsg{ok: "bookmarks: " + strings.Join(parts, ", ")}
		}
	case "search-messages":
		m.prompt = promptSearch
		m.promptHint = "search local messages"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.SetValue("")
		m.promptIn.Focus()
		return m, textinput.Blink
	case "list-adhoc":
		domain := ""
		if local := m.client.LocalJID(); local != "" {
			domain = domainOf(local)
		}
		if domain == "" {
			if acct, ok := m.cfg.PrimaryAccount(); ok {
				domain = domainOf(acct.JID)
			}
		}
		if domain == "" {
			m.status = "connect first"
			return m, nil
		}
		client, ctx := m.client, m.ctx
		return m, func() tea.Msg {
			cmds, err := client.FetchAdHocCommands(ctx, domain)
			if err != nil {
				return doneMsg{err: err}
			}
			if len(cmds) == 0 {
				return doneMsg{ok: "no ad-hoc commands on " + domain}
			}
			parts := make([]string, 0, len(cmds))
			for _, c := range cmds {
				parts = append(parts, c.Node)
			}
			return doneMsg{ok: "adhoc: " + strings.Join(parts, ", ")}
		}
	case "run-adhoc":
		m.prompt = promptAdhoc
		m.promptHint = "ad-hoc command node"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.SetValue("")
		m.promptIn.Focus()
		return m, textinput.Blink
	case "fetch-avatar":
		if m.activeJID == "" {
			m.status = "select a contact first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			path, err := client.FetchAvatar(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "avatar: " + path}
		}
	case "view-avatar":
		if m.activeJID == "" {
			m.status = "select a contact first"
			return m, nil
		}
		path := storage.AvatarPath(m.activeJID)
		if !storage.HasAvatar(m.activeJID) {
			m.status = "no cached avatar — try Fetch Avatar"
			return m, nil
		}
		m.status = "avatar: " + path
		return m, nil
	case "last-activity":
		if m.activeJID == "" {
			m.status = "select a contact first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			r, err := client.QueryLastActivity(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "last activity " + jid + ": " + xmppclient.FormatLastActivity(r)}
		}
	case "send-attention":
		if m.activeJID == "" {
			m.status = "select a contact first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			if err := client.SendAttention(ctx, jid); err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "attention sent to " + jid}
		}
	case "omemo-fingerprint":
		if !m.client.OMEMOEnabled() {
			m.status = "omemo disabled — set features.omemo=true"
			return m, nil
		}
		client, ctx, active := m.client, m.ctx, m.activeJID
		return m, func() tea.Msg {
			local, err := client.OMEMOLocalFingerprint(ctx)
			if err != nil {
				return doneMsg{err: err}
			}
			msg := "local: " + local
			if active != "" {
				fp, err := client.OMEMOContactFingerprint(ctx, active, 0)
				if err != nil {
					msg += " | peer: " + err.Error()
				} else {
					msg += " | peer: " + fp
				}
			}
			return doneMsg{ok: msg}
		}
	case "omemo-verify":
		if m.activeJID == "" || !m.client.OMEMOEnabled() {
			m.status = "select contact (omemo on)"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			err := client.OMEMOSetTrust(ctx, jid, 0, true)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "verified " + jid}
		}
	case "omemo-distrust":
		if m.activeJID == "" || !m.client.OMEMOEnabled() {
			m.status = "select contact (omemo on)"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			err := client.OMEMOSetTrust(ctx, jid, 0, false)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "distrusted " + jid}
		}
	case "omemo-devices":
		if m.activeJID == "" || !m.client.OMEMOEnabled() {
			m.status = "select contact (omemo on)"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			ids, err := client.OMEMOListDevices(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			if len(ids) == 0 {
				return doneMsg{ok: "no devices for " + jid}
			}
			parts := make([]string, len(ids))
			for i, id := range ids {
				parts[i] = fmt.Sprintf("%d", id)
			}
			return doneMsg{ok: "devices: " + strings.Join(parts, ", ")}
		}
	case "omemo-require":
		if m.activeJID == "" || !m.client.OMEMOEnabled() {
			m.status = "select contact (omemo on)"
			return m, nil
		}
		jid := m.activeJID
		next := !m.client.OMEMOIsRequired(jid)
		if err := m.client.OMEMOSetRequired(jid, next); err != nil {
			m.status = err.Error()
			return m, nil
		}
		if next {
			m.status = "omemo required for " + jid
		} else {
			m.status = "omemo optional for " + jid
		}
		return m, nil
	case "omemo-regenerate":
		if !m.client.OMEMOEnabled() {
			m.status = "omemo disabled"
			return m, nil
		}
		m.prompt = promptRegenConfirm
		m.promptHint = "type yes to regenerate OMEMO keys"
		m.promptIn.EchoMode = textinput.EchoNormal
		m.promptIn.SetValue("")
		m.promptIn.Focus()
		return m, textinput.Blink
	case "ox-fingerprint":
		fp, err := m.client.OXFingerprint()
		if err != nil {
			m.status = err.Error()
			return m, nil
		}
		m.status = "ox fp: " + fp
		return m, nil
	case "ox-publish":
		client, ctx := m.client, m.ctx
		return m, func() tea.Msg {
			err := client.OXPublish(ctx)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "ox key published"}
		}
	case "ox-fetch-peer":
		if m.activeJID == "" {
			m.status = "select a contact first"
			return m, nil
		}
		jid, client, ctx := m.activeJID, m.client, m.ctx
		return m, func() tea.Msg {
			err := client.OXFetchPeer(ctx, jid)
			if err != nil {
				return doneMsg{err: err}
			}
			return doneMsg{ok: "ox key fetched for " + jid}
		}
	case "ox-prefer":
		if m.activeJID == "" {
			m.status = "select a contact first"
			return m, nil
		}
		jid := m.activeJID
		// Toggle prefer: set true; calling again sets false via PreferOX check isn't exposed —
		// always enable prefer for simplicity, second call disables by SetPrefer(false) if we track.
		err := m.client.OXSetPrefer(jid, true)
		if err != nil {
			m.status = err.Error()
			return m, nil
		}
		m.status = "prefer OX for " + jid
		return m, nil
	}
	m.status = "unknown command: " + id
	return m, nil
}

func (m Model) beginConnect(reconnect bool) (tea.Model, tea.Cmd) {
	if m.client.Connected() {
		m.status = "already connected"
		return m, nil
	}
	m.manualDisconnect = false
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
	memberW := 0
	if m.membersVisible {
		memberW = m.cfg.UI.MemberListWidth
		if memberW < 12 {
			memberW = 12
		}
	}
	chatW := m.width - rosterW - memberW - 1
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
	if m.switchOpen {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.viewSwitch(),
			lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(m.theme.Background))
	}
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
	memberW := 0
	var memberView string
	if m.membersVisible {
		memberW = m.cfg.UI.MemberListWidth
		if memberW < 12 {
			memberW = 12
		}
		memberView = border.Width(memberW).Height(m.height - 2).Render(m.viewMembers(memberW - 2))
	}
	chatW := m.width - rosterW - memberW
	if rosterW > 0 {
		chatW--
	}
	if memberW > 0 {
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
	parts := make([]string, 0, 3)
	if rosterW > 0 {
		parts = append(parts, rosterView)
	}
	parts = append(parts, chatBox)
	if memberW > 0 {
		parts = append(parts, memberView)
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	conn, connColor := "offline", m.theme.RosterOffline
	if m.connected {
		label := m.ownPresence
		if label == "" {
			label = "online"
		}
		conn = label
		connColor = m.theme.RosterActive
		switch label {
		case "away", "xa":
			connColor = m.theme.RosterAway
		case "dnd":
			connColor = m.theme.RosterOffline
		}
	}
	crypto := ""
	if m.client.OMEMOEnabled() && m.client.OXEnabled() {
		crypto = " │ 🔒omemo+ox"
	} else if m.client.OMEMOEnabled() {
		crypto = " │ 🔒omemo"
	} else if m.client.OXEnabled() {
		crypto = " │ 🔒ox"
	}
	grab := ""
	if m.grabbing(m.activeJID) {
		grab = " │ url grabber on"
	}
	status := lipgloss.NewStyle().Width(m.width).Background(m.theme.StatusBG).Foreground(m.theme.StatusFG).
		Render(fmt.Sprintf(" NuriX │ %s │ %s │ %s%s%s",
			lipgloss.NewStyle().Foreground(connColor).Render(conn), m.status, shortFocus(m.focus), crypto, grab))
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
	header := lipgloss.NewStyle().Bold(true).Foreground(m.theme.Cyan)
	dim := lipgloss.NewStyle().Foreground(m.theme.Comment)
	selectable := 0
	byJID := map[string]xmppclient.RosterItem{}
	for _, item := range m.roster {
		byJID[item.JID] = item
	}
	for _, line := range sidebarLines(m.roster) {
		switch line.Kind {
		case sideHeader:
			b.WriteString(header.Render(fit(line.Text, width)))
			b.WriteString("\n")
		case sideGap:
			b.WriteString("\n")
		case sideDim:
			b.WriteString(dim.Render(fit(line.Text, width)))
			b.WriteString("\n")
		case sideChat:
			item := byJID[line.JID]
			name := line.Text
			marker := presenceMarker(item.Presence)
			if item.IsRoom {
				marker = "#"
			}
			text := marker + " " + name
			if n := m.unread[item.JID]; n > 0 {
				text = fmt.Sprintf("%s (%d)", text, n)
			}
			style := lipgloss.NewStyle().Foreground(ui.NickColor(item.JID))
			if item.Presence == "unavailable" || item.Presence == "offline" {
				style = lipgloss.NewStyle().Foreground(m.theme.RosterOffline)
			}
			if selectable == m.rosterCursor {
				style = style.Bold(true).Background(m.theme.Selection).Foreground(m.theme.Foreground)
			}
			b.WriteString(style.Render(fit(text, width)))
			b.WriteString("\n")
			selectable++
		}
	}
	return b.String()
}

func (m Model) viewMembers(width int) string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(m.theme.Cyan).Render(fit("Members", width)))
	b.WriteString("\n")
	dim := lipgloss.NewStyle().Foreground(m.theme.Comment)
	if m.activeJID == "" {
		b.WriteString(dim.Render("  —"))
		b.WriteString("\n")
		return b.String()
	}
	if !m.client.IsJoinedRoom(m.activeJID) {
		name := m.activeJID
		for _, item := range m.roster {
			if item.JID == m.activeJID {
				name = displayName(item)
				break
			}
		}
		b.WriteString(lipgloss.NewStyle().Foreground(ui.NickColor(m.activeJID)).Render(fit("  "+name, width)))
		b.WriteString("\n")
		return b.String()
	}
	if len(m.occupants) == 0 {
		b.WriteString(dim.Render("  —"))
		b.WriteString("\n")
		return b.String()
	}
	for _, o := range m.occupants {
		line := " · " + o.Nick
		if o.RealJID != "" {
			short := o.RealJID
			if at := strings.IndexByte(short, '@'); at > 0 {
				short = short[:at]
			}
			line += " (" + short + ")"
		}
		b.WriteString(lipgloss.NewStyle().Foreground(ui.NickColor(o.Nick)).Render(fit(line, width)))
		b.WriteString("\n")
	}
	return b.String()
}

func fit(s string, width int) string {
	if width < 1 {
		return ""
	}
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width == 1 {
		return string(r[:1])
	}
	return string(r[:width-1]) + "…"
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

func (m Model) openPalette() (tea.Model, tea.Cmd) {
	m.switchOpen = false
	m.switchQuery.Blur()
	m.paletteOpen = true
	m.paletteQuery.SetValue("")
	m.paletteItems = m.registry.All()
	m.paletteCursor = 0
	m.paletteQuery.Focus()
	return m, textinput.Blink
}

func (m Model) openSwitcher() (tea.Model, tea.Cmd) {
	m.paletteOpen = false
	m.paletteQuery.Blur()
	m.switchOpen = true
	m.switchCursor = 0
	m.switchQuery.SetValue("")
	m.switchItems = filterChats(m.roster, "", m.recent)
	m.switchQuery.Focus()
	return m, textinput.Blink
}

func (m Model) updateSwitch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "esc" || m.switcherKey(key) {
		m.switchOpen = false
		m.switchQuery.Blur()
		return m, nil
	}
	switch key {
	case "up":
		if m.switchCursor > 0 {
			m.switchCursor--
		}
		return m, nil
	case "down":
		if m.switchCursor < len(m.switchItems)-1 {
			m.switchCursor++
		}
		return m, nil
	case "enter":
		if m.switchCursor < 0 || m.switchCursor >= len(m.switchItems) {
			return m, nil
		}
		jid := m.switchItems[m.switchCursor].JID
		m.switchOpen = false
		m.switchQuery.Blur()
		m.rosterCursor = cursorForJID(sidebarLines(m.roster), jid)
		m.focus = focusRoster
		return m, m.selectRoster()
	}
	var cmd tea.Cmd
	m.switchQuery, cmd = m.switchQuery.Update(msg)
	m.switchItems = filterChats(m.roster, m.switchQuery.Value(), m.recent)
	if m.switchCursor >= len(m.switchItems) {
		m.switchCursor = 0
	}
	return m, cmd
}

func (m Model) viewSwitch() string {
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(m.theme.Cyan).
		Background(m.theme.PaletteBG).Padding(1, 2).Width(min(72, m.width-4))
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(m.theme.Cyan).Render("Jump"),
		m.switchQuery.View(),
		"",
	}
	for i, item := range m.switchItems {
		if i >= 14 {
			break
		}
		label := displayName(item)
		if item.IsRoom {
			label = "# " + label
		}
		style := lipgloss.NewStyle().Foreground(m.theme.Foreground)
		if i == m.switchCursor {
			style = style.Foreground(m.theme.PaletteBG).Background(m.theme.PaletteSelected).Bold(true)
		}
		lines = append(lines, style.Render(label))
	}
	if len(m.switchItems) == 0 {
		lines = append(lines, lipgloss.NewStyle().Foreground(m.theme.Comment).Render("no chats"))
	}
	lines = append(lines, "", lipgloss.NewStyle().Foreground(m.theme.Comment).Render("Esc closes"))
	return box.Render(strings.Join(lines, "\n"))
}

func (m Model) toggleGrab() (tea.Model, tea.Cmd) {
	if m.activeJID == "" {
		m.status = "no chat selected"
		return m, nil
	}
	next := !m.grabbing(m.activeJID)
	if m.store == nil {
		m.status = "no message store"
		return m, nil
	}
	if err := m.store.SetURLGrab(m.activeJID, next); err != nil {
		m.status = err.Error()
		return m, nil
	}
	if next {
		m.status = "url grabber on"
	} else {
		m.status = "url grabber off"
	}
	return m, nil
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
	text := `NuriX Help

Ctrl+P          Command palette
Ctrl+K          Quick switcher
Ctrl+B          Hide or show the left sidebar
Ctrl+Shift+B    Hide or show members
?               Toggle help
Tab             Cycle focus
j/k ↑↓          Move in direct messages and group chats
i/Enter         Focus message input
e               Correct last outgoing
r               Hide or show the left sidebar
q/Ctrl+C        Quit

The left sidebar is Direct messages, then Group Chats.
Members sit in the right sidebar.
URL grabber is off until you turn it on for a chat.

🔒 encrypted   🔓 plaintext   ⚠ undecryptable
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
