package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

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

// Model is the root Bubble Tea model.
type Model struct {
	cfg      config.Config
	theme    ui.Theme
	registry *command.Registry
	client   *xmppclient.Client
	log      *slog.Logger
	ctx      context.Context

	width  int
	height int

	rosterVisible bool
	focus         focusPane
	status        string
	connected     bool
	helpOpen      bool

	roster       []xmppclient.RosterItem
	rosterCursor int
	activeJID    string

	messages map[string][]string // bare JID -> lines
	viewport viewport.Model
	input    textinput.Model

	paletteOpen   bool
	paletteQuery  textinput.Model
	paletteItems  []command.Command
	paletteCursor int

	passwordPrompt bool
	passwordInput  textinput.Model
	errMsg         string
}

// New constructs the app model.
func New(cfg config.Config, theme ui.Theme, client *xmppclient.Client, log *slog.Logger) Model {
	in := textinput.New()
	in.Placeholder = "message… (Enter to send)"
	in.CharLimit = 4000
	in.Width = 40

	pq := textinput.New()
	pq.Placeholder = "Filter commands…"
	pq.CharLimit = 200
	pq.Width = 40

	pw := textinput.New()
	pw.Placeholder = "password"
	pw.EchoMode = textinput.EchoPassword
	pw.EchoCharacter = '•'
	pw.CharLimit = 512
	pw.Width = 32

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
		messages:      make(map[string][]string),
		viewport:      viewport.New(40, 10),
		input:         in,
		paletteQuery:  pq,
		passwordInput: pw,
	}
	m.registerCommands()
	m.paletteItems = m.registry.All()
	return m
}

func (m *Model) registerCommands() {
	m.registry.Register(command.Command{
		ID: "quit", Title: "Quit", Description: "Exit nurix", Category: "App",
		Aliases: []string{"exit", "q"},
	})
	m.registry.Register(command.Command{
		ID: "toggle-roster", Title: "Toggle Roster", Description: "Show or hide the roster pane", Category: "UI",
		Aliases: []string{"roster"},
	})
	m.registry.Register(command.Command{
		ID: "focus-chat", Title: "Focus Chat Input", Description: "Focus the message composer", Category: "UI",
	})
	m.registry.Register(command.Command{
		ID: "connect", Title: "Connect", Description: "Connect to XMPP account", Category: "Account",
		Aliases: []string{"login"},
	})
	m.registry.Register(command.Command{
		ID: "disconnect", Title: "Disconnect", Description: "Disconnect from XMPP", Category: "Account",
	})
	m.registry.Register(command.Command{
		ID: "help", Title: "Help", Description: "Toggle help overlay", Category: "App",
		Aliases: []string{"?"},
	})
}

// Init starts listening for XMPP events.
func (m Model) Init() tea.Cmd {
	return waitEvent(m.client)
}

type xmppEventMsg xmppclient.Event

func waitEvent(c *xmppclient.Client) tea.Cmd {
	return func() tea.Msg {
		ev := <-c.Events()
		return xmppEventMsg(ev)
	}
}

// Update handles input and events.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layout()
		return m, nil

	case xmppEventMsg:
		m.applyEvent(xmppclient.Event(msg))
		return m, waitEvent(m.client)

	case connectDoneMsg:
		if msg.err != nil {
			m.status = "connect failed: " + msg.err.Error()
			m.errMsg = msg.err.Error()
		}
		return m, nil

	case tea.KeyMsg:
		if m.passwordPrompt {
			return m.updatePassword(msg)
		}
		if m.paletteOpen {
			return m.updatePalette(msg)
		}
		if m.helpOpen {
			if msg.String() == "?" || msg.String() == "esc" || msg.String() == "q" {
				m.helpOpen = false
			}
			return m, nil
		}
		return m.updateMain(msg)
	}
	return m, nil
}

