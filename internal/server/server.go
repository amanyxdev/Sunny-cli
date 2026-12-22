// Package server manages a single-use HTTP download.
package server

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"sunny/internal/history"
)

type State string

const (
	Waiting   State = "Waiting for phone..."
	Sending   State = "Sending"
	Done      State = "Done"
	Failed    State = "Error"
	Cancelled State = "Cancelled"
)

type Snapshot struct {
	State        State
	Bytes, Total int64
	Speed        float64
	Error        string
	HistoryError string
}

type Transfer struct {
	URL     string
	mu      sync.Mutex
	status  Snapshot
	started time.Time
	http    *http.Server
	timer   *time.Timer
	closed  bool
	history *history.Store
	entry   *history.Entry
}

// source describes one validated top-level item in a transfer.
type source struct {
	path string
	name string
	info os.FileInfo
	size int64
}

// Measure counts readable regular-file bytes. Directories and special files
// contribute no bytes; symbolic links are never followed.
func Measure(path string) (int64, error) {
	item, err := inspect(path)
	return item.size, err
}

func inspect(path string) (source, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return source{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return source{}, err
	}
	item := source{path: path, name: filepath.Base(path), info: info}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return item, fmt.Errorf("select a regular file or folder")
	}
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		if !i.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		f.Close()
		item.size += i.Size()
		return nil
	})
	return item, err
}

func prepare(paths []string) ([]source, int64, error) {
	if len(paths) == 0 {
		return nil, 0, fmt.Errorf("select at least one item")
	}
	items := make([]source, 0, len(paths))
	usedNames := make(map[string]bool)
	var total int64
	for _, path := range paths {
		item, err := inspect(path)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot read %q: %w", filepath.Base(path), err)
		}
		// Paths from different directories can have identical basenames.
		original := item.name
		for suffix := 2; usedNames[item.name]; suffix++ {
			item.name = fmt.Sprintf("%s (%d)", original, suffix)
		}
		usedNames[item.name] = true
		items = append(items, item)
		total += item.size
	}
	return items, total, nil
}

// Start preserves the single-item entry point.
func Start(path string, ip net.IP) (*Transfer, error) {
	return StartMany([]string{path}, ip)
}

// StartMany validates every item before opening a fresh random port.
func StartMany(paths []string, ip net.IP) (*Transfer, error) {
	return StartWithHistory(paths, ip, nil)
}

// StartWithHistory records only accepted GET requests in the optional store.
func StartWithHistory(paths []string, ip net.IP, store *history.Store) (*Transfer, error) {
	items, total, err := prepare(paths)
	if err != nil {
		return nil, err
	}
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return nil, err
	}
	route := "/" + base64.RawURLEncoding.EncodeToString(token)
	listener, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		return nil, fmt.Errorf("cannot start HTTP server: %w", err)
	}
	t := &Transfer{URL: "http://" + listener.Addr().String() + route, status: Snapshot{State: Waiting, Total: total}, history: store}
	t.http = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: t.handler(items, route, total)}
	t.timer = time.AfterFunc(5*time.Minute, func() { t.stop(Failed, "Transfer expired after 5 minutes") })
	go func() {
		if err := t.http.Serve(listener); err != nil && err != http.ErrServerClosed {
			t.stop(Failed, err.Error())
		}
	}()
	return t, nil
}

