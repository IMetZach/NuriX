// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Styles are the lipgloss styles for one theme.
type Styles struct {
	Header      lipgloss.Style
	Selected    lipgloss.Style
	Dim         lipgloss.Style
	Title       lipgloss.Style
	Status      lipgloss.Style
	Overlay     lipgloss.Style
	OverlayOn   lipgloss.Style
	Mention     lipgloss.Style
	Room        lipgloss.Style
	EncryptMark lipgloss.Style
	FavMark     lipgloss.Style
}

// Diamond is the sidebar mark for an encrypted chat and a favourite.
const Diamond = "◆"

// NewStyles builds styles from a theme.
func NewStyles(t Theme) Styles {
	return Styles{
		Header: lipgloss.NewStyle().Foreground(t.Cyan).Background(t.Background).Bold(true),
		Selected: lipgloss.NewStyle().
			Foreground(t.RosterActive).
			Background(t.Selection),
		Dim:   lipgloss.NewStyle().Foreground(t.Comment).Background(t.Background),
		Title: lipgloss.NewStyle().Foreground(t.Yellow).Background(t.Background).Bold(true),
		Status: lipgloss.NewStyle().
			Foreground(t.StatusFG).
			Background(t.StatusBG),
		Overlay: lipgloss.NewStyle().
			Foreground(t.Foreground).
			Background(t.PaletteBG).
			Border(lipgloss.NormalBorder()).
			BorderForeground(t.Border).
			Padding(0, 1),
		OverlayOn: lipgloss.NewStyle().
			Foreground(t.Background).
			Background(t.PaletteSelected),
		Mention:     lipgloss.NewStyle().Foreground(t.Magenta).Background(t.Background).Bold(true),
		Room:        lipgloss.NewStyle().Foreground(t.Foreground).Background(t.Background),
		EncryptMark: lipgloss.NewStyle().Foreground(t.Cyan).Background(t.Background),
		FavMark:     lipgloss.NewStyle().Foreground(t.Yellow).Background(t.Background),
	}
}

// presentation drops U+FE0F. Terminals disagree on how wide an emoji with
// that selector is, and a row that is one cell off breaks the pane border.
// The base character has one width everywhere.
var presentation = strings.NewReplacer("\n", " ", "\uFE0F", "")

// Fit pads or clips s to width, counting visible cells. Escape sequences in s
// are kept whole.
func Fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = presentation.Replace(s)
	if w := lipgloss.Width(s); w <= width {
		return s + strings.Repeat(" ", width-w)
	}
	out := ansi.Truncate(s, width, "")
	if w := lipgloss.Width(out); w < width {
		out += strings.Repeat(" ", width-w)
	}
	return out
}

// Paint renders text in style, clipped and padded to width. Text that already
// carries its own styling keeps the style's colors after each reset, so the
// background does not fall back to the terminal's.
func Paint(style lipgloss.Style, text string, width int) string {
	if width <= 0 {
		return ""
	}
	text = presentation.Replace(text)
	if lipgloss.Width(text) > width {
		text = ansi.Truncate(text, width, "")
	}
	pad := width - lipgloss.Width(text)
	if pad < 0 {
		pad = 0
	}
	if strings.Contains(text, "\x1b[") {
		if open := styleOpen(style); open != "" {
			text = strings.ReplaceAll(text, "\x1b[0m", "\x1b[0m"+open)
			text = strings.ReplaceAll(text, "\x1b[m", "\x1b[m"+open)
		}
	}
	return style.Render(text + strings.Repeat(" ", pad))
}

// styleOpen is the escape sequence style writes before its text.
func styleOpen(style lipgloss.Style) string {
	const mark = "\x00"
	out := style.Render(mark)
	if i := strings.Index(out, mark); i > 0 {
		return out[:i]
	}
	return ""
}

// Pane draws a bordered column. width and height are the outer size.
func Pane(content string, width, height int, border, bg, fg lipgloss.Color) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if width < 3 || height < 3 {
		return lipgloss.NewStyle().Width(width).Height(height).Background(bg).Foreground(fg).Render(content)
	}
	innerW := width - 2
	innerH := height - 2
	return lipgloss.NewStyle().
		Width(innerW).
		Height(innerH).
		Border(lipgloss.NormalBorder()).
		BorderForeground(border).
		Background(bg).
		Foreground(fg).
		Render(content)
}

// Lines joins exactly height lines, each fitted to width.
func Lines(rows []string, width, height int) string {
	if height < 1 {
		return ""
	}
	out := make([]string, height)
	for i := 0; i < height; i++ {
		if i < len(rows) {
			out[i] = Fit(rows[i], width)
		} else {
			out[i] = strings.Repeat(" ", width)
		}
	}
	return strings.Join(out, "\n")
}
