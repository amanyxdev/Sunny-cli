package preview

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

type Backend interface {
	Render(image.Image, int, int) string
	Clear() string
	Supported() bool
	Name() string
}

type Halfblock struct{ TrueColor, Color256 bool }

func (h Halfblock) Name() string    { return "halfblock" }
func (h Halfblock) Supported() bool { return h.TrueColor || h.Color256 }
func (h Halfblock) Clear() string   { return "" }
func fit(img image.Image, cols, rows int) (int, int) {
	b := img.Bounds()
	if cols <= 0 || rows <= 0 || b.Empty() {
		return 0, 0
	}
	scale := min(float64(cols)/float64(b.Dx()), float64(rows*2)/float64(b.Dy()))
	return max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))
}
func pixel(img image.Image, x, y, w, h int) color.RGBA {
	b := img.Bounds()
	r, g, bl, a := img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h).RGBA()
	// Composite transparency over the current theme background.
	return color.RGBA{uint8((r + uint32(30)*(65535-a)/255) >> 8), uint8((g + uint32(30)*(65535-a)/255) >> 8), uint8((bl + uint32(46)*(65535-a)/255) >> 8), 255}
}
func (h Halfblock) Render(img image.Image, cols, rows int) string {
	w, ph := fit(img, cols, rows)
	if w == 0 || !h.Supported() {
		return ""
	}
	var out strings.Builder
	for y := 0; y < ph; y += 2 {
		if y > 0 {
			out.WriteByte('\n')
		}
		for x := 0; x < w; x++ {
			top := pixel(img, x, y, w, ph)
			bottom := color.RGBA{30, 30, 46, 255}
			if y+1 < ph {
				bottom = pixel(img, x, y+1, w, ph)
			}
			if h.TrueColor {
				fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm", top.R, top.G, top.B, bottom.R, bottom.G, bottom.B)
			} else {
				fmt.Fprintf(&out, "\x1b[38;5;%d;48;5;%dm", palette(top), palette(bottom))
			}
			out.WriteRune('▀')
		}
		out.WriteString("\x1b[0m")
	}
	return out.String()
}
func palette(c color.RGBA) int {
	return 16 + 36*int((uint16(c.R)*5+127)/255) + 6*int((uint16(c.G)*5+127)/255) + int((uint16(c.B)*5+127)/255)
}

var imageSlots = make(chan struct{}, 1)

func loadImage(f io.ReadSeeker, size, maxMB int64, b Backend, cols, rows int) (r Result) {
	defer func() {
		if recover() != nil {
			r = Result{Note: "Image decoder failed"}
		}
	}()
	if size > min(maxMB, 25)*1024*1024 {
		return Result{Note: "Image exceeds disk size limit"}
	}
	imageSlots <- struct{}{}
	defer func() { <-imageSlots }()
	limit := min(maxMB, 25) * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return Result{Note: "Image exceeds disk size limit or is unreadable"}
	}
	reader := bytes.NewReader(data)
	cfg, _, err := image.DecodeConfig(reader)
	if err != nil {
		return Result{Note: "Invalid or unsupported image"}
	}
	r.Width, r.Height = cfg.Width, cfg.Height
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width) > 100_000_000/int64(cfg.Height) {
		r.Note = "Image exceeds 100 megapixel limit"
		return
	}
	if b == nil || !b.Supported() {
		r.Note = "Image preview unavailable in this terminal"
		return
	}
	if _, err = reader.Seek(0, io.SeekStart); err != nil {
		r.Note = "Image unavailable"
		return
	}
	img, _, err := image.Decode(reader)
	if err != nil {
		r.Note = "Invalid or unsupported image"
		return
	}
	r.Graphic = b.Render(img, cols, rows)
	if r.Graphic == "" {
		r.Note = "Image preview unavailable"
	}
	return
}
