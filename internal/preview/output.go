package preview

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
)

// Placement describes a graphic anchored at an absolute terminal cell.
type Placement struct {
	Generation           uint64
	Col, Row, Cols, Rows int
	Data, Delete         string
}

func Marker(generation uint64) string { return fmt.Sprintf("\x1b]sunny-preview=%d\x07", generation) }

var markerPattern = regexp.MustCompile("\x1b\\]sunny-preview=[0-9]+\x07")

// Output serializes graphics with Bubble Tea's existing renderer writes.
// Set only publishes state; terminal I/O stays on the renderer goroutine.
type Output struct {
	*os.File
	desired atomic.Pointer[Placement]
	mu      sync.Mutex
	drawn   *Placement
}

func (o *Output) Set(p *Placement) { o.desired.Store(p) }
func (o *Output) clear() {
	if o.drawn == nil {
		return
	}
	p := o.drawn
	var b strings.Builder
	b.WriteString("\x1b7")
	b.WriteString(p.Delete)
	for row := 0; row < p.Rows; row++ {
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[%dX", p.Row+row, p.Col, p.Cols)
	}
	b.WriteString("\x1b8")
	_, _ = o.File.WriteString(b.String())
	o.drawn = nil
}
func (o *Output) Write(data []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	frame := string(data)
	desired := o.desired.Load()
	leaving := strings.Contains(frame, "\x1b[?1049l") || strings.Contains(frame, "\x1b[?47l")
	clearing := strings.Contains(frame, "\x1b[2J")
	if o.drawn != nil && (desired == nil || desired.Generation != o.drawn.Generation || leaving || clearing) {
		o.clear()
	}
	match := desired != nil && strings.Contains(frame, Marker(desired.Generation))
	frame = markerPattern.ReplaceAllString(frame, "")
	if _, err := o.File.WriteString(frame); err != nil {
		return 0, err
	}
	if match && !leaving && o.drawn == nil {
		_, err := fmt.Fprintf(o.File, "\x1b7\x1b[%d;%dH%s\x1b8", desired.Row, desired.Col, desired.Data)
		if err != nil {
			return 0, err
		}
		o.drawn = desired
	}
	return len(data), nil
}

// Override the embedded file method so io.WriteString follows the same path.
func (o *Output) WriteString(s string) (int, error) { return o.Write([]byte(s)) }

func (o *Output) Finish() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.clear()
}
