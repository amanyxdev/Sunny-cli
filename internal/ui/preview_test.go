package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"sunny/internal/preview"
)

func TestPreviewNavigation(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"a.png", "b.txt"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("text"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := preview.Defaults()
	config.StartScreen = "files"
	m := NewWithPreview(config, preview.Protocol{Mode: "kitty"}, nil)
	m.load(folder)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(Model)
	gen := m.preview.generation
	updated, _ = m.Update(previewResultMsg{gen, preview.Result{Width: 4, Height: 4, Graphic: "GRAPHIC"}})
	m = updated.(Model)
	view := m.View()
	if !strings.Contains(view, preview.Marker(gen)) || strings.Contains(view, "GRAPHIC") {
		t.Fatalf("marker not in frame: %q", view)
	}
	if lipgloss.Width(view) > 100 || lipgloss.Height(view) > 24 {
		t.Fatalf("view %dx%d", lipgloss.Width(view), lipgloss.Height(view))
	}
	m = key(m, runes("j"))
	if m.preview.generation == gen || !m.preview.loading {
		t.Fatal("selection did not invalidate preview")
	}
	updated, _ = m.Update(previewResultMsg{gen, preview.Result{Note: "stale"}})
	m = updated.(Model)
	if m.preview.result.Note == "stale" {
		t.Fatal("stale result accepted")
	}
	m = key(m, runes("p"))
	if m.previewVisible() {
		t.Fatal("toggle failed")
	}
	m = key(m, runes("p"))
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 79, Height: 24})
	m = updated.(Model)
	if m.previewVisible() {
		t.Fatal("narrow preview visible")
	}
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(Model)
	if !m.previewVisible() {
		t.Fatal("preview did not return")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.currentScreen() != screenDashboard || m.preview.key != (preview.Key{}) || m.preview.result.Graphic != "" || m.preview.loading {
		t.Fatal("returning to dashboard did not invalidate the preview")
	}
}
