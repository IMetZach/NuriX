// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/knadh/koanf/parsers/toml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Config is the nurix application configuration. The password is never a field.
type Config struct {
	UI          UIConfig    `koanf:"ui"`
	Keybindings Keybindings `koanf:"keybindings"`
	Accounts    []Account   `koanf:"accounts"`
	Features    Features    `koanf:"features"`
	Paths       Paths       `koanf:"paths"`
	MCP         MCP         `koanf:"mcp"`
	ConfigDir   string      `koanf:"-"`
	SharedDir   string      `koanf:"-"`
	Path        string      `koanf:"-"`
	CommandIDs  []string    `koanf:"-"`
}

// UIConfig is the terminal layout. RosterWidth is the old name of
// RoomListWidth and is only read.
type UIConfig struct {
	Theme           string `koanf:"theme"`
	RoomListWidth   int    `koanf:"room_list_width"`
	RosterWidth     int    `koanf:"roster_width"`
	MemberListWidth int    `koanf:"member_list_width"`
	ShowRoomList    bool   `koanf:"show_room_list"`
	ShowMembers     bool   `koanf:"show_members"`
	ShowAvatars     bool   `koanf:"show_avatars"`
	MessageStyle    bool   `koanf:"message_style"`
}

// Keybindings are the global chords. Values are Bubble Tea key names.
// NextChat is the old name of NextRoom and is only read.
type Keybindings struct {
	CommandPalette string            `koanf:"command_palette"`
	QuickSwitcher  string            `koanf:"quick_switcher"`
	ToggleRoomList string            `koanf:"toggle_room_list"`
	ToggleMembers  string            `koanf:"toggle_members"`
	NextRoom       string            `koanf:"next_room"`
	NextChat       string            `koanf:"next_chat"`
	PrevMessage    string            `koanf:"prev_message"`
	NextMessage    string            `koanf:"next_message"`
	Reply          string            `koanf:"reply"`
	React          string            `koanf:"react"`
	Redact         string            `koanf:"redact"`
	Edit           string            `koanf:"edit"`
	Commands       map[string]string `koanf:"commands"`
}

// Account is one XMPP account. The password is prompted, or read from
// NURIX_PASSWORD, and kept in memory only.
type Account struct {
	JID      string `koanf:"jid"`
	Resource string `koanf:"resource"`
	Priority int    `koanf:"priority"`
}

// Features are protocol switches.
type Features struct {
	OMEMO      bool `koanf:"omemo"`
	OX         bool `koanf:"ox"`
	HTTPUpload bool `koanf:"http_upload"`
	MAM        bool `koanf:"mam"`
	Typing     bool `koanf:"typing"`
	Receipts   bool `koanf:"receipts"`
	URLGrabber bool `koanf:"url_grabber"`
}

// Paths are directories for files NuriX writes. Empty URLGrabber uses
// $HOME/NuriNet/NuriX. An empty Messages path uses the URL grabber path.
// Empty State and Cache keep the XDG directories.
type Paths struct {
	URLGrabber string `koanf:"url_grabber"`
	Messages   string `koanf:"messages"`
	State      string `koanf:"state"`
	Cache      string `koanf:"cache"`
}

// MCP is the stdio server switch. It is off unless enabled is true.
type MCP struct {
	Enabled bool `koanf:"enabled"`
}

// Default returns the defaults NuriMat uses, adapted to XMPP.
func Default() Config {
	return Config{
		UI: UIConfig{
			Theme:           "monokai-neon",
			RoomListWidth:   30,
			MemberListWidth: 24,
			ShowRoomList:    true,
			ShowMembers:     true,
			MessageStyle:    true,
		},
		Keybindings: Keybindings{
			CommandPalette: "ctrl+p",
			QuickSwitcher:  "ctrl+k",
			ToggleRoomList: "ctrl+b",
			ToggleMembers:  "ctrl+shift+b",
			NextRoom:       "ctrl+n",
			PrevMessage:    "ctrl+[",
			NextMessage:    "ctrl+]",
			Reply:          "ctrl+r",
			React:          "ctrl+y",
			Redact:         "ctrl+x",
			Edit:           "ctrl+e",
		},
		Features: Features{
			HTTPUpload: true,
			MAM:        true,
			Typing:     true,
			Receipts:   true,
		},
	}
}

// XDGConfigHome returns $XDG_CONFIG_HOME or ~/.config.
func XDGConfigHome() string {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".config"
	}
	return filepath.Join(home, ".config")
}

// XDGStateHome returns $XDG_STATE_HOME or ~/.local/state.
func XDGStateHome() string {
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".local/state"
	}
	return filepath.Join(home, ".local", "state")
}

