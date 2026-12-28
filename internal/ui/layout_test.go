package ui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"sunny/internal/history"
	"sunny/internal/qr"
	"sunny/internal/server"
	"sunny/internal/update"
)

func TestTransferLayout(t *testing.T) {
	profile, dark := lipgloss.ColorProfile(), lipgloss.HasDarkBackground()
	t.Cleanup(func() {
		lipgloss.SetColorProfile(profile)
		lipgloss.SetHasDarkBackground(dark)
	})
	for _, profile := range []termenv.Profile{termenv.TrueColor, termenv.ANSI256, termenv.ANSI} {
		lipgloss.SetColorProfile(profile)
		for _, dark := range []bool{true, false} {
			lipgloss.SetHasDarkBackground(dark)
			m := newFilesModel()
			const url = "http://192.168.1.10:8080/abc"
			code, err := qr.Render(url)
			if err != nil {
				t.Fatal(err)
			}
			assertQR(t, code, profile)
			m.transfer = &server.Transfer{URL: url}
			m.code = code
			for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 120, Height: 40}, {Width: 55, Height: 24}} {
				t.Run(fmt.Sprintf("%v/dark=%v/%dx%d", profile, dark, size.Width, size.Height), func(t *testing.T) {
					updated, _ := m.Update(size)
					m := updated.(Model)
					m.result = &server.Snapshot{State: server.Waiting}
					send := m.View()
					assertScreen(t, send, size, code)
					if !strings.Contains(send, url) || !strings.Contains(ansi.Strip(send), "Scan with your phone") || !strings.Contains(send, string(server.Waiting)) {
						t.Fatal("send status, URL or hint missing")
					}
					m.result = &server.Snapshot{State: server.Done, Total: 1024, Speed: 2e6}
					done := m.View()
					assertScreen(t, done, size, "")
					// A small text snapshot of the finished block, including the
					// full-width progress bar even if the animation never ran.
					var content []string
					for _, line := range strings.Split(ansi.Strip(done), "\n") {
						if strings.TrimSpace(line) != "" {
							content = append(content, strings.TrimSpace(line))
						}
					}
					want := []string{"✓  Done", strings.Repeat("█", m.progress.Width), "1.0 KB sent · 2.00 MB/s", "[ ] Keep selection (space)", "Enter send more · Esc back · q quit"}
					if strings.Join(content, "\n") != strings.Join(want, "\n") {
						t.Fatalf("Done snapshot:\n%s", strings.Join(content, "\n"))
					}
					for _, fraction := range []float64{0, 0.5, 1} {
						if got := lipgloss.Width(m.progress.ViewAs(fraction)); got != m.progress.Width {
							t.Fatalf("progress at %v has width %d", fraction, got)
						}
					}
					m.result = nil
					m.transfer = nil
					m.receive = &receiveState{session: &server.Receiver{}, url: url, code: code, folder: "/tmp", expires: time.Now().Add(time.Minute)}
					assertScreen(t, m.View(), size, code)
					m.receive.showQR = true
					assertScreen(t, m.View(), size, code)
					m.receive.confirm = true
					assertScreen(t, m.View(), size, "")
					m.receive = nil
					m.transfer = &server.Transfer{URL: url}
					m.result = &server.Snapshot{State: server.Waiting}
					m.height = 15
					if view := m.View(); strings.Contains(view, "▀") || !strings.Contains(view, "Enlarge terminal") {
						t.Fatal("short screen did not fall back to URL")
					}
				})
			}
		}
	}
}

