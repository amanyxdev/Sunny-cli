package server

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sunny/internal/history"
	"testing"
	"time"
)

// Exercise the real handler without requiring a listening socket.
func testHandler(t *testing.T, path string, total int64) (*Transfer, http.Handler) {
	t.Helper()
	items, _, err := prepare([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	transfer := &Transfer{status: Snapshot{State: Waiting, Total: total}, http: &http.Server{}, timer: time.NewTimer(time.Minute)}
	t.Cleanup(func() { transfer.timer.Stop() })
	return transfer, transfer.handler(items, "/token", total)
}

func request(h http.Handler, method, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	h.ServeHTTP(response, httptest.NewRequest(method, path, nil))
	return response
}

func TestSingleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.txt")
	contents := []byte("hello phone")
	if err := os.WriteFile(path, contents, 0600); err != nil {
		t.Fatal(err)
	}
	transfer, handler := testHandler(t, path, int64(len(contents)))
	if got := request(handler, "GET", "/wrong"); got.Code != 404 {
		t.Fatalf("wrong token: %d", got.Code)
	}
	if got := request(handler, "HEAD", "/token"); got.Code != 200 || got.Body.Len() != 0 {
		t.Fatal("invalid HEAD response")
	}
	if transfer.Snapshot().State != Waiting {
		t.Fatal("HEAD consumed token")
	}
	got := request(handler, "GET", "/token")
	if got.Code != 200 || !bytes.Equal(got.Body.Bytes(), contents) {
		t.Fatalf("bad download: %d %q", got.Code, got.Body.String())
	}
	if status := transfer.Snapshot(); status.State != Done || status.Bytes != int64(len(contents)) {
		t.Fatalf("bad final state: %+v", status)
	}
	if got := request(handler, "GET", "/token"); got.Code != 409 {
		t.Fatalf("second download accepted: %d", got.Code)
	}
}

func TestFolderArchive(t *testing.T) {
	root := filepath.Join(t.TempDir(), "photos")
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	contents := []byte("image data")
	if err := os.WriteFile(filepath.Join(root, "photo.jpg"), contents, 0600); err != nil {
		t.Fatal(err)
	}
	transfer, handler := testHandler(t, root, int64(len(contents)))
	response := request(handler, "GET", "/token")
	data := response.Body.Bytes()
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	foundFile, foundEmpty := false, false
	for _, file := range archive.File {
		switch file.Name {
		case "photos/empty/":
			foundEmpty = true
		case "photos/photo.jpg":
			reader, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			actual, err := io.ReadAll(reader)
			reader.Close()
			if err != nil || !bytes.Equal(actual, contents) {
				t.Fatalf("bad archived contents: %q, %v", actual, err)
			}
			foundFile = true
		}
	}
	if !foundFile || !foundEmpty {
		t.Fatal("archive missing expected entries")
	}
	if transfer.Snapshot().State != Done {
		t.Fatal("transfer not done")
	}
}

func TestMultipleItems(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first", "report.txt")
	second := filepath.Join(root, "second", "report.txt")
	folder := filepath.Join(root, "photos")
	for _, dir := range []string{filepath.Dir(first), filepath.Dir(second), filepath.Join(folder, "empty")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, contents := range map[string]string{first: "one", second: "two", filepath.Join(folder, "photo.jpg"): "three"} {
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	items, total, err := prepare([]string{first, second, folder})
	if err != nil {
		t.Fatal(err)
	}
	if total != 11 {
		t.Fatalf("unexpected selection size %d", total)
	}
	transfer := &Transfer{status: Snapshot{State: Waiting, Total: total}, http: &http.Server{}, timer: time.NewTimer(time.Minute)}
	defer transfer.timer.Stop()
	response := request(transfer.handler(items, "/token", total), "GET", "/token")
	archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{"report.txt": "one", "report.txt (2)": "two", "photos/photo.jpg": "three", "photos/empty/": ""}
	for _, file := range archive.File {
		want, ok := expected[file.Name]
		if !ok {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(reader)
		reader.Close()
		if err != nil || string(content) != want {
			t.Fatalf("bad entry %s: %q, %v", file.Name, content, err)
		}
		delete(expected, file.Name)
	}
	if len(expected) != 0 {
		t.Fatalf("missing entries: %v", expected)
	}
	if transfer.Snapshot().State != Done {
		t.Fatal("transfer not done")
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepare([]string{first, second}); err == nil {
		t.Fatal("deleted selection accepted")
	}
}

// A gated writer makes the first GET remain active while another request
// arrives, just as a slow phone connection would.
type gatedWriter struct {
	*httptest.ResponseRecorder
	entered chan struct{}
	resume  chan struct{}
	failure error
}

func (w *gatedWriter) Write(p []byte) (int, error) {
	close(w.entered)
	<-w.resume
	if w.failure != nil {
		return 0, w.failure
	}
	return w.ResponseRecorder.Write(p)
}

func TestHistoryAndOneActiveRequest(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		cancel bool
		fail   bool
		want   history.Status
	}{
		{"completed", false, false, history.Done},
		{"disconnected", false, true, history.Failed},
		{"cancelled", true, true, history.Cancelled},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "photo.jpg")
			if err := os.WriteFile(file, []byte("photo"), 0600); err != nil {
				t.Fatal(err)
			}
			transfer, handler := testHandler(t, file, 5)
			transfer.history = history.Open(filepath.Join(t.TempDir(), "history.json"))
			writer := &gatedWriter{ResponseRecorder: httptest.NewRecorder(), entered: make(chan struct{}), resume: make(chan struct{})}
			if scenario.fail {
				writer.failure = io.ErrClosedPipe
			}
			r := httptest.NewRequest("GET", "/token", nil)
			r.RemoteAddr = "192.168.1.51:54321"
			r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone) Version/17.0 Mobile Safari/604.1")
			result := make(chan any, 1)
			go func() {
				defer func() { result <- recover() }()
				handler.ServeHTTP(writer, r)
			}()
			select {
			case <-writer.entered:
			case <-time.After(3 * time.Second):
				t.Fatal("first transfer did not reach body writer")
			}
			entries, err := transfer.history.List()
			if err != nil || len(entries) != 1 || entries[0].Status != history.Sending {
				close(writer.resume)
				t.Fatalf("history did not start: %+v %v", entries, err)
			}
			id := entries[0].ID
			if got := request(handler, "GET", "/token"); got.Code != 409 {
				close(writer.resume)
				t.Fatalf("concurrent GET: %d", got.Code)
			}
			if scenario.cancel {
				transfer.Close()
			}
			close(writer.resume)
			select {
			case recovered := <-result:
				if scenario.fail && recovered != http.ErrAbortHandler {
					t.Fatalf("partial response should abort: %v", recovered)
				}
				if !scenario.fail && recovered != nil {
					t.Fatalf("unexpected panic: %v", recovered)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("transfer did not finish")
			}
			entries, err = transfer.history.List()
			if err != nil || len(entries) != 1 {
				t.Fatalf("history count: %+v %v", entries, err)
			}
			entry := entries[0]
			if entry.ID != id || entry.Status != scenario.want || entry.DeviceType != "iPhone" || entry.Browser != "Safari" || entry.IP != "192.168.1.51" || entry.TotalSize != 5 || entry.Duration <= 0 || entry.Items[0].Path != file {
				t.Fatalf("incorrect terminal history: %+v", entry)
			}
			if !transfer.Snapshot().Finished() {
				t.Fatal("missing terminal state")
			}
			if got := request(handler, "GET", "/token"); got.Code != 409 {
				t.Fatalf("finished link reused: %d", got.Code)
			}
		})
	}
}
