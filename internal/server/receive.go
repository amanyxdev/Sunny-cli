package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"sunny/internal/history"
)

const DefaultMaxFileSize int64 = 4 * 1024 * 1024 * 1024
const Receiving State = "Receiving..."

type ReceiveOptions struct {
	MaxFileSize int64
	IdleTimeout time.Duration
	PairingTTL  time.Duration
	Page        http.Handler
	History     *history.Store
}

type UploadEvent struct {
	ID, Name, Path string
	State          State
	Bytes, Total   int64 // Total is -1 if the client did not declare a size.
	Speed          float64
	Started        time.Time
	Error          string
	HistoryError   string
}

type Receiver struct {
	Folder         string
	origin         string
	pairing        string
	pairingExpires time.Time
	paired         map[string]struct{}
	Events         <-chan UploadEvent
	events         chan UploadEvent
	done           chan struct{}
	stopping       chan struct{}
	http           *http.Server
	options        ReceiveOptions
	mu             sync.Mutex
	lastActivity   time.Time
	timer          *time.Timer
	closed         bool
	active         sync.WaitGroup
	uploads        atomic.Int64
}

func StartReceive(folder string, ip net.IP, options ReceiveOptions) (*Receiver, error) {
	if options.MaxFileSize == 0 {
		options.MaxFileSize = DefaultMaxFileSize
	}
	if options.MaxFileSize < 0 || options.MaxFileSize > (1<<63-1)-(1<<20) {
		return nil, fmt.Errorf("invalid maximum file size")
	}
	if options.PairingTTL <= 0 {
		options.PairingTTL = time.Minute
	}
	if options.IdleTimeout <= 0 {
		options.IdleTimeout = 10 * time.Minute
	}
	folder, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(folder, 0700); err != nil {
		return nil, fmt.Errorf("cannot create save folder: %w", err)
	}
	probe, err := os.CreateTemp(folder, ".sharecli-check-*.part")
	if err != nil {
		return nil, fmt.Errorf("save folder is not writable: %w", err)
	}
	probe.Close()
	if err := os.Remove(probe.Name()); err != nil {
		return nil, fmt.Errorf("cannot clean up save folder: %w", err)
	}
	if ip.To4() == nil || ip.IsUnspecified() {
		return nil, fmt.Errorf("a LAN IPv4 address is required")
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		return nil, fmt.Errorf("cannot start receive server: %w", err)
	}
	events := make(chan UploadEvent, 128)
	t := &Receiver{origin: "http://" + listener.Addr().String(), Folder: folder, paired: make(map[string]struct{}), Events: events, events: events, done: make(chan struct{}), stopping: make(chan struct{}), options: options, lastActivity: time.Now()}
	t.http = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: t.handler()}
	t.mu.Lock()
	t.rotatePairingLocked(time.Now())
	t.timer = time.AfterFunc(options.IdleTimeout, t.expire)
	t.mu.Unlock()
	go func() {
		if err := t.http.Serve(listener); err != nil && err != http.ErrServerClosed {
			t.Close()
		}
	}()
	return t, nil
}

// Pairing returns the current short-lived scan URL. Rotating it never
// invalidates the separate upload URLs already issued to connected phones.
func (t *Receiver) Pairing() (string, time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return "", time.Time{}
	}
	now := time.Now()
	if !now.Before(t.pairingExpires) {
		t.rotatePairingLocked(now)
	}
	return t.origin + t.pairing, t.pairingExpires
}

func (t *Receiver) rotatePairingLocked(now time.Time) {
	t.pairing = "/" + rand.Text()
	t.pairingExpires = now.Add(t.options.PairingTTL)
}

func (t *Receiver) Active() bool { return t.uploads.Load() > 0 }

func (t *Receiver) touch() {
	t.mu.Lock()
	t.lastActivity = time.Now()
	t.mu.Unlock()
}

func (t *Receiver) expire() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	remaining := t.options.IdleTimeout - time.Since(t.lastActivity)
	if remaining > 0 {
		t.timer.Reset(remaining)
		t.mu.Unlock()
		return
	}
	t.stopLocked()
}

// Close interrupts requests and waits for their temporary files to be removed.
func (t *Receiver) Close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		<-t.done
		return
	}
	t.stopLocked()
}

func (t *Receiver) stopLocked() {
	t.closed = true
	close(t.stopping)
	t.timer.Stop()
	t.mu.Unlock()
	// Cancel request contexts before waiting for handlers.
	t.http.Close()
	t.active.Wait()
	close(t.events)
	close(t.done)
}

func (t *Receiver) emit(event UploadEvent, important bool) {
	if important {
		// The UI continuously consumes events. Do not stall cleanup on shutdown.
		select {
		case t.events <- event:
		case <-t.stopping:
		}
	} else {
		select {
		case t.events <- event:
		default:
		}
	}
}

