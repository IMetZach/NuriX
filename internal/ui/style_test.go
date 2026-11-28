// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestStyleMessageKeepsText(t *testing.T) {
	base := lipgloss.NewStyle()
	out := StyleMessage("hello *world*", base)
	if ansi.Strip(out) != "hello *world*" {
		t.Fatalf("styled = %q", ansi.Strip(out))
	}
}

func TestNickColorStable(t *testing.T) {
	a := NickColor("alice@example.com")
	if a != NickColor("alice@example.com") {
		t.Fatal("unstable color")
	}
	if a == NickColor("bob@example.com") {
		t.Fatal("expected different colors for different JIDs")
	}
}

func TestFitClipsWithoutBreakingEscapes(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	styled := lipgloss.NewStyle().Bold(true).Render("abcdefgh")
	out := Fit(styled, 4)
	if ansi.Strip(out) != "abcd" || lipgloss.Width(out) != 4 {
		t.Fatalf("fit = %q", out)
	}
	if got := Fit("ab", 4); got != "ab  " {
		t.Fatalf("pad = %q", got)
	}
}

func TestPaintReappliesBackgroundAfterReset(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	base := lipgloss.NewStyle().Background(lipgloss.Color("#272822"))
	inner := lipgloss.NewStyle().Bold(true).Render("bold") + " tail"
	out := Paint(base, inner, 12)
	if lipgloss.Width(out) != 12 {
		t.Fatalf("width = %d", lipgloss.Width(out))
	}
	open := styleOpen(base)
	if open == "" || strings.Count(out, open) < 2 {
		t.Fatalf("background not reapplied after reset: %q", out)
	}
}

func TestBlocksFrameXEP0393Pre(t *testing.T) {
	blocks := Blocks("see:\n```go\nfmt.Println(1)\n```\nafter")
	if len(blocks) != 3 || !blocks[1].Code || blocks[1].Lang != "go" || blocks[1].Text != "fmt.Println(1)" || blocks[2].Text != "after" {
		t.Fatalf("blocks = %+v", blocks)
	}
	open := Blocks("```\nnever closed")
	if len(open) != 1 || !open[0].Code || open[0].Text != "never closed" {
		t.Fatalf("unclosed = %+v", open)
	}
	if b := Blocks("inline ```not a block```"); len(b) != 1 || b[0].Code {
		t.Fatalf("inline = %+v", b)
	}
	rows := Layout("bob:", "see:\n```go\nx\n```", 20, nil)
	if len(rows) != 4 || rows[0] != "bob: see:" || !strings.HasPrefix(rows[1], "┌ go ") || !IsFrame(rows[3]) {
		t.Fatalf("rows = %q", rows)
	}
}

func TestFitDropsPresentationSelector(t *testing.T) {
	out := Fit("\u2764\uFE0F 1", 6)
	if out != "\u2764 1   " || lipgloss.Width(out) != 6 {
		t.Fatalf("fit = %q", out)
	}
}
