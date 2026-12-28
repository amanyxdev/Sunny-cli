package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"sunny/internal/history"
	"sunny/internal/preview"
	"sunny/internal/update"
)

func TestDashboardRendering(t *testing.T) {
	profile, dark, version := lipgloss.ColorProfile(), lipgloss.HasDarkBackground(), update.Version
	lipgloss.SetColorProfile(termenv.TrueColor)
	update.Version = "v0.4.0"
	t.Cleanup(func() {
		lipgloss.SetColorProfile(profile)
		lipgloss.SetHasDarkBackground(dark)
		update.Version = version
	})
	for _, dark := range []bool{true, false} {
		lipgloss.SetHasDarkBackground(dark)
		for _, size := range []tea.WindowSizeMsg{
			{Width: 120, Height: 40},
			{Width: 80, Height: 32},
			{Width: 80, Height: 30},
			{Width: 80, Height: 29},
			{Width: 80, Height: 24},
			{Width: 50, Height: 15},
			{Width: 50, Height: 40},
			{Width: 25, Height: 8},
		} {
			t.Run(fmt.Sprintf("%dx%d/dark=%v", size.Width, size.Height, dark), func(t *testing.T) {
				m := New()
				m.dashboard.animating = false
				m.dashboard.ip, m.dashboard.transfers = "192.168.1.10", 12
				updated, _ := m.Update(size)
				m = updated.(Model)
				for _, available := range []bool{false, true} {
					if available {
						updated, _ := m.Update(releaseCheckedMsg{release: &update.Release{Version: "v0.4.1"}})
						m = updated.(Model)
					}
					view := m.View()
					lines := strings.Split(view, "\n")
					if len(lines) != size.Height {
						t.Fatalf("height %d, want %d", len(lines), size.Height)
					}
					for _, line := range lines {
						if got := lipgloss.Width(line); got != size.Width {
							t.Fatalf("width %d, want %d: %q", got, size.Width, line)
						}
						assertNoBackground(t, line)
					}
					plain := ansi.Strip(view)
					for _, label := range []string{"Files", "History", "Receive", "Quit"} {
						if !strings.Contains(plain, label) {
							t.Fatalf("missing %s", label)
						}
					}
					if strings.Contains(plain, "Update") != available {
						t.Fatal("incorrect Update menu visibility")
					}
					if strings.TrimSpace(lines[len(lines)-1]) != "" {
						t.Fatal("missing empty row below version")
					}
					last := ansi.Strip(lines[len(lines)-2])
					wantVersion := "v0.4.0"
					if available {
						wantVersion += " -> v0.4.1 available (press u)"
						if size.Width < 40 {
							wantVersion = "v0.4.0 -> v0.4.1 (u)"
						}
					}
					if strings.TrimSpace(last) != wantVersion {
						t.Fatalf("version line = %q, want %q", last, wantVersion)
					}
					if !strings.Contains(lines[len(lines)-2], lipgloss.NewStyle().Foreground(text).Render(wantVersion)) {
						t.Fatal("version does not use the brighter theme text color")
					}
					left := len(last) - len(strings.TrimLeft(last, " "))
					right := len(last) - len(strings.TrimRight(last, " "))
					if left-right > 1 || right-left > 1 {
						t.Fatalf("version not centered: %q", last)
					}
					if size.Width >= 50 && !strings.Contains(plain, "LAN 192.168.1.10 · 12 transfers") {
						t.Fatal("LAN or transfer count missing")
					}
					large := size.Width >= 80 && size.Height >= 28
					if large != strings.Contains(plain, "███████╗") {
						t.Fatal("large logo at incorrect terminal size")
					}
					if (!large && size.Width >= 50 && size.Height >= 12) != strings.Contains(plain, dashboardWordmark) {
						t.Fatal("compact wordmark at incorrect terminal size")
					}
					if (size.Width >= 80 && size.Height >= 32) != strings.Contains(plain, "─ █████ ─") {
						t.Fatal("sun visible at incorrect terminal size")
					}
					assertDashboardSpacing(t, m, strings.Split(plain, "\n"))
				}
			})
		}
	}
}