func (m Model) updatePassword(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.passwordPrompt = false
		m.passwordInput.Blur()
		m.status = "connect cancelled"
		return m, nil
	case "enter":
		pass := m.passwordInput.Value()
		m.passwordPrompt = false
		m.passwordInput.Blur()
		m.passwordInput.SetValue("")
		return m, m.connectCmd(pass)
	}
	var cmd tea.Cmd
	m.passwordInput, cmd = m.passwordInput.Update(msg)
	return m, cmd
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
		cmd := m.paletteItems[m.paletteCursor]
		m.paletteOpen = false
		m.paletteQuery.Blur()
		m.paletteQuery.SetValue("")
		return m.runCommand(cmd.ID)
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
			body := strings.TrimSpace(m.input.Value())
			if body == "" || m.activeJID == "" {
				return m, nil
			}
			m.input.SetValue("")
			jid := m.activeJID
			client := m.client
			ctx := m.ctx
			return m, func() tea.Msg {
				err := client.SendChat(ctx, jid, body)
				if err != nil {
					return xmppEventMsg(xmppclient.Event{Type: xmppclient.EventError, Message: err.Error(), Err: err})
				}
				return nil
			}
		case "tab":
			m.focus = focusRoster
			m.input.Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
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
		return m, nil
	case "j", "down":
		if m.focus == focusRoster && m.rosterCursor < len(m.roster)-1 {
			m.rosterCursor++
			m.selectRoster()
		}
		return m, nil
	case "k", "up":
		if m.focus == focusRoster && m.rosterCursor > 0 {
			m.rosterCursor--
			m.selectRoster()
		}
		return m, nil
	case "r":
		m.rosterVisible = !m.rosterVisible
		m.layout()
		return m, nil
	}
	return m, nil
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

func (m *Model) selectRoster() {
	if m.rosterCursor < 0 || m.rosterCursor >= len(m.roster) {
		return
	}
	m.activeJID = m.roster[m.rosterCursor].JID
	m.refreshChat()
}

func (m *Model) refreshChat() {
	lines := m.messages[m.activeJID]
	m.viewport.SetContent(strings.Join(lines, "\n"))
	m.viewport.GotoBottom()
}

func (m *Model) applyEvent(ev xmppclient.Event) {
	switch ev.Type {
	case xmppclient.EventConnected:
		m.connected = true
		m.status = ev.Message
		m.errMsg = ""
	case xmppclient.EventDisconnected:
		m.connected = false
		m.status = ev.Message
	case xmppclient.EventError:
		m.errMsg = ev.Message
		m.status = "error: " + ev.Message
	case xmppclient.EventStatus:
		m.status = ev.Message
	case xmppclient.EventRoster, xmppclient.EventPresence:
		m.roster = ev.Roster
		sort.Slice(m.roster, func(i, j int) bool {
			return displayName(m.roster[i]) < displayName(m.roster[j])
		})
		if m.activeJID == "" && len(m.roster) > 0 {
			m.rosterCursor = 0
			m.selectRoster()
		}
	case xmppclient.EventMessage:
		jidKey := ev.Chat.From
		if ev.Chat.Out {
			jidKey = ev.Chat.To
		}
		prefix := "← "
		if ev.Chat.Out {
			prefix = "→ "
		}
		line := prefix + ev.Chat.Body
		m.messages[jidKey] = append(m.messages[jidKey], line)
		if jidKey == m.activeJID {
			m.refreshChat()
		}
		if !ev.Chat.Out {
			m.status = "message from " + jidKey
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
	case "toggle-roster":
		m.rosterVisible = !m.rosterVisible
		m.layout()
		return m, nil
	case "focus-chat":
		m.focus = focusInput
		m.input.Focus()
		return m, textinput.Blink
	case "connect":
		return m.beginConnect()
	case "disconnect":
		_ = m.client.Disconnect()
		m.status = "disconnecting…"
		return m, nil
	case "help":
		m.helpOpen = !m.helpOpen
		return m, nil
	}
	m.status = "unknown command: " + id
	return m, nil
}

func (m Model) beginConnect() (tea.Model, tea.Cmd) {
	if m.client.Connected() {
		m.status = "already connected"
		return m, nil
	}
	if _, ok := m.cfg.PrimaryAccount(); !ok {
		m.status = "no account in config — see configs/example.toml"
		return m, nil
	}
	if pass := os.Getenv("NURIX_PASSWORD"); pass != "" {
		return m, m.connectCmd(pass)
	}
	// Non-interactive fallback: if stdin is not a terminal for password, still prompt in TUI.
	m.passwordPrompt = true
	m.passwordInput.SetValue("")
	m.passwordInput.Focus()
	return m, textinput.Blink
}

type connectDoneMsg struct {
	err error
}

func (m Model) connectCmd(password string) tea.Cmd {
	acct, _ := m.cfg.PrimaryAccount()
	client := m.client
	ctx := m.ctx
	return func() tea.Msg {
		err := client.Connect(ctx, acct.JID, password, acct.Resource)
		return connectDoneMsg{err: err}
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
	statusH := 1
	inputH := 3
	helpHint := 0
	chatH := m.height - statusH - inputH - helpHint
	if chatH < 3 {
		chatH = 3
	}
	m.viewport.Width = chatW - 2
	m.viewport.Height = chatH - 2
	m.input.Width = chatW - 4
}

// View renders the UI.
func (m Model) View() string {
	if m.width == 0 {
		return "loading…"
	}
	if m.passwordPrompt {
		return m.viewPassword()
	}

	main := m.viewMain()
	if m.paletteOpen {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.viewPalette(), lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(m.theme.Background))
	}
	if m.helpOpen {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.viewHelp(), lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(m.theme.Background))
	}
	return main
}

