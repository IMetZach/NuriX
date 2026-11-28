package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultTheme(t *testing.T) {
	c := Default()
	if c.UI.Theme != "monokai-neon" {
		t.Fatalf("theme = %q", c.UI.Theme)
	}
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Theme != "monokai-neon" {
		t.Fatalf("theme = %q", cfg.UI.Theme)
	}
}

func TestLoadFromFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	dir := filepath.Join(root, "nurix")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `
[ui]
theme = "custom-theme"
roster_width = 40

[[accounts]]
jid = "a@example.com"
resource = "test"
`
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Theme != "custom-theme" {
		t.Fatalf("theme = %q", cfg.UI.Theme)
	}
	if cfg.UI.RosterWidth != 40 {
		t.Fatalf("roster_width = %d", cfg.UI.RosterWidth)
	}
	a, ok := cfg.PrimaryAccount()
	if !ok || a.JID != "a@example.com" || a.Resource != "test" {
		t.Fatalf("account = %+v ok=%v", a, ok)
	}
}

func TestLoadFileExplicit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "work.toml")
	body := `
[ui]
theme = "from-file"
roster_width = 22
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.Theme != "from-file" || cfg.UI.RosterWidth != 22 {
		t.Fatalf("cfg = %+v", cfg.UI)
	}
	if cfg.ConfigDir != dir {
		t.Fatalf("config dir = %q", cfg.ConfigDir)
	}
}