func (t *Receiver) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		t.mu.Lock()
		if t.closed {
			t.mu.Unlock()
			http.Error(w, "Session ended", http.StatusGone)
			return
		}
		now := time.Now()
		if t.pairing != "" && !now.Before(t.pairingExpires) {
			t.rotatePairingLocked(now)
		}
		if r.URL.Path == t.pairing && t.pairing != "" {
			if r.Method != http.MethodGet {
				t.mu.Unlock()
				w.Header().Set("Allow", "GET")
				http.Error(w, "Open the QR link in a browser", http.StatusMethodNotAllowed)
				return
			}
			uploadRoute := "/" + rand.Text() + "/upload"
			t.paired[uploadRoute] = struct{}{}
			t.lastActivity = now
			t.rotatePairingLocked(now)
			t.mu.Unlock()
			http.Redirect(w, r, uploadRoute, http.StatusSeeOther)
			return
		}
		if _, ok := t.paired[r.URL.Path]; !ok {
			t.mu.Unlock()
			http.Error(w, "Link expired or invalid. Scan the current QR code.", http.StatusNotFound)
			return
		}
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			t.mu.Unlock()
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		t.lastActivity = time.Now()
		t.active.Add(1)
		if r.Method == http.MethodPost {
			t.uploads.Add(1)
			defer t.uploads.Add(-1)
		}
		t.mu.Unlock()
		defer t.active.Done()
		if r.Method == http.MethodGet {
			if t.options.Page != nil {
				t.options.Page.ServeHTTP(w, r)
			} else {
				http.Error(w, "Upload a multipart file with POST", http.StatusOK)
			}
			return
		}
		t.upload(w, r)
	})
}

func (t *Receiver) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, t.options.MaxFileSize+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "Expected multipart/form-data", 400)
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		http.Error(w, "Expected one file field", 400)
		return
	}
	name := sanitizeName(part.FileName())
	event := UploadEvent{ID: rand.Text(), Name: name, State: Receiving, Total: -1, Started: time.Now()}
	if size := r.Header.Get("X-File-Size"); size != "" {
		event.Total, err = strconv.ParseInt(size, 10, 64)
		if err != nil || event.Total < 0 {
			http.Error(w, "Invalid file size", 400)
			return
		}
	}
	t.emit(event, true)
	defer func() {
		event.Speed = float64(event.Bytes) / time.Since(event.Started).Seconds()
		if t.options.History != nil {
			if err := t.recordUpload(r, event); err != nil {
				event.HistoryError = "Could not save history: " + err.Error()
			}
		}
		t.emit(event, true)
	}()
	fail := func(code int, message string) {
		event.State, event.Error = Failed, message
		t.mu.Lock()
		if t.closed {
			event.State = Cancelled
		}
		t.mu.Unlock()
		http.Error(w, message, code)
	}
	if event.Total > t.options.MaxFileSize {
		fail(413, "File exceeds maximum allowed size")
		return
	}
	file, err := os.CreateTemp(t.Folder, ".sharecli-*.part")
	if err != nil {
		fail(500, "Cannot create temporary file")
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	buf := make([]byte, 64*1024)
	last := time.Now()
	for {
		n, readErr := part.Read(buf)
		if n > 0 {
			t.touch()
			if int64(n) > t.options.MaxFileSize-event.Bytes {
				fail(413, "File exceeds maximum allowed size")
				return
			}
			written, writeErr := file.Write(buf[:n])
			event.Bytes += int64(written)
			if writeErr != nil {
				fail(500, "Cannot write file: "+writeErr.Error())
				return
			}
			if time.Since(last) >= 100*time.Millisecond {
				event.Speed = float64(event.Bytes) / time.Since(event.Started).Seconds()
				t.emit(event, false)
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			fail(400, "Upload interrupted: "+readErr.Error())
			return
		}
	}
	if event.Total >= 0 && event.Total != event.Bytes {
		fail(400, "File size does not match")
		return
	}
	if _, err := reader.NextPart(); err != io.EOF {
		fail(400, "Expected exactly one complete file")
		return
	}
	if err := r.Context().Err(); err != nil {
		fail(400, "Upload interrupted")
		return
	}
	if err := file.Close(); err != nil {
		fail(500, "Cannot finish file")
		return
	}
	t.mu.Lock()
	if t.closed {
		err = context.Canceled
	} else {
		event.Path, err = publishFile(file.Name(), t.Folder, name)
	}
	t.mu.Unlock()
	if err != nil {
		event.Path = ""
		fail(500, "Cannot save file: "+err.Error())
		return
	}
	event.Name = filepath.Base(event.Path)
	event.Total = event.Bytes
	event.State = Done
	t.touch()
	w.WriteHeader(http.StatusCreated)
	fmt.Fprint(w, event.Name)
}

func sanitizeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == "/" {
		name = "file"
	}
	// Reserve room for collision suffixes, and keep UTF-8 code points intact.
	ext := filepath.Ext(name)
	if len(ext) > 32 || ext == name {
		ext = ""
	}
	stem := strings.TrimSuffix(name, ext)
	for len(stem)+len(ext) > 200 {
		_, n := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-n]
	}
	return stem + ext
}

func publishFile(temp, folder, name string) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 0; ; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		path := filepath.Join(folder, candidate)
		err := renameExclusive(temp, path)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return path, err
	}
}

func (t *Receiver) recordUpload(request *http.Request, event UploadEvent) error {
	entry := history.NewEntry(request, []history.Item{{Name: event.Name, Path: event.Path}}, event.Bytes)
	entry.ID, entry.Timestamp = event.ID, event.Started
	entry.Direction, entry.SaveFolder = history.Received, t.Folder
	entry.Duration = time.Since(event.Started).Seconds()
	entry.AverageSpeed = event.Speed
	switch event.State {
	case Done:
		entry.Status = history.Done
	case Cancelled:
		entry.Status = history.Cancelled
	default:
		entry.Status = history.Failed
	}
	return t.options.History.Save(entry)
}