func (m Model) viewMain() string {
	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Border).
		Foreground(m.theme.Foreground)

	rosterW := 0
	var rosterView string
	if m.rosterVisible {
		rosterW = m.cfg.UI.RosterWidth
		if rosterW < 16 {
			rosterW = 16
		}
		rosterView = border.Width(rosterW).Height(m.height - 2).Render(m.viewRoster(rosterW - 2))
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
	title := m.activeJID
	if title == "" {
		title = "no chat selected"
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

	conn := "offline"
	connColor := m.theme.RosterOffline
	if m.connected {
		conn = "online"
		connColor = m.theme.RosterActive
	}
	status := lipgloss.NewStyle().
		Width(m.width).
		Background(m.theme.StatusBG).
		Foreground(m.theme.StatusFG).
		Render(fmt.Sprintf(" NuriX │ %s │ %s │ %s",
			lipgloss.NewStyle().Foreground(connColor).Render(conn),
			m.status,
			shortFocus(m.focus),
		))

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
	for i, item := range m.roster {
		name := displayName(item)
		if len(name) > width-4 {
			name = name[:max(0, width-4)]
		}
		marker := presenceMarker(item.Presence)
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
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Magenta).
		Background(m.theme.PaletteBG).
		Padding(1, 2).
		Width(min(72, m.width-4))

	var lines []string
	lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(m.theme.Magenta).Render("NuriX Command Palette"))
	lines = append(lines, m.paletteQuery.View())
	lines = append(lines, "")
	limit := 12
	for i, c := range m.paletteItems {
		if i >= limit {
			break
		}
		line := fmt.Sprintf("%-18s %s", c.Title, c.Description)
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
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Cyan).
		Padding(1, 2).
		Width(min(60, m.width-4))
	text := `NuriX Help

Ctrl+P     Command Palette
?          Toggle this help
Tab        Cycle focus
j/k ↑↓     Roster navigation
i/Enter    Focus message input
r          Toggle roster
q/Ctrl+C   Quit

Connect via Palette → Connect
Password: prompt or NURIX_PASSWORD`
	return box.Render(text)
}

func (m Model) viewPassword() string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Accent).
		Padding(1, 2).
		Width(min(50, m.width-4))
	acct, _ := m.cfg.PrimaryAccount()
	body := fmt.Sprintf("Connect as %s\n\n%s\n\nEnter to connect · Esc cancel", acct.JID, m.passwordInput.View())
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box.Render(body))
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

// BuiltinThemesDir resolves themes shipped with the binary (cwd-relative).
func BuiltinThemesDir() string {
	candidates := []string{
		"themes",
		filepath.Join("..", "themes"),
	}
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
