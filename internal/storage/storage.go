// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/IMetZach/NuriX/internal/config"
)

var (
	stateDir string
	cacheDir string
)

// UseDirs selects the state and cache directories for this process.
// An empty value keeps the XDG directory.
func UseDirs(state, cache string) {
	stateDir = state
	cacheDir = cache
}

// StateDir is the directory for the database, the log, and the crypto stores.
func StateDir() string {
	if stateDir != "" {
		return stateDir
	}
	return config.AppStateDir()
}

// CacheDir is the directory for avatars and downloads.
func CacheDir() string {
	if cacheDir != "" {
		return cacheDir
	}
	return config.AppCacheDir()
}

// EnsureDirs creates the cache and state directories.
func EnsureDirs() error {
	for _, dir := range []string{CacheDir(), StateDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// LogPath is the slog file under the state directory.
func LogPath() string {
	return filepath.Join(StateDir(), "nurix.log")
}

// DBPath is the SQLite file under the state directory.
func DBPath() string {
	return filepath.Join(StateDir(), "nurix.db")
}

// Lock takes an exclusive lock on the state directory. A second process
// that finds the lock gets an error that names the directory. Call the
// returned function to release it.
func Lock(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "nurix.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("state directory %s is in use", dir)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

// CryptoPath is a crypto store in the state directory. A store that an older
// build kept in the XDG cache is moved here once, so a cache cleaner cannot
// delete identity keys.
func CryptoPath(name string) (string, error) {
	path := filepath.Join(StateDir(), name)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	legacy := filepath.Join(config.AppCacheDir(), name)
	if legacy == path {
		return path, nil
	}
	if _, err := os.Stat(legacy); err != nil {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.Rename(legacy, path); err != nil {
		return "", fmt.Errorf("move %s to %s: %w", legacy, path, err)
	}
	return path, nil
}

// AvatarPath returns the cache path for a bare JID avatar file.
func AvatarPath(bare string) string {
	safe := filepath.Base(bare)
	return filepath.Join(CacheDir(), "avatars", safe+".bin")
}

// HasAvatar reports whether a cached avatar exists.
func HasAvatar(bare string) bool {
	_, err := os.Stat(AvatarPath(bare))
	return err == nil
}