// XDGCacheHome returns $XDG_CACHE_HOME or ~/.cache.
func XDGCacheHome() string {
	if v := os.Getenv("XDG_CACHE_HOME"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".cache"
	}
	return filepath.Join(home, ".cache")
}

// AppConfigDir is ~/.config/nurix.
func AppConfigDir() string { return filepath.Join(XDGConfigHome(), "nurix") }

// SharedConfigDir is ~/.config/nuri.
func SharedConfigDir() string { return filepath.Join(XDGConfigHome(), "nuri") }

// AppStateDir is ~/.local/state/nurix.
func AppStateDir() string { return filepath.Join(XDGStateHome(), "nurix") }

// AppCacheDir is ~/.cache/nurix.
func AppCacheDir() string { return filepath.Join(XDGCacheHome(), "nurix") }

// Load reads ~/.config/nurix/config.toml. A missing file yields defaults.
func Load() (Config, error) {
	return LoadFile("")
}

// LoadFile reads path. An empty path is ~/.config/nurix/config.toml.
// A missing file yields defaults. The directory of path is the app config
// directory, so themes beside that file are found. Shared themes under
// ~/.config/nuri/themes/ still load.
func LoadFile(path string) (Config, error) {
	cfg := Default()
	cfg.SharedDir = SharedConfigDir()
	if strings.TrimSpace(path) == "" {
		cfg.ConfigDir = AppConfigDir()
		cfg.Path = filepath.Join(cfg.ConfigDir, "config.toml")
	} else {
		cfg.Path = path
		cfg.ConfigDir = filepath.Dir(path)
	}
	if _, err := os.Stat(cfg.Path); err == nil {
		k := koanf.New(".")
		if err := k.Load(file.Provider(cfg.Path), toml.Parser()); err != nil {
			return cfg, fmt.Errorf("load config %s: %w", cfg.Path, err)
		}
		dirs := cfg
		if err := k.Unmarshal("", &cfg); err != nil {
			return cfg, fmt.Errorf("unmarshal config %s: %w", cfg.Path, err)
		}
		cfg.ConfigDir, cfg.SharedDir, cfg.Path = dirs.ConfigDir, dirs.SharedDir, dirs.Path
		if !k.Exists("ui.room_list_width") && cfg.UI.RosterWidth > 0 {
			cfg.UI.RoomListWidth = cfg.UI.RosterWidth
		}
		if !k.Exists("keybindings.next_room") && cfg.Keybindings.NextChat != "" {
			cfg.Keybindings.NextRoom = cfg.Keybindings.NextChat
		}
	}
	cfg.applyDefaults()
	return cfg, nil
}

// StateDir is the directory for the database, the log, and the crypto stores.
func (c Config) StateDir() (string, error) {
	if strings.TrimSpace(c.Paths.State) == "" {
		return AppStateDir(), nil
	}
	return ExpandPath(c.Paths.State)
}

// CacheDir is the directory for avatars and downloads.
func (c Config) CacheDir() (string, error) {
	if strings.TrimSpace(c.Paths.Cache) == "" {
		return AppCacheDir(), nil
	}
	return ExpandPath(c.Paths.Cache)
}

// ExpandPath resolves ~ and a relative path against the home directory.
func ExpandPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Clean(filepath.Join(home, path[2:])), nil
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Clean(filepath.Join(home, path)), nil
}

func (c *Config) applyDefaults() {
	d := Default()
	if c.UI.Theme == "" {
		c.UI.Theme = d.UI.Theme
	}
	if c.UI.RoomListWidth <= 0 {
		c.UI.RoomListWidth = d.UI.RoomListWidth
	}
	if c.UI.MemberListWidth <= 0 {
		c.UI.MemberListWidth = d.UI.MemberListWidth
	}
	k := &c.Keybindings
	fill := func(dst *string, v string) {
		if strings.TrimSpace(*dst) == "" {
			*dst = v
		}
	}
	fill(&k.CommandPalette, d.Keybindings.CommandPalette)
	fill(&k.QuickSwitcher, d.Keybindings.QuickSwitcher)
	fill(&k.ToggleRoomList, d.Keybindings.ToggleRoomList)
	fill(&k.ToggleMembers, d.Keybindings.ToggleMembers)
	fill(&k.NextRoom, d.Keybindings.NextRoom)
	fill(&k.PrevMessage, d.Keybindings.PrevMessage)
	fill(&k.NextMessage, d.Keybindings.NextMessage)
	fill(&k.Reply, d.Keybindings.Reply)
	fill(&k.React, d.Keybindings.React)
	fill(&k.Redact, d.Keybindings.Redact)
	fill(&k.Edit, d.Keybindings.Edit)
}

