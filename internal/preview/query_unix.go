//go:build linux || darwin

package preview

import (
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"
)

var da1 = regexp.MustCompile(`\x1b\[\?([0-9;]+)c`)

// Query runs before Bubble Tea owns the input. Polling bounds the entire probe.
func Query() string {
	if !term.IsTerminal(os.Stdout.Fd()) {
		return ""
	}
	fd, err := unix.Open("/dev/tty", unix.O_RDWR|unix.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer unix.Close(fd)
	state, err := term.MakeRaw(uintptr(fd))
	if err != nil {
		return ""
	}
	defer term.Restore(uintptr(fd), state)
	_, err = unix.Write(fd, []byte("\x1b_Gi=31,a=q,t=d,f=24,s=1,v=1;AAAA\x1b\\\x1b[c"))
	if err != nil {
		return ""
	}
	deadline := time.Now().Add(100 * time.Millisecond)
	var result strings.Builder
	buf := make([]byte, 512)
	for time.Now().Before(deadline) {
		ms := max(1, int(time.Until(deadline).Milliseconds()))
		poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(poll, ms)
		if err != nil || n == 0 {
			break
		}
		n, err = unix.Read(fd, buf)
		if err != nil || n == 0 {
			break
		}
		result.Write(buf[:n])
	}
	response := result.String()
	if strings.Contains(response, "i=31;OK") {
		return "kitty"
	}
	for _, match := range da1.FindAllStringSubmatch(response, -1) {
		for _, p := range strings.Split(match[1], ";") {
			if p == "4" {
				return "sixel"
			}
		}
	}
	return ""
}

func CellPixels() (int, int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err == nil && ws.Col > 0 && ws.Row > 0 && ws.Xpixel > 0 && ws.Ypixel > 0 {
		return max(1, int(ws.Xpixel)/int(ws.Col)), max(1, int(ws.Ypixel)/int(ws.Row))
	}
	return 8, 16
}
