package server

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"sunny/internal/history"
)

func uploadRequest(t *testing.T, name, contents string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, contents); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/token/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone) Safari")
	return req
}

func TestReceiveHandler(t *testing.T) {
	folder := t.TempDir()
	store := history.Open(filepath.Join(t.TempDir(), "history.json"))
	receiver := &Receiver{paired: map[string]struct{}{"/token/upload": {}}, Folder: folder, events: make(chan UploadEvent, 128), stopping: make(chan struct{}), options: ReceiveOptions{MaxFileSize: 16, History: store}}
	handler := receiver.handler()
	wrong := httptest.NewRecorder()
	handler.ServeHTTP(wrong, httptest.NewRequest("POST", "/wrong/upload", nil))
	if wrong.Code != 404 {
		t.Fatal("accepted wrong token")
	}
	requests := []*http.Request{uploadRequest(t, "../same.txt", "first"), uploadRequest(t, "same.txt", "second")}
	var group sync.WaitGroup
	for _, req := range requests {
		group.Add(1)
		go func(req *http.Request) {
			defer group.Done()
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != 201 {
				t.Errorf("upload: %d %s", response.Code, response.Body)
			}
		}(req)
	}
	group.Wait()
	for _, name := range []string{"same.txt", "same (1).txt"} {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, contents string
		code           int
	}{
		{"empty.txt", "", 201},
		{"too-big.txt", strings.Repeat("x", 17), 413},
		{strings.Repeat("é", 150) + ".txt", "long", 201},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, uploadRequest(t, tc.name, tc.contents))
		if response.Code != tc.code {
			t.Fatalf("%s: %d %s", tc.name, response.Code, response.Body)
		}
	}
	// Truncate the multipart closing boundary to simulate a disconnected phone.
	req := uploadRequest(t, "interrupted.txt", "partial")
	body, _ := io.ReadAll(req.Body)
	req.Body = io.NopCloser(bytes.NewReader(body[:len(body)-20]))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != 400 {
		t.Fatalf("incomplete multipart accepted: %d", response.Code)
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("unexpected files: %v", files)
	}
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".part") || len(file.Name()) > 255 {
			t.Fatalf("invalid file: %s", file.Name())
		}
	}
	entries, err := store.List()
	if err != nil || len(entries) != 6 {
		t.Fatalf("history: %v %v", entries, err)
	}
	for _, entry := range entries {
		if entry.Direction != history.Received || entry.SaveFolder != folder || entry.DeviceType != "iPhone" || entry.Duration < 0 {
			t.Fatalf("invalid history: %+v", entry)
		}
	}
}

func TestReceiveUnwritableFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(folder, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := StartReceive(folder, []byte{127, 0, 0, 1}, ReceiveOptions{}); err == nil || !strings.Contains(err.Error(), "save folder") {
		t.Fatalf("expected friendly folder error, got %v", err)
	}
}

func TestReceivePermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	folder := t.TempDir()
	if err := os.Chmod(folder, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0700) })
	receiver, err := StartReceive(folder, []byte{127, 0, 0, 1}, ReceiveOptions{})
	if receiver != nil {
		receiver.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "save folder is not writable") {
		t.Fatalf("expected friendly permission error, got %v", err)
	}
}

func TestReceiveIdleAndCancel(t *testing.T) {
	// Real sockets are optional for restricted development sandboxes.
	if os.Getenv("SHARECLI_LIVE_TEST") != "1" {
		t.Skip("set SHARECLI_LIVE_TEST=1 to test local listeners")
	}
	receiver, err := StartReceive(t.TempDir(), []byte{127, 0, 0, 1}, ReceiveOptions{IdleTimeout: 30 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	select {
	case _, ok := <-receiver.Events:
		if ok {
			t.Fatal("unexpected event")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("idle receive server did not close")
	}
}

func TestPairingRotation(t *testing.T) {
	receiver := &Receiver{Folder: t.TempDir(), origin: "http://localhost", paired: make(map[string]struct{}), events: make(chan UploadEvent, 128), stopping: make(chan struct{}), options: ReceiveOptions{MaxFileSize: 16, PairingTTL: time.Minute}}
	first, _ := receiver.Pairing()
	firstPath := strings.TrimPrefix(first, receiver.origin)
	handler := receiver.handler()
	scan := request(handler, "GET", firstPath)
	if scan.Code != http.StatusSeeOther {
		t.Fatalf("scan: %d", scan.Code)
	}
	uploadPath := scan.Header().Get("Location")
	if !strings.HasSuffix(uploadPath, "/upload") {
		t.Fatalf("upload route: %s", uploadPath)
	}
	second, _ := receiver.Pairing()
	if first == second || request(handler, "GET", firstPath).Code != 404 {
		t.Fatal("scanned QR still valid")
	}
	// Simulate the unscanned code expiring, without a wall-clock sleep.
	receiver.mu.Lock()
	receiver.pairingExpires = time.Now().Add(-time.Second)
	receiver.mu.Unlock()
	third, _ := receiver.Pairing()
	if third == second || request(handler, "GET", strings.TrimPrefix(second, receiver.origin)).Code != 404 {
		t.Fatal("expired QR still valid")
	}
	for _, name := range []string{"first.txt", "second.txt"} {
		req := uploadRequest(t, name, "hello")
		req.URL.Path = uploadPath
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != 201 {
			t.Fatalf("existing phone upload failed: %d %s", response.Code, response.Body)
		}
	}
}
