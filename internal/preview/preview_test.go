package preview

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestDetection(t *testing.T) {
	for _, tc := range []struct {
		env        map[string]string
		mode, want string
	}{
		{map[string]string{"KITTY_WINDOW_ID": "1"}, "auto", "kitty"},
		{map[string]string{"TERM": "xterm-kitty"}, "auto", "kitty"},
		{map[string]string{"TERM_PROGRAM": "WezTerm"}, "auto", "kitty"},
		{map[string]string{"TERM_PROGRAM": "ghostty"}, "auto", "kitty"},
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, "auto", "iterm"},
		{map[string]string{"TERM": "foot"}, "auto", "sixel"},
		{map[string]string{"TERM": "xterm-256color"}, "auto", "halfblock"},
		{map[string]string{"TMUX": "1", "TERM_PROGRAM": "WezTerm"}, "auto", "halfblock"},
		{map[string]string{"SSH_CONNECTION": "1", "KITTY_WINDOW_ID": "1"}, "auto", "halfblock"},
		{map[string]string{"TMUX": "1"}, "kitty", "kitty"},
		{nil, "off", "off"},
	} {
		get := func(k string) string { return tc.env[k] }
		if got := Detect(tc.mode, get, nil).Name(); got != tc.want {
			t.Errorf("%v %s: got %s, want %s", tc.env, tc.mode, got, tc.want)
		}
	}
	get := func(string) string { return "" }
	if got := Detect("auto", get, func() string { return "sixel" }).Name(); got != "sixel" {
		t.Fatal(got)
	}
	if Detect("auto", get, nil).Supported() {
		t.Fatal("colorless terminal supported")
	}
}

func TestBinary(t *testing.T) {
	for _, tc := range []struct {
		data []byte
		want bool
	}{
		{[]byte("hello\n café"), false}, {[]byte("a\x00b"), true}, {[]byte{0xff}, true}, {nil, false},
	} {
		if got := Binary(tc.data); got != tc.want {
			t.Errorf("%q: %t", tc.data, got)
		}
	}
}

func TestClean(t *testing.T) {
	raw := "hello\x1b[31mred\x1b[0m\n\t\x1b]52;c;abc\x07\r\x00\x7f\u0085\u202eend"
	if got := Clean(raw); got != "hellored\n\tend" {
		t.Fatalf("got %q", got)
	}
}

func TestLRU(t *testing.T) {
	c := NewCache(2)
	a, b, d := Key{Path: "a"}, Key{Path: "b"}, Key{Path: "d"}
	c.Put(a, Result{Note: "a"})
	c.Put(b, Result{Note: "b"})
	if _, ok := c.Get(a); !ok {
		t.Fatal("missing a")
	}
	c.Put(d, Result{Note: "d"})
	if _, ok := c.Get(b); ok {
		t.Fatal("least recently used entry survived")
	}
	c.Put(a, Result{Note: "new"})
	if r, ok := c.Get(a); !ok || r.Note != "new" {
		t.Fatal("replacement failed")
	}
	if _, ok := c.Get(Key{Path: "a", Size: 1}); ok {
		t.Fatal("size ignored")
	}
}

func TestHalfblock(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for _, h := range []Halfblock{{TrueColor: true}, {Color256: true}} {
		result := h.Render(img, 4, 2)
		lines := strings.Split(result, "\n")
		if len(lines) != 2 {
			t.Fatalf("rows=%d", len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) != 4 || strings.Count(line, "▀") != 4 {
				t.Fatalf("bad row %q", line)
			}
		}
	}
	if (Halfblock{}).Render(img, 4, 2) != "" {
		t.Fatal("unsupported terminal rendered")
	}
}

func TestImageLimits(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	backend := Halfblock{TrueColor: true}
	if r := loadImage(bytes.NewReader(data.Bytes()), 26*1024*1024, 25, backend, 4, 2); !strings.Contains(r.Note, "disk size") {
		t.Fatal(r)
	}
	if r := loadImage(bytes.NewReader(data.Bytes()), int64(data.Len()), 25, backend, 4, 2); r.Graphic == "" || r.Width != 2 {
		t.Fatal(r)
	}
	// PNG's IHDR carries dimensions independently of the compressed image.
	huge := bytes.Clone(data.Bytes())
	binary.BigEndian.PutUint32(huge[16:20], 10001)
	binary.BigEndian.PutUint32(huge[20:24], 10001)
	binary.BigEndian.PutUint32(huge[29:33], crc32.ChecksumIEEE(huge[12:29]))
	if r := loadImage(bytes.NewReader(huge), int64(len(huge)), 25, backend, 4, 2); !strings.Contains(r.Note, "megapixel") {
		t.Fatal(r)
	}
	if r := loadImage(bytes.NewReader([]byte("broken")), 6, 25, backend, 4, 2); r.Note == "" {
		t.Fatal("corrupt image accepted")
	}
}

func TestLoadContent(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(text, []byte(strings.Repeat("line\n", 150)), 0600); err != nil {
		t.Fatal(err)
	}
	if r := Load(text, Disabled{}, 10, 10, 25); len(r.Lines) != 100 || r.Note != "Preview truncated" {
		t.Fatal(r)
	}
	archive := filepath.Join(dir, "file.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for i := 0; i < 51; i++ {
		if _, err = z.Create(fmt.Sprintf("entry-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if r := Load(archive, Disabled{}, 10, 10, 25); r.Count != 51 || len(r.Entries) != 50 {
		t.Fatal(r)
	}
	if r := Load(dir, Disabled{}, 10, 10, 25); r.Count != 2 {
		t.Fatal(r)
	}
}

func TestPDFGetsVisibleInfoCard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "document.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result := Load(path, Disabled{}, 10, 10, 25)
	if !strings.Contains(result.Note, "PDF document") {
		t.Fatalf("PDF preview note: %q", result.Note)
	}
}

func TestOutputPlacementAndClear(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := &Output{File: f}
	out.Set(&Placement{Generation: 2, Row: 10, Col: 51, Rows: 2, Cols: 5, Data: "GRAPHIC", Delete: "DELETE"})
	for _, frame := range []string{Marker(1), Marker(2), Marker(2)} {
		if _, err = out.Write([]byte(frame)); err != nil {
			t.Fatal(err)
		}
	}
	out.Set(nil)
	if _, err = out.WriteString("next frame"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Count(s, "GRAPHIC") != 1 || strings.Count(s, "DELETE") != 1 || strings.Contains(s, "sunny-preview") || !strings.Contains(s, "\x1b[10;51HGRAPHIC") {
		t.Fatalf("%q", s)
	}
}
