// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package xmppclient

import "testing"

func TestSoftwareVersion(t *testing.T) {
	c := New(nil)
	if got := c.softwareVersion(); got != "unknown" {
		t.Fatalf("unset: %q", got)
	}
	c.SetVersion(" 26.11\n")
	if got := c.softwareVersion(); got != "26.11" {
		t.Fatalf("set: %q", got)
	}
}
