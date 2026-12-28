package ui

import (
	"archive/zip"
	stdbytes "bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"sunny/internal/history"
)

func TestReceiveFolderAndHistory(t *testing.T) {
	folder := t.TempDir()
	m := newFilesModel()
	m.load(folder)
	m = key(m, runes("r"))
	if m.receive == nil || !strings.Contains(m.View(), "ShareCLI") {
		t.Fatal("receive setup did not open")
	}
	m = key(m, runes("f"))
	m.load(folder)
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	if m.receive.folder != folder || m.receive.picking {
		t.Fatal("folder selection failed")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.receive != nil || m.path != folder {
		t.Fatal("browser was not restored")
	}
	m.history.store = history.Open(filepath.Join(t.TempDir(), "history.json"))
	for _, dir := range []history.Direction{history.Sent, history.Received} {
		if err := m.history.store.Save(history.Entry{ID: string(dir), Direction: dir, Timestamp: time.Now(), SaveFolder: folder, Status: history.Done}); err != nil {
			t.Fatal(err)
		}
	}
	m = key(m, runes("h"))
	m = key(m, runes("f"))
	if len(m.history.entries) != 1 || m.history.entries[0].Direction != history.Sent {
		t.Fatal("sent filter")
	}
	m = key(m, runes("f"))
	if len(m.history.entries) != 1 || m.history.entries[0].Direction != history.Received {
		t.Fatal("received filter")
	}
	m = key(m, runes("r"))
	if m.starting {
		t.Fatal("received entry was resent")
	}
}

func TestReceiveLiveFlow(t *testing.T) {
	if os.Getenv("SHARECLI_LIVE_TEST") != "1" {
		t.Skip("set SHARECLI_LIVE_TEST=1 to test local listeners")
	}
	folder := t.TempDir()
	m := newFilesModel()
	m.history.store = history.Open(filepath.Join(t.TempDir(), "history.json"))
	m = key(m, runes("r"))
	m.receive.folder = folder
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.receive.session == nil || cmd == nil {
		t.Fatalf("start receive: %s", m.receive.message)
	}
	defer m.receive.session.Close()
	if !strings.Contains(m.View(), "▀") || !strings.Contains(m.View(), m.receive.url) {
		t.Fatal("receive QR or URL missing at default terminal size")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	page, err := client.Get(m.receive.url)
	if err != nil {
		t.Fatal(err)
	}
	uploadURL := page.Request.URL.String()
	oldURL := m.receive.url
	m.receive.refreshPairing()
	if oldURL == m.receive.url {
		t.Fatal("QR did not rotate after pairing")
	}
	html, err := io.ReadAll(page.Body)
	page.Body.Close()
	if err != nil || !strings.Contains(string(html), "Choose files") {
		t.Fatal("upload page unavailable")
	}
	var buffer stdbytes.Buffer
	writer := multipart.NewWriter(&buffer)
	part, err := writer.CreateFormFile("file", "phone.txt")
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(part, "hello")
	writer.Close()
	req, err := http.NewRequest("POST", uploadURL, &buffer)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-File-Size", "5")
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 201 {
		t.Fatalf("upload status %d", response.StatusCode)
	}
	for i := 0; i < 2; i++ {
		updated, cmd = m.Update(cmd())
		m = updated.(Model)
	}
	if !strings.Contains(m.View(), "Done") || !strings.Contains(m.View(), "phone.txt") {
		t.Fatalf("missing progress result: %s", m.View())
	}
	bar := m.progress
	bar.Width = min(30, m.width-8)
	if strings.Contains(m.View(), bar.ViewAs(1)) {
		t.Fatal("completed file still displays progress")
	}
	data, err := os.ReadFile(filepath.Join(folder, "phone.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatal("file not saved")
	}
	// Leave a multipart request open while the terminal asks for confirmation.
	reader, pipe := io.Pipe()
	stream := multipart.NewWriter(pipe)
	pending, err := http.NewRequest("POST", uploadURL, reader)
	if err != nil {
		t.Fatal(err)
	}
	pending.Header.Set("Content-Type", stream.FormDataContentType())
	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		response, err := client.Do(pending)
		if err == nil {
			response.Body.Close()
		}
	}()
	if part, err := stream.CreateFormFile("file", "cancel.txt"); err != nil {
		t.Fatal(err)
	} else if _, err := io.WriteString(part, "unfinished"); err != nil {
		t.Fatal(err)
	}
	updated, cmd = m.Update(cmd())
	m = updated.(Model)
	if !strings.Contains(m.View(), "phone.txt") || !strings.Contains(m.View(), "cancel.txt") || !strings.Contains(m.View(), bar.ViewAs(0)) {
		t.Fatal("new upload did not retain completed file and show active progress")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if !m.receive.confirm {
		t.Fatal("missing cancel confirmation")
	}
	m = key(m, runes("n"))
	if m.receive.confirm {
		t.Fatal("cancel prompt did not close")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	m = key(m, runes("y"))
	pipe.Close()
	select {
	case <-requestDone:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not stop")
	}
	files, err := os.ReadDir(folder)
	if err != nil || len(files) != 1 {
		t.Fatalf("cancelled file was retained: %v %v", files, err)
	}
	m = key(m, runes("h"))
	if len(m.history.entries) != 2 || m.history.entries[0].Direction != history.Received || m.history.entries[0].Status != history.Cancelled {
		t.Fatalf("history: %+v", m.history.entries)
	}
}

func TestSendMultipleUsesZIP(t *testing.T) {
	m := newFilesModel()
	folder := t.TempDir()
	for _, name := range []string{"a.jpg", "b.jpg"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	m.history.store = history.Open(filepath.Join(t.TempDir(), "history.json"))
	m.load(folder)
	m = key(m, runes("a"))
	updated, cmd := m.Update(runes("s"))
	m = updated.(Model)
	if !m.starting || cmd == nil || len(m.selected) != 2 || !strings.Contains(m.View(), "Preparing transfer") {
		t.Fatal("multi-selection did not start sending directly")
	}
	if os.Getenv("SHARECLI_LIVE_TEST") != "1" {
		return
	}
	started := cmd().(startedMsg)
	if started.err != nil {
		t.Fatal(started.err)
	}
	defer started.transfer.Close()
	updated, _ = m.Update(started)
	m = updated.(Model)
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(m.transfer.URL)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || response.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("expected one ZIP download, got %s: %v", response.Header.Get("Content-Type"), err)
	}
	archive, err := zip.NewReader(stdbytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.File) != 2 {
		t.Fatalf("expected two ZIP entries, got %d", len(archive.File))
	}
	for _, file := range archive.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(reader)
		reader.Close()
		if err != nil || string(content) != file.Name {
			t.Fatalf("wrong contents for %s", file.Name)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		entries, err := m.history.store.List()
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 1 && entries[0].Status == history.Done && len(entries[0].Items) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("missing combined transfer history")
		}
		time.Sleep(10 * time.Millisecond)
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = key(m, runes("h"))
	updated, cmd = m.Update(runes("r"))
	m = updated.(Model)
	if !m.starting || m.historyTab || cmd == nil {
		t.Fatal("history resend did not start ZIP transfer")
	}
	resend := cmd().(startedMsg)
	if resend.err != nil {
		t.Fatal(resend.err)
	}
	resend.transfer.Close()
}
