// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
)

// Block is one run of a message. Code is true for an XEP-0393 preformatted block.
type Block struct {
	Code bool
	Lang string
	Text string
}

// Blocks splits a body into prose and XEP-0393 preformatted blocks. A block
// opens with a line that starts with ``` and closes with a line that is only
// ```. An unclosed block runs to the end of the message. The rest of the
// opening line is a hint, shown on the frame.
func Blocks(body string) []Block {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	var parts []Block
	var prose []string
	flush := func() {
		text := strings.Trim(strings.Join(prose, "\n"), "\n")
		prose = nil
		if strings.TrimSpace(text) == "" {
			return
		}
		parts = append(parts, Block{Text: text})
	}
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "```") {
			prose = append(prose, lines[i])
			continue
		}
		flush()
		hint := cleanHint(strings.TrimPrefix(lines[i], "```"))
		var code []string
		i++
		for i < len(lines) && strings.TrimRight(lines[i], " \t") != "```" {
			code = append(code, lines[i])
			i++
		}
		parts = append(parts, Block{Code: true, Lang: hint, Text: strings.Join(code, "\n")})
	}
	flush()
	if len(parts) == 0 {
		return []Block{{Text: body}}
	}
	return parts
}

// Layout turns one message into rows that fit width. A preformatted block is a
// frame. prose styles each prose line; it may be nil.
func Layout(head, body string, width int, prose func(string) string) []string {
	if width < 1 {
		width = 1
	}
	if prose == nil {
		prose = func(s string) string { return s }
	}
	var rows []string
	line := head
	for _, block := range Blocks(body) {
		if block.Code {
			if line != "" {
				rows = append(rows, line)
				line = ""
			}
			rows = append(rows, frameCode(block.Lang, block.Text, width)...)
			continue
		}
		for _, part := range proseLines(block.Text) {
			part = prose(part)
			if line != "" {
				line += " " + part
				rows = append(rows, line)
				line = ""
				continue
			}
			rows = append(rows, part)
		}
	}
	if line != "" {
		rows = append(rows, line)
	}
	if len(rows) == 0 {
		return []string{head}
	}
	return rows
}

// IsFrame reports whether a row is part of a code frame.
func IsFrame(row string) bool {
	return strings.HasPrefix(row, "┌") || strings.HasPrefix(row, "│") || strings.HasPrefix(row, "└")
}

func proseLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.Contains(text, "\n") {
		text = strings.TrimSpace(text)
		if text == "" {
			return nil
		}
		return []string{text}
	}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

func cleanHint(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		s = s[:i]
	}
	var b strings.Builder
	for _, r := range s {
		if r > unicode.MaxASCII {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("+#.-_", r) {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if runes := []rune(out); len(runes) > 16 {
		out = string(runes[:16])
	}
	return out
}

func frameCode(lang, source string, width int) []string {
	source = strings.ReplaceAll(source, "\t", "    ")
	codeLines := strings.Split(source, "\n")
	if width < 4 {
		if lang != "" {
			return append([]string{lang}, codeLines...)
		}
		return codeLines
	}
	inner := width - 4
	if inner < 1 {
		inner = 1
	}
	rows := []string{topBorder(lang, width)}
	for _, line := range codeLines {
		for _, part := range wrapCells(line, inner) {
			rows = append(rows, "│ "+padCells(part, inner)+" │")
		}
	}
	rows = append(rows, "└"+strings.Repeat("─", width-2)+"┘")
	return rows
}

func topBorder(lang string, width int) string {
	inner := width - 2
	label := ""
	if lang != "" {
		label = " " + lang + " "
		if lipgloss.Width(label) > inner {
			label = ""
		}
	}
	dashes := inner - lipgloss.Width(label)
	if dashes < 0 {
		dashes = 0
	}
	return "┌" + label + strings.Repeat("─", dashes) + "┐"
}

func wrapCells(s string, width int) []string {
	if s == "" {
		return []string{""}
	}
	var lines []string
	var b strings.Builder
	n := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if rw < 1 {
			rw = 1
		}
		if n > 0 && n+rw > width {
			lines = append(lines, b.String())
			b.Reset()
			n = 0
		}
		b.WriteRune(r)
		n += rw
	}
	if b.Len() > 0 {
		lines = append(lines, b.String())
	}
	return lines
}

func padCells(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}
