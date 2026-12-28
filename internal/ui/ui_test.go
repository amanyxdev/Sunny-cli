package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"sunny/internal/history"
	"sunny/internal/preview"
	"sunny/internal/server"
	"sunny/internal/update"
)

func newFilesModel() Model {
	config := preview.Defaults()
	config.StartScreen = "files"
	return NewWithPreview(config, preview.Halfblock{TrueColor: true}, nil)
}

func key(m Model, message tea.KeyMsg) Model {
	updated, _ := m.Update(message)
	return updated.(Model)
}
func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestFileIconsAndFilter(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "photos.jpg"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"café.JPG", "main.go", "unknown"} {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	m := newFilesModel()
	m.load(folder)
	view := m.files.View()
	for _, title := range []string{"\uf07b photos.jpg/", "\uf1c5 café.JPG", "\uf1c9 main.go", "\uf15b unknown"} {
		if !strings.Contains(view, title) {
			t.Fatalf("missing icon or filename %q", title)
		}
	}
	marked := m.files.Items()[0].(item)
	marked.marked = true
	if marked.Title() != "✓ \uf07b photos.jpg/" {
		t.Fatalf("marked folder title: %q", marked.Title())
	}
	ranks := m.files.Filter("JPG", []string{"café.JPG", "main.go"})
	if len(ranks) != 1 || ranks[0].Index != 0 {
		t.Fatalf("search should match the filename: %v", ranks)
	}
	for i, index := range ranks[0].MatchedIndexes {
		if index != 9+i {
			t.Fatalf("incorrect match position after icon: %v", ranks[0].MatchedIndexes)
		}
	}
}

func TestSelectionAndReturnFlow(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", ".hidden.txt"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("123"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(folder, ".hidden-folder"), 0700); err != nil {
		t.Fatal(err)
	}
	m := newFilesModel()
	m.load(folder)
	if len(m.files.Items()) != 2 {
		t.Fatal("hidden entries were included in the file list")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	if len(m.selected) != 1 || m.files.Index() != 1 || !strings.Contains(m.View(), "1 selected · 3 B") {
		t.Fatal("space did not mark and advance")
	}
	m = key(m, runes("a"))
	if len(m.selected) != 2 || !strings.Contains(m.View(), "2 selected · 6 B") {
		t.Fatal("select all did not update the total")
	}
	m.result = &server.Snapshot{State: server.Done}
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.selected) != 0 || m.result != nil {
		t.Fatal("return did not clear selection")
	}
	m = key(m, runes("a"))
	m.result = &server.Snapshot{State: server.Cancelled}
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.selected) != 2 || m.result != nil {
		t.Fatal("keep selection was not honored")
	}
	m = key(m, runes("A"))
	if len(m.selected) != 0 {
		t.Fatal("clear selection failed")
	}
}

func TestHistoryNavigation(t *testing.T) {
	store := history.Open(filepath.Join(t.TempDir(), "history.json"))
	entry := history.Entry{ID: "one", Timestamp: time.Now(), DeviceType: "Android", Browser: "Chrome", IP: "192.168.1.10", Items: []history.Item{{Name: "missing", Path: filepath.Join(t.TempDir(), "missing")}}, Status: history.Done, TotalSize: 4096}
	if err := store.Save(entry); err != nil {
		t.Fatal(err)
	}
	m := newFilesModel()
	m.history.store = store
	m = key(m, runes("h"))
	if !m.historyTab || !strings.Contains(m.View(), "Android") || !strings.Contains(m.View(), "Today") {
		t.Fatal("history row not rendered")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.history.detail || !strings.Contains(m.View(), "Chrome") {
		t.Fatal("details did not open")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	m = key(m, runes("r"))
	if m.starting || !strings.Contains(m.history.message, "no longer available") {
		t.Fatal("missing resend not handled")
	}
	m = key(m, runes("c"))
	if !m.history.confirm {
		t.Fatal("clear confirmation missing")
	}
	m = key(m, runes("n"))
	if m.history.confirm || len(m.history.entries) != 1 {
		t.Fatal("cancelled clear changed history")
	}
	m = key(m, runes("c"))
	m = key(m, runes("y"))
	if len(m.history.entries) != 0 || !strings.Contains(m.View(), "No transfers yet") {
		t.Fatal("history was not cleared")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.historyTab {
		t.Fatal("tab did not return to browser")
	}
}

func TestUpdateWaitsForTransferAndCanBeDismissed(t *testing.T) {
	m := newFilesModel()
	m.result = &server.Snapshot{State: server.Done}
	updated, _ := m.Update(releaseCheckedMsg{release: &update.Release{Version: "v0.4.0"}})
	m = updated.(Model)
	if m.updatePopup() {
		t.Fatal("update interrupted transfer result")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.updatePopup() || !strings.Contains(m.View(), "New update available") {
		t.Fatal("update prompt missing after return")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.updatePopup() || !strings.Contains(m.View(), "Update to v0.4.0") {
		t.Fatal("update prompt was not dismissed")
	}
	m = key(m, runes("u"))
	if !m.updatePopup() {
		t.Fatal("update prompt was not reopened")
	}
	m = key(m, runes("u"))
	if !m.updater.installing {
		t.Fatal("update was not started")
	}
	updated, _ = m.Update(releaseInstalledMsg{})
	m = updated.(Model)
	if !m.updater.installed || !strings.Contains(m.View(), "Sunny updated") {
		t.Fatal("update success was not displayed")
	}
}
