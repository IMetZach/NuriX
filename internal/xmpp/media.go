// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/IMetZach/NuriX/internal/storage"
)

// Download fetches the file a message links to (an XEP-0066 URL or a body
// that is only a URL) into the cache directory and records where it went.
func (c *Client) Download(ctx context.Context, msg storage.Message) (string, error) {
	raw := strings.TrimSpace(msg.URL)
	if raw == "" {
		return "", errors.New("that message has no file")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("%s links are not supported", u.Scheme)
	}
	name := path.Base(u.Path)
	if name == "" || name == "/" || name == "." {
		name = "download"
	}
	name = sanitizeStem(name)
	if name == "" {
		name = "download"
	}
	dir := filepath.Join(storage.CacheDir(), "downloads")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if db := c.DB(); db != nil {
		_ = db.SetLocalPath(msg.Conv, msg.ID, dest)
	}
	return dest, nil
}