// PrimaryAccount returns the first configured account, if any.
func (c Config) PrimaryAccount() (Account, bool) {
	if len(c.Accounts) == 0 || strings.TrimSpace(c.Accounts[0].JID) == "" {
		return Account{}, false
	}
	a := c.Accounts[0]
	if a.Resource == "" {
		a.Resource = "nurix"
	}
	return a, true
}

// SetPrimaryJID records the JID of the first account, adding one when there is none.
func (c *Config) SetPrimaryJID(jid string) {
	if len(c.Accounts) == 0 {
		c.Accounts = []Account{{JID: jid, Resource: "nurix"}}
		return
	}
	c.Accounts[0].JID = jid
}

// UseCommandIDs records the palette ids this config can bind. A missing entry
// is stored as an empty chord. The list is not read from the TOML file.
func (c *Config) UseCommandIDs(ids []string) {
	c.CommandIDs = append([]string(nil), ids...)
	if c.Keybindings.Commands == nil {
		c.Keybindings.Commands = map[string]string{}
	}
	for _, id := range c.CommandIDs {
		if _, ok := c.Keybindings.Commands[id]; !ok {
			c.Keybindings.Commands[id] = ""
		}
	}
}

// Save writes the known fields to config.toml. It never writes a password.
func (c Config) Save() error {
	if c.Path == "" {
		return fmt.Errorf("config path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# NuriX configuration. The password is never stored here.\n\n")
	fmt.Fprintf(&b, "[ui]\ntheme = %q\nroom_list_width = %d\nmember_list_width = %d\nshow_room_list = %t\nshow_members = %t\nshow_avatars = %t\nmessage_style = %t\n\n",
		c.UI.Theme, c.UI.RoomListWidth, c.UI.MemberListWidth, c.UI.ShowRoomList, c.UI.ShowMembers, c.UI.ShowAvatars, c.UI.MessageStyle)
	k := c.Keybindings
	fmt.Fprintf(&b, "[keybindings]\ncommand_palette = %q\nquick_switcher = %q\ntoggle_room_list = %q\ntoggle_members = %q\nnext_room = %q\nprev_message = %q\nnext_message = %q\nreply = %q\nreact = %q\nredact = %q\nedit = %q\n\n",
		k.CommandPalette, k.QuickSwitcher, k.ToggleRoomList, k.ToggleMembers, k.NextRoom,
		k.PrevMessage, k.NextMessage, k.Reply, k.React, k.Redact, k.Edit)
	b.WriteString("[keybindings.commands]\n")
	for _, id := range c.commandIDsToSave() {
		fmt.Fprintf(&b, "%q = %q\n", id, k.Commands[id])
	}
	b.WriteByte('\n')
	for _, a := range c.Accounts {
		fmt.Fprintf(&b, "[[accounts]]\njid = %q\nresource = %q\npriority = %d\n\n", a.JID, a.Resource, a.Priority)
	}
	f := c.Features
	fmt.Fprintf(&b, "[features]\nomemo = %t\nox = %t\nhttp_upload = %t\nmam = %t\ntyping = %t\nreceipts = %t\nurl_grabber = %t\n\n",
		f.OMEMO, f.OX, f.HTTPUpload, f.MAM, f.Typing, f.Receipts, f.URLGrabber)
	fmt.Fprintf(&b, "[paths]\nurl_grabber = %q\nmessages = %q\nstate = %q\ncache = %q\n\n",
		c.Paths.URLGrabber, c.Paths.Messages, c.Paths.State, c.Paths.Cache)
	fmt.Fprintf(&b, "[mcp]\nenabled = %t\n", c.MCP.Enabled)
	return os.WriteFile(c.Path, []byte(b.String()), 0o644)
}

func (c Config) commandIDsToSave() []string {
	seen := map[string]bool{}
	ids := make([]string, 0, len(c.CommandIDs)+len(c.Keybindings.Commands))
	for _, id := range c.CommandIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	var extra []string
	for id := range c.Keybindings.Commands {
		if id == "" || seen[id] {
			continue
		}
		extra = append(extra, id)
	}
	sort.Strings(extra)
	return append(ids, extra...)
}

// ThemeSearchPaths returns directories searched for theme files.
func (c Config) ThemeSearchPaths(builtin string) []string {
	return []string{
		filepath.Join(c.ConfigDir, "themes"),
		filepath.Join(c.SharedDir, "themes"),
		builtin,
	}
}
