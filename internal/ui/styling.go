// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"mellium.im/xmpp/styling"
)

// StyleMessage renders XEP-0393 message styling on top of base. Every run of
// text carries base, so the background survives the styled spans. XMPP has no
// Markdown; this is the only inline styling NuriX reads.
func StyleMessage(body string, base lipgloss.Style) string {
	if body == "" {
		return body
	}
	d := styling.NewDecoder(strings.NewReader(body))
	var b strings.Builder
	for d.Next() {
		tok := d.Token()
		mask := d.Style()
		text := string(tok.Data)
		if text == "" {
			continue
		}
		style := base
		if mask&styling.SpanStrong != 0 {
			style = style.Bold(true)
		}
		if mask&styling.SpanEmph != 0 {
			style = style.Italic(true)
		}
		if mask&styling.SpanStrike != 0 {
			style = style.Strikethrough(true)
		}
		if mask&styling.SpanPre != 0 || mask&styling.BlockPre != 0 {
			style = style.Faint(true)
		}
		if mask&styling.BlockQuote != 0 {
			style = style.Foreground(lipgloss.Color("#75715E"))
		}
		b.WriteString(style.Render(text))
	}
	if b.Len() == 0 {
		return base.Render(body)
	}
	return b.String()
}