func assertDashboardSpacing(t *testing.T, m Model, lines []string) {
	t.Helper()
	find := func(fragment string) int {
		for i, line := range lines {
			if strings.Contains(line, fragment) {
				return i
			}
		}
		return -1
	}
	tagline := find("Share files across your local network")
	if tagline >= 0 {
		logoRows := strings.Split(dashboardLogo, "\n")
		logoEnd := find(strings.TrimSpace(logoRows[len(logoRows)-1]))
		if logoEnd < 0 {
			logoEnd = find(dashboardWordmark)
		}
		if logoEnd >= 0 && (tagline != logoEnd+2 || strings.TrimSpace(lines[logoEnd+1]) != "") {
			t.Fatal("expected one blank row between logo and tagline")
		}
	}
	stride := 1
	if m.height >= 30 {
		stride = 2
	}
	items := m.dashboardItems()
	last := -1
	for _, item := range items {
		row := find(item.label)
		if row < 0 {
			t.Fatalf("missing menu row %s", item.label)
		}
		if last >= 0 {
			if row != last+stride || (stride == 2 && strings.TrimSpace(lines[last+1]) != "") {
				t.Fatalf("incorrect spacing before %s", item.label)
			}
		}
		last = row
	}
	menuHeight := (len(items)-1)*stride + 1
	if m.height >= menuHeight+4 {
		if strings.TrimSpace(lines[last+1]) != "" || !strings.Contains(lines[last+2], m.dashboard.ip) {
			t.Fatal("expected info line after one blank row")
		}
	}
}

