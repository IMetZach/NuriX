package config

import (
	"fmt"
	"os"
	"path/filepath"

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
	ConfigDir   string      `koanf:"-"`
	SharedDir   string      `koanf:"-"`
}

type UIConfig struct {
	Theme        string `koanf:"theme"`
	RosterWidth  int    `koanf:"roster_width"`
	ShowAvatars  bool   `koanf:"show_avatars"`
	MessageStyle bool   `koanf:"message_style"`
}

type Keybindings struct {
	CommandPalette string `koanf:"command_palette"`
	NextChat       string `koanf:"next_chat"`
	Help           string `koanf:"help"`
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
}

// Default returns a Config with Phase 0 defaults.
func Default() Config {
	return Config{
		UI: UIConfig{
			Theme:        "monokai-neon",
			RosterWidth:  30,
			ShowAvatars:  false,
			MessageStyle: true,
		},
		Keybindings: Keybindings{
			CommandPalette: "ctrl+p",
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

// Load reads config from XDG paths. Missing file yields defaults.
func Load() (Config, error) {
	cfg := Default()
	cfg.ConfigDir = AppConfigDir()
	cfg.SharedDir = SharedConfigDir()

	k := koanf.New(".")
	path := filepath.Join(cfg.ConfigDir, "config.toml")
	if _, err := os.Stat(path); err == nil {
		if err := k.Load(file.Provider(path), toml.Parser()); err != nil {
			return cfg, fmt.Errorf("load config %s: %w", path, err)
		}
		if err := k.Unmarshal("", &cfg); err != nil {
			return cfg, fmt.Errorf("unmarshal config: %w", err)
		}
	}

	if cfg.UI.Theme == "" {
		cfg.UI.Theme = "monokai-neon"
	}
	if cfg.UI.RosterWidth <= 0 {
		cfg.UI.RosterWidth = 30
	}
	if cfg.Keybindings.CommandPalette == "" {
		cfg.Keybindings.CommandPalette = "ctrl+p"
	}
	cfg.ConfigDir = AppConfigDir()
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
