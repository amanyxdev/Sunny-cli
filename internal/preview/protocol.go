package preview

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
)

type Protocol struct{ Mode string }

func (p Protocol) Name() string    { return p.Mode }
func (p Protocol) Supported() bool { return true }
func (p Protocol) Clear() string {
	if p.Mode == "kitty" {
		return "\x1b_Ga=d,d=I,i=314159,q=2\x1b\\"
	}
	return ""
}
func (p Protocol) Render(img image.Image, cols, rows int) string {
	cw, ch := CellPixels()
	// Keep aspect ratio, using measured cell dimensions where available.
	w, h := fit(img, cols*cw, max(1, rows*ch/2))
	if w == 0 {
		return ""
	}
	// Bound transmission size even on very large terminals.
	limit := 1600
	if p.Mode == "sixel" {
		limit = 800
	}
	if w > limit || h > limit {
		w, h = fit(img, min(w, limit), max(1, min(h, limit)/2))
	}
	resized := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			resized.SetRGBA(x, y, pixel(img, x, y, w, h))
		}
	}
	if p.Mode == "sixel" {
		return sixel(resized)
	}
	var data bytes.Buffer
	if png.Encode(&data, resized) != nil {
		return ""
	}
	payload := base64.StdEncoding.EncodeToString(data.Bytes())
	if p.Mode == "iterm" {
		return fmt.Sprintf("\x1b]1337;File=inline=1;width=%dpx;height=%dpx;preserveAspectRatio=1:%s\x07", w, h, payload)
	}
	var out strings.Builder
	for offset := 0; offset < len(payload); offset += 4096 {
		end := min(offset+4096, len(payload))
		more := 0
		if end < len(payload) {
			more = 1
		}
		if offset == 0 {
			fmt.Fprintf(&out, "\x1b_Ga=T,f=100,i=314159,q=2,C=1,m=%d;", more)
		} else {
			fmt.Fprintf(&out, "\x1b_Gm=%d;", more)
		}
		out.WriteString(payload[offset:end])
		out.WriteString("\x1b\\")
	}
	return out.String()
}

// sixel emits six-row bit planes using a fixed 216-color RGB cube.
func sixel(img *image.RGBA) string {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var out strings.Builder
	fmt.Fprintf(&out, "\x1bP0;0;0q\"1;1;%d;%d", w, h)
	for i := 0; i < 216; i++ {
		fmt.Fprintf(&out, "#%d;2;%d;%d;%d", i, i/36*20, (i/6)%6*20, i%6*20)
	}
	for y := 0; y < h; y += 6 {
		planes := make(map[int][]byte)
		for x := 0; x < w; x++ {
			for dy := 0; dy < 6 && y+dy < h; dy++ {
				c := palette(img.RGBAAt(x, y+dy)) - 16
				if planes[c] == nil {
					planes[c] = make([]byte, w)
				}
				planes[c][x] |= 1 << dy
			}
		}
		first := true
		for c := 0; c < 216; c++ {
			plane := planes[c]
			if plane == nil {
				continue
			}
			if !first {
				out.WriteByte('$')
			}
			first = false
			fmt.Fprintf(&out, "#%d", c)
			// Trim unused trailing columns and compress repeated sixels.
			end := len(plane)
			for end > 0 && plane[end-1] == 0 {
				end--
			}
			for start := 0; start < end; {
				next := start + 1
				for next < end && plane[next] == plane[start] {
					next++
				}
				if next-start >= 4 {
					fmt.Fprintf(&out, "!%d%c", next-start, plane[start]+63)
				} else {
					for n := start; n < next; n++ {
						out.WriteByte(plane[start] + 63)
					}
				}
				start = next
			}
		}
		if y+6 < h {
			out.WriteByte('-')
		}
	}
	out.WriteString("\x1b\\")
	return out.String()
}