func (t *Transfer) handler(items []source, route string, total int64) http.Handler {
	zipped := len(items) > 1 || items[0].info.IsDir()
	name := items[0].name
	if len(items) > 1 {
		name = "sunny-selection"
	}
	if zipped {
		name += ".zip"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != route {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if zipped {
			w.Header().Set("Content-Type", "application/zip")
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", strconv.FormatInt(total, 10))
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			return
		}
		t.mu.Lock()
		if t.closed || t.status.State != Waiting {
			t.mu.Unlock()
			w.Header().Del("Content-Length")
			http.Error(w, "Transfer unavailable", http.StatusConflict)
			return
		}
		t.status.State = Sending
		t.status.Error = ""
		t.status.Bytes = 0
		t.status.Speed = 0
		t.started = time.Now()
		if t.history != nil {
			records := make([]history.Item, 0, len(items))
			for _, item := range items {
				records = append(records, history.Item{Name: filepath.Base(item.path), Path: item.path})
			}
			entry := history.NewEntry(r, records, total)
			t.entry = &entry
			t.saveHistoryLocked()
		}
		t.mu.Unlock()
		var err error
		if zipped {
			err = t.streamZip(w, items)
		} else {
			err = t.copyFile(w, items[0].path)
		}
		if err == nil && t.Snapshot().Bytes != total {
			err = fmt.Errorf("selection size changed during transfer")
		}
		if err == nil {
			err = http.NewResponseController(w).Flush()
		}
		if err == nil {
			err = r.Context().Err()
		}
		t.mu.Lock()
		if !t.closed {
			if err == nil {
				t.status.State = Done
				t.status.Bytes = total
			} else {
				t.status.State = Failed
				t.status.Error = "Download interrupted: " + err.Error()
			}
			t.closed = true
			t.timer.Stop()
			t.finishHistoryLocked()
		}
		t.mu.Unlock()
		// Shutdown allows the current response to finish, while the claimed
		// token rejects any further GET requests.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if t.http.Shutdown(ctx) != nil {
				t.http.Close()
			}
		}()
		if err != nil {
			// The browser must not mistake an incomplete ZIP for a full download.
			panic(http.ErrAbortHandler)
		}
	})
}

func (t *Transfer) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

func (s Snapshot) Finished() bool {
	return s.State == Done || s.State == Failed || s.State == Cancelled
}

func (t *Transfer) Close() { t.stop(Cancelled, "Transfer cancelled") }

func (t *Transfer) stop(state State, reason string) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	t.status.State = state
	t.status.Error = reason
	t.timer.Stop()
	t.finishHistoryLocked()
	t.mu.Unlock()
	t.http.Close()
}

// Both history writes happen under the transfer lock, so a cancelled request
// cannot overwrite its terminal status with a late completion.
func (t *Transfer) saveHistoryLocked() {
	if err := t.history.Save(*t.entry); err != nil {
		t.status.HistoryError = "Could not save history: " + err.Error()
	} else {
		t.status.HistoryError = ""
	}
}

func (t *Transfer) finishHistoryLocked() {
	if t.entry == nil {
		return
	}
	duration := time.Since(t.started).Seconds()
	t.entry.Duration = duration
	if duration > 0 {
		t.entry.AverageSpeed = float64(t.status.Bytes) / duration
	}
	switch t.status.State {
	case Done:
		t.entry.Status = history.Done
	case Failed:
		t.entry.Status = history.Failed
	case Cancelled:
		t.entry.Status = history.Cancelled
	}
	t.saveHistoryLocked()
}

type progressReader struct {
	reader   io.Reader
	transfer *Transfer
}

func (p progressReader) Read(b []byte) (int, error) {
	p.transfer.mu.Lock()
	closed := p.transfer.closed
	p.transfer.mu.Unlock()
	if closed {
		return 0, context.Canceled
	}
	n, err := p.reader.Read(b)
	p.transfer.mu.Lock()
	defer p.transfer.mu.Unlock()
	if p.transfer.closed {
		return 0, context.Canceled
	}
	p.transfer.status.Bytes += int64(n)
	p.transfer.status.Speed = float64(p.transfer.status.Bytes) / time.Since(p.transfer.started).Seconds()
	return n, err
}

func (t *Transfer) copyFile(w io.Writer, path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is no longer a regular file", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, progressReader{f, t})
	return err
}

func (t *Transfer) streamZip(w io.Writer, items []source) error {
	archive := zip.NewWriter(w)
	for _, item := range items {
		err := filepath.WalkDir(item.path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if path == item.path && info.IsDir() != item.info.IsDir() {
				return fmt.Errorf("%s changed type during transfer", item.name)
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				if path == item.path {
					return fmt.Errorf("%s is no longer readable", item.name)
				}
				return nil
			}
			relative, err := filepath.Rel(item.path, path)
			if err != nil {
				return err
			}
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = filepath.ToSlash(filepath.Join(item.name, relative))
			if info.IsDir() {
				header.Name += "/"
			} else {
				header.Method = zip.Deflate
			}
			entry, err := archive.CreateHeader(header)
			if err != nil || info.IsDir() {
				return err
			}
			return t.copyFile(entry, path)
		})
		if err != nil {
			return err
		}
	}
	return archive.Close()
}
