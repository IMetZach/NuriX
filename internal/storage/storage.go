package storage

import (
	"os"

	"gitlab.com/nurinet/nurix/internal/config"
)

// EnsureDirs creates XDG cache and state directories for nurix.
func EnsureDirs() error {
	for _, dir := range []string{config.AppCacheDir(), config.AppStateDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// LogPath returns the default log file path under XDG state.
func LogPath() string {
	return config.AppStateDir() + "/nurix.log"
}
