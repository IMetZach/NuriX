package ui

import (
	"image/color"
	"strings"

	"github.com/charmbracelet/lipgloss"
	xmppcolor "mellium.im/xmpp/color"
	"mellium.im/xmpp/styling"
)

// StyleMessage renders XEP-0393 message styling into a lipgloss string.
func StyleMessage(body string, enabled bool) string {
	if !enabled || body == "" {
		return body
	}
	d := styling.NewDecoder(strings.NewReader(body))
	var b strings.Builder
	for d.Next() {
		tok := d.Token()
		mask := d.Style()
		text := string(tok.Data)
		style := lipgloss.NewStyle()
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
		return body
	}
	return b.String()
}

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
