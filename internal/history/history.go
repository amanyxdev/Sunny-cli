// Package history stores metadata for accepted transfers.
package history

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const Limit = 200

type Status string

const (
	Sending   Status = "sending"
	Done      Status = "done"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
)

type Direction string

const (
	Sent     Direction = "sent"
	Received Direction = "received"
)

type Item struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type Entry struct {
	Direction    Direction `json:"direction"`
	SaveFolder   string    `json:"save_folder,omitempty"`
	ID           string    `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	DeviceType   string    `json:"device_type"`
	Browser      string    `json:"browser"`
	IP           string    `json:"ip"`
	Items        []Item    `json:"items"`
	TotalSize    int64     `json:"total_size"`
	Duration     float64   `json:"duration_seconds"`
	AverageSpeed float64   `json:"average_speed_bytes_per_second"`
	Status       Status    `json:"status"`
	Error        string    `json:"error,omitempty"`
}

func NewEntry(r *http.Request, items []Item, total int64) Entry {
	device, browser := DetectAgent(r.UserAgent())
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	return Entry{Direction: Sent, ID: rand.Text(), Timestamp: time.Now(), DeviceType: device,
		Browser: browser, IP: ip, Items: items, TotalSize: total, Status: Sending}
}

// DetectAgent uses recognizable mobile UA markers, with browser-specific
// identifiers checked before the Safari and Chrome compatibility tokens.
func DetectAgent(agent string) (device, browser string) {
	ua := strings.ToLower(agent)
	device = "Unknown"
	switch {
	case strings.Contains(ua, "ipad"):
		device = "iPad"
	case strings.Contains(ua, "iphone"):
		device = "iPhone"
	case strings.Contains(ua, "android"):
		device = "Android"
	}
	browser = "Other"
	switch {
	case strings.Contains(ua, "firefox"), strings.Contains(ua, "fxios"):
		browser = "Firefox"
	case strings.Contains(ua, "edg"), strings.Contains(ua, "opr/"), strings.Contains(ua, "opios"), strings.Contains(ua, "samsungbrowser"):
		browser = "Other"
	case strings.Contains(ua, "chrome"), strings.Contains(ua, "crios"):
		browser = "Chrome"
	case strings.Contains(ua, "safari"):
		browser = "Safari"
	}
	return
}

type Store struct {
	path string
	mu   sync.Mutex
}

func Default() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(home, ".local", "share", "sunny", "history.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		legacyPath := filepath.Join(home, ".local", "share", "sharecli", "history.json")
		if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
			return Open(legacyPath), nil
		}
	}
	return Open(path), nil
}

func Open(path string) *Store { return &Store{path: path} }

// List reads the latest complete JSON snapshot, newest first.
func (s *Store) List() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

func (s *Store) read() ([]Entry, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err = json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("invalid history JSON: %w", err)
	}
	for i := range entries {
		if entries[i].Direction == "" {
			entries[i].Direction = Sent
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Timestamp.After(entries[j].Timestamp) })
	if len(entries) > Limit {
		entries = entries[:Limit]
	}
	return entries, nil
}

func (s *Store) Save(entry Entry) error {
	if entry.Direction == "" {
		entry.Direction = Sent
	}
	return s.change(func(entries []Entry) []Entry {
		for i := range entries {
			if entries[i].ID == entry.ID {
				entries[i] = entry
				return entries
			}
		}
		return append(entries, entry)
	})
}

func (s *Store) Delete(id string) error {
	return s.change(func(entries []Entry) []Entry {
		for i := range entries {
			if entries[i].ID == id {
				return append(entries[:i], entries[i+1:]...)
			}
		}
		return entries
	})
}

func (s *Store) Clear() error {
	return s.change(func([]Entry) []Entry { return []Entry{} })
}

// A process-local mutex and a file lock serialize read-modify-write operations
// even if two Sunny instances have the same history open.
func (s *Store) change(update func([]Entry) []Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	entries, err := s.read()
	if err != nil {
		return err
	}
	entries = update(entries)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Timestamp.After(entries[j].Timestamp) })
	if len(entries) > Limit {
		entries = entries[:Limit]
	}
	// A temporary file in the same directory permits an atomic rename. The
	// old history remains readable if serialization or writing fails.
	temp, err := os.CreateTemp(dir, ".history-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	encoder := json.NewEncoder(temp)
	encoder.SetIndent("", "  ")
	if err = encoder.Encode(entries); err != nil {
		return err
	}
	if err = temp.Sync(); err != nil {
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), s.path)
}
