// Package qr renders a QR code with two modules per terminal row.
package qr

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	qrcode "github.com/skip2/go-qrcode"
)

func Render(url string) (string, error) {
	code, err := qrcode.New(url, qrcode.Low)
	if err != nil {
		return "", err
	}
	// Bitmap includes the standard four-module quiet zone, or two terminal rows.
	bitmap := code.Bitmap()
	// Prefer absolute black and white. Fall back to the brightest ANSI white
	// and black on terminals without an extended color palette.
	colors := "\x1b[30;107m"
	switch lipgloss.ColorProfile() {
	case termenv.TrueColor:
		colors = "\x1b[38;2;0;0;0;48;2;255;255;255m"
	case termenv.ANSI256:
		colors = "\x1b[38;5;16;48;5;231m"
	}
	var out strings.Builder
	for y := 0; y < len(bitmap); y += 2 {
		// Explicit white paper and black ink keep the quiet zone readable in dark terminals.
		out.WriteString(colors)
		for x := range bitmap[y] {
			top := bitmap[y][x]
			bottom := y+1 < len(bitmap) && bitmap[y+1][x]
			switch {
			case top && bottom:
				out.WriteRune('█')
			case top:
				out.WriteRune('▀')
			case bottom:
				out.WriteRune('▄')
			default:
				out.WriteByte(' ')
			}
		}
		out.WriteString("\x1b[0m")
		if y+2 < len(bitmap) {
			out.WriteByte('\n')
		}
	}
	return out.String(), nil
}
