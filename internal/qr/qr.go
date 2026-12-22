// Package qr renders a QR code with two modules per terminal row.
package qr

import (
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

func Render(url string) (string, error) {
	code, err := qrcode.New(url, qrcode.Low)
	if err != nil {
		return "", err
	}
	bitmap := code.Bitmap()
	var out strings.Builder
	for y := 0; y < len(bitmap); y += 2 {
		// Explicit white paper and black ink keep the quiet zone readable in dark terminals.
		out.WriteString("\x1b[30;47m")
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