func TestDashboardNavigation(t *testing.T) {
	for _, tc := range []struct {
		key    string
		screen screen
	}{
		{"f", screenFiles},
		{"h", screenHistory},
		{"r", screenReceive},
	} {
		t.Run(tc.key, func(t *testing.T) {
			m := New()
			m.history.store = history.Open(filepath.Join(t.TempDir(), "history.json"))
			if m.currentScreen() != screenDashboard || m.browserActive() {
				t.Fatal("default did not open dashboard")
			}
			m = key(m, runes(tc.key))
			if m.currentScreen() != tc.screen {
				t.Fatalf("%s routed to %v", tc.key, m.currentScreen())
			}
			m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
			if m.currentScreen() != screenDashboard {
				t.Fatal("Esc did not return to dashboard")
			}
		})
	}
	m := newFilesModel()
	if m.currentScreen() != screenFiles || !m.browserActive() {
		t.Fatal("start_screen=files did not skip dashboard")
	}
	m = key(m, runes("/"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenFiles {
		t.Fatal("Esc should cancel a filter first")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenDashboard {
		t.Fatal("Esc should return to dashboard after closing filter")
	}
	m = key(m, runes("?"))
	if !strings.Contains(m.View(), "DASHBOARD HELP") {
		t.Fatal("dashboard help missing")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenDashboard || m.help {
		t.Fatal("dashboard help did not close")
	}
	m = key(m, runes("j"))
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	m = key(m, runes("k"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.currentScreen() != screenHistory {
		t.Fatal("keyboard selection did not open History")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	_, quit := m.Update(runes("q"))
	if quit == nil {
		t.Fatal("quit command missing")
	}
	if _, ok := quit().(tea.QuitMsg); !ok {
		t.Fatal("q did not quit")
	}
}

func TestDashboardUpdateAndMouse(t *testing.T) {
	m := New()
	m = key(m, runes("u"))
	if m.updater.installing || m.updatePopup() {
		t.Fatal("u acted without an update")
	}
	m.dashboard.selected = len(m.dashboardItems()) - 1
	updated, _ := m.Update(releaseCheckedMsg{release: &update.Release{Version: "v0.4.1"}})
	m = updated.(Model)
	if m.currentScreen() != screenDashboard || m.dashboardItems()[m.dashboard.selected].key != "q" {
		t.Fatal("release discovery interrupted dashboard or changed selected action")
	}
	files := key(m, runes("f"))
	if files.currentScreen() != screenFiles {
		t.Fatal("Files shortcut was interrupted by an already announced update")
	}
	updated, cmd := m.Update(runes("u"))
	updating := updated.(Model)
	if cmd == nil || !updating.updater.installing || updating.currentScreen() != screenUpdate {
		t.Fatal("dashboard u did not start existing update flow")
	}
	updated, _ = updating.Update(releaseInstalledMsg{err: errors.New("download failed")})
	updating = key(updated.(Model), tea.KeyMsg{Type: tea.KeyEsc})
	if updating.currentScreen() != screenDashboard {
		t.Fatal("dismissing update error did not return to dashboard")
	}

	for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 40}, {Width: 81, Height: 24}, {Width: 50, Height: 15}} {
		t.Run(fmt.Sprintf("%dx%d", size.Width, size.Height), func(t *testing.T) {
			updated, _ := m.Update(size)
			model := updated.(Model)
			if size.Height >= 30 {
				layout := model.dashboardLayout()
				click := tea.MouseMsg{X: layout.menuLeft, Y: layout.menuTop + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
				next, cmd := model.Update(click)
				got := next.(Model)
				if got.currentScreen() != screenDashboard || got.dashboard.selected != model.dashboard.selected || cmd != nil {
					t.Fatal("blank menu row activated an item")
				}
			}
			for _, item := range model.dashboardItems() {
				found := false
				for y, line := range strings.Split(ansi.Strip(model.View()), "\n") {
					if !strings.Contains(line, item.label) || !strings.HasSuffix(strings.TrimSpace(line), item.key) {
						continue
					}
					x := lipgloss.Width(strings.TrimRight(line, " ")) - 1
					click := tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
					next, cmd := model.Update(click)
					got := next.(Model)
					switch item.key {
					case "f":
						if got.currentScreen() != screenFiles {
							t.Fatal("mouse did not open Files")
						}
					case "h":
						if got.currentScreen() != screenHistory {
							t.Fatal("mouse did not open History")
						}
					case "r":
						if got.currentScreen() != screenReceive {
							t.Fatal("mouse did not open Receive")
						}
					case "u":
						if !got.updater.installing {
							t.Fatal("mouse did not start update")
						}
					case "q":
						if cmd == nil {
							t.Fatal("mouse did not quit")
						}
						if _, ok := cmd().(tea.QuitMsg); !ok {
							t.Fatal("mouse did not quit")
						}
					}
					found = true
					break
				}
				if !found {
					t.Fatalf("could not locate rendered %s row", item.label)
				}
			}
		})
	}
}

func TestDashboardClosesNestedScreensFirst(t *testing.T) {
	m := New()
	m.history.store = history.Open(filepath.Join(t.TempDir(), "history.json"))
	if err := m.history.store.Save(history.Entry{ID: "transfer", Status: history.Done}); err != nil {
		t.Fatal(err)
	}
	m = key(m, runes("h"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenHistory || m.history.detail {
		t.Fatal("Esc should close history details before leaving")
	}
	m = key(m, runes("c"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenHistory || m.history.confirm {
		t.Fatal("Esc should dismiss history confirmation first")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	m = key(m, runes("r"))
	m.receive.folder = t.TempDir()
	m = key(m, runes("f"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenReceive || m.receive.picking {
		t.Fatal("Esc should leave folder picker before receive mode")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenDashboard {
		t.Fatal("Esc should return from receive setup to dashboard")
	}
}

func TestDashboardSettingsAndInfo(t *testing.T) {
	config := preview.Defaults()
	config.Icons, config.Animations = false, false
	m := NewWithPreview(config, preview.Disabled{}, nil)
	if m.dashboard.animating || m.dashboard.animationTick() != nil {
		t.Fatal("animation disabled but still active")
	}
	view := ansi.Strip(m.View())
	if strings.Contains(view, iconFolder) || !strings.Contains(view, "-  Files") {
		t.Fatal("plain menu icon fallback missing")
	}
	if version := strings.TrimSpace(ansi.Strip(m.dashboardVersion())); version != update.Version {
		t.Fatalf("version = %q, want %q", version, update.Version)
	}
	m.history.store = history.Open(filepath.Join(t.TempDir(), "history.json"))
	for _, direction := range []history.Direction{history.Sent, history.Received} {
		if err := m.history.store.Save(history.Entry{ID: string(direction), Direction: direction}); err != nil {
			t.Fatal(err)
		}
	}
	m.history.direction = history.Sent
	updated, _ := m.Update(m.dashboardInfo()())
	m = updated.(Model)
	if m.dashboard.transfers != 2 {
		t.Fatal("dashboard count did not include all history")
	}
	m = key(m, runes("f"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.dashboard.animating {
		t.Fatal("animation started after returning despite disabled settings")
	}
	updated, _ = m.Update(dashboardInfoMsg{revision: m.dashboard.infoRevision - 1, transfers: 99})
	if updated.(Model).dashboard.transfers != 2 {
		t.Fatal("stale dashboard info accepted")
	}
	m = New()
	for i := 0; i < len(logoColors); i++ {
		updated, _ = m.Update(dashboardFrameMsg{})
		m = updated.(Model)
	}
	if m.dashboard.animating {
		t.Fatal("logo animation did not finish")
	}
	m = key(m, runes("f"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.dashboard.animating {
		t.Fatal("logo animation restarted")
	}

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 12, Height: 1})
	m = updated.(Model)
	if got := strings.TrimSpace(ansi.Strip(m.View())); got != update.Version {
		t.Fatalf("only row = %q, want %s", got, update.Version)
	}
}
