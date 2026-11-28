package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/knadh/koanf/parsers/toml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Config is the nurix application configuration.
type Config struct {
	UI          UIConfig    `koanf:"ui"`
	Keybindings Keybindings `koanf:"keybindings"`
	Accounts    []Account   `koanf:"accounts"`
	Features    Features    `koanf:"features"`
	Paths       Paths       `koanf:"paths"`
	ConfigDir   string      `koanf:"-"`
	SharedDir   string      `koanf:"-"`
}

type UIConfig struct {
	Theme           string `koanf:"theme"`
	RosterWidth     int    `koanf:"roster_width"`
	MemberListWidth int    `koanf:"member_list_width"`
	ShowRoomList    bool   `koanf:"show_room_list"`
	ShowMembers     bool   `koanf:"show_members"`
	ShowAvatars     bool   `koanf:"show_avatars"`
	MessageStyle    bool   `koanf:"message_style"`
}

type Keybindings struct {
	CommandPalette string `koanf:"command_palette"`
	QuickSwitcher  string `koanf:"quick_switcher"`
	ToggleRoomList string `koanf:"toggle_room_list"`
	ToggleMembers  string `koanf:"toggle_members"`
	NextChat       string `koanf:"next_chat"`
	Help           string `koanf:"help"`
}

type Paths struct {
	URLGrabber string `koanf:"url_grabber"`
}

type Account struct {
	JID      string `koanf:"jid"`
	Resource string `koanf:"resource"`
	Priority int    `koanf:"priority"`
}

type Features struct {
	OMEMO      bool `koanf:"omemo"`
	OX         bool `koanf:"ox"`
	HTTPUpload bool `koanf:"http_upload"`
	MAM        bool `koanf:"mam"`
	URLGrabber bool `koanf:"url_grabber"`
}

// Default returns a Config with Phase 0 defaults.
func Default() Config {
	return Config{
		UI: UIConfig{
			Theme:           "monokai-neon",
			RosterWidth:     30,
			MemberListWidth: 24,
			ShowRoomList:    true,
			ShowMembers:     true,
			ShowAvatars:     false,
			MessageStyle:    true,
		},
		Keybindings: Keybindings{
			CommandPalette: "ctrl+p",
			QuickSwitcher:  "ctrl+k",
			ToggleRoomList: "ctrl+b",
			ToggleMembers:  "ctrl+shift+b",
			NextChat:       "ctrl+n",
			Help:           "?",
		},
		Features: Features{},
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

// Paths for nurix under XDG.
func AppConfigDir() string    { return filepath.Join(XDGConfigHome(), "nurix") }
func SharedConfigDir() string { return filepath.Join(XDGConfigHome(), "nuri") }
func AppStateDir() string     { return filepath.Join(XDGStateHome(), "nurix") }
func AppCacheDir() string     { return filepath.Join(XDGCacheHome(), "nurix") }

// Load reads ~/.config/nurix/config.toml. A missing file yields defaults.
func Load() (Config, error) {
	return LoadFile("")
}

// LoadFile reads path. An empty path is ~/.config/nurix/config.toml.
// A missing file yields defaults. The directory of path is the app config
// directory, so themes beside that file are found.
func LoadFile(path string) (Config, error) {
	cfg := Default()
	cfg.ConfigDir = AppConfigDir()
	cfg.SharedDir = SharedConfigDir()
	if strings.TrimSpace(path) == "" {
		path = filepath.Join(cfg.ConfigDir, "config.toml")
	} else {
		cfg.ConfigDir = filepath.Dir(path)
	}

	k := koanf.New(".")
	if _, err := os.Stat(path); err == nil {
		if err := k.Load(file.Provider(path), toml.Parser()); err != nil {
			return cfg, fmt.Errorf("load config %s: %w", path, err)
		}
		if err := k.Unmarshal("", &cfg); err != nil {
			return cfg, fmt.Errorf("unmarshal config %s: %w", path, err)
		}
	}
	if !k.Exists("ui.show_room_list") {
		cfg.UI.ShowRoomList = true
	}
	if !k.Exists("ui.show_members") {
		cfg.UI.ShowMembers = true
	}

	if cfg.UI.Theme == "" {
		cfg.UI.Theme = "monokai-neon"
	}
	if cfg.UI.RosterWidth <= 0 {
		cfg.UI.RosterWidth = 30
	}
	if cfg.UI.MemberListWidth <= 0 {
		cfg.UI.MemberListWidth = 24
	}
	if cfg.Keybindings.CommandPalette == "" {
		cfg.Keybindings.CommandPalette = "ctrl+p"
	}
	if cfg.Keybindings.QuickSwitcher == "" {
		cfg.Keybindings.QuickSwitcher = "ctrl+k"
	}
	if cfg.Keybindings.ToggleRoomList == "" {
		cfg.Keybindings.ToggleRoomList = "ctrl+b"
	}
	if cfg.Keybindings.ToggleMembers == "" {
		cfg.Keybindings.ToggleMembers = "ctrl+shift+b"
	}
	if strings.TrimSpace(path) != "" && cfg.ConfigDir == "" {
		cfg.ConfigDir = filepath.Dir(path)
	}
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = AppConfigDir()
	}
	cfg.SharedDir = SharedConfigDir()
	return cfg, nil
}

// PrimaryAccount returns the first configured account, if any.
func (c Config) PrimaryAccount() (Account, bool) {
	if len(c.Accounts) == 0 {
		return Account{}, false
	}
	a := c.Accounts[0]
	if a.Resource == "" {
		a.Resource = "nurix"
	}
	return a, true
}

// ThemeSearchPaths returns directories to search for theme files.
func (c Config) ThemeSearchPaths(builtin string) []string {
	return []string{
		filepath.Join(c.ConfigDir, "themes"),
		filepath.Join(c.SharedDir, "themes"),
		builtin,
	}
}
