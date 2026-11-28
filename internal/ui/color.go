// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"image/color"

	"github.com/charmbracelet/lipgloss"
	xmppcolor "mellium.im/xmpp/color"
)

// NickColor returns a lipgloss color for a JID or nick (XEP-0392).
func NickColor(s string) lipgloss.Color {
	if s == "" {
		return lipgloss.Color("#F8F8F2")
	}
	ycbcr := xmppcolor.String(s, 180, xmppcolor.None)
	r, g, b, _ := color.YCbCr{
		Y:  ycbcr.Y,
		Cb: ycbcr.Cb,
		Cr: ycbcr.Cr,
	}.RGBA()
	return lipgloss.Color(rgbHex(uint8(r>>8), uint8(g>>8), uint8(b>>8)))
}

func rgbHex(r, g, b uint8) string {
	const hexdigits = "0123456789ABCDEF"
	return string([]byte{
		'#',
		hexdigits[r>>4], hexdigits[r&0xf],
		hexdigits[g>>4], hexdigits[g&0xf],
		hexdigits[b>>4], hexdigits[b&0xf],
	})
}