// Check the actual ANSI output as well as the visible geometry. Equal line
// widths alone cannot detect a background applied by an outer style.
func assertScreen(t *testing.T, view string, size tea.WindowSizeMsg, code string) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) != size.Height {
		t.Fatalf("height = %d, want %d", len(lines), size.Height)
	}
	var qrRows []string
	if code != "" {
		qrRows = strings.Split(code, "\n")
	}
	for _, line := range lines {
		if got := lipgloss.Width(line); got != size.Width {
			t.Fatalf("width = %d, want %d: %q", got, size.Width, line)
		}
		trimmed := strings.TrimSpace(line)
		if len(qrRows) > 0 && trimmed == qrRows[0] {
			qrRows = qrRows[1:]
			left := len(line) - len(strings.TrimLeft(line, " "))
			right := len(line) - len(strings.TrimRight(line, " "))
			if left-right > 1 || right-left > 1 {
				t.Fatalf("QR row not centered: %q", line)
			}
			continue
		}
		assertNoBackground(t, line)
		plain := ansi.Strip(line)
		if strings.TrimSpace(plain) != "" {
			left := len(plain) - len(strings.TrimLeft(plain, " "))
			right := len(plain) - len(strings.TrimRight(plain, " "))
			if left-right > 2 || right-left > 2 {
				t.Fatalf("text not centered: %q", line)
			}
		}
	}
	if len(qrRows) != 0 {
		t.Fatalf("%d QR rows missing or altered", len(qrRows))
	}
}

func assertNoBackground(t *testing.T, line string) {
	t.Helper()
	// Forbid all background SGR commands outside the QR, including
	// combined foreground/background commands and extended colors.
	for _, seq := range strings.Split(line, "\x1b[")[1:] {
		params, _, ok := strings.Cut(seq, "m")
		if !ok {
			continue
		}
		var values []int
		for _, param := range strings.Split(params, ";") {
			value, err := strconv.Atoi(param)
			if err != nil {
				break
			}
			values = append(values, value)
		}
		for i := 0; i < len(values); i++ {
			v := values[i]
			if v >= 40 && v <= 48 || v >= 100 && v <= 107 {
				t.Fatalf("unexpected background SGR: %q", line)
			}
			if v == 38 && i+1 < len(values) {
				switch values[i+1] {
				case 2:
					i += 4
				case 5:
					i += 2
				}
			}
		}
	}
}

func assertQR(t *testing.T, code string, profile termenv.Profile) {
	t.Helper()
	prefix := "\x1b[30;107m"
	switch profile {
	case termenv.TrueColor:
		prefix = "\x1b[38;2;0;0;0;48;2;255;255;255m"
	case termenv.ANSI256:
		prefix = "\x1b[38;5;16;48;5;231m"
	}
	rows := strings.Split(code, "\n")
	width := lipgloss.Width(code)
	for i, row := range rows {
		if !strings.HasPrefix(row, prefix) || !strings.HasSuffix(row, "\x1b[0m") || lipgloss.Width(row) != width {
			t.Fatalf("QR row is not isolated: %q", row)
		}
		plain := ansi.Strip(row)
		if !strings.HasPrefix(plain, "    ") || !strings.HasSuffix(plain, "    ") {
			t.Fatalf("QR row lacks four-module side quiet zone: %q", row)
		}
		if (i < 2 || i >= len(rows)-2) && strings.TrimSpace(plain) != "" {
			t.Fatalf("QR row lacks two-cell vertical quiet zone: %q", row)
		}
	}
}

func TestOtherViewsUseTerminalBackground(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })
	for _, width := range []int{55, 80, 120} {
		m := newFilesModel()
		updated, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		m = updated.(Model)
		check := func(name string) {
			t.Run(fmt.Sprintf("%s/%d", name, width), func(t *testing.T) {
				for _, line := range strings.Split(m.View(), "\n") {
					assertNoBackground(t, line)
				}
			})
		}
		check("browser")
		m.help = true
		check("help")
		m.help = false
		m.historyTab = true
		m.history.entries = []history.Entry{{Timestamp: time.Now(), Status: history.Done}}
		check("history")
		m.history.detail = true
		check("history-details")
		m.history.detail = false
		m.history.confirm = true
		check("history-confirm")
		m.historyTab = false
		m.receive = &receiveState{folder: "/tmp"}
		check("receive-setup")
		m.receive.picking = true
		check("receive-folder")
		m.receive = nil
		m.starting = true
		check("preparing")
		m.starting = false
		m.result = &server.Snapshot{State: server.Failed, Error: "Transfer failed"}
		check("failed")
		m.result = nil
		m.updater.release = &update.Release{Version: "v99.0.0"}
		check("update")
	}
}
