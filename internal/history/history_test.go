package history

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestDetectAgent(t *testing.T) {
	cases := []struct{ agent, device, browser string }{
		{"Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36", "Android", "Chrome"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Version/17.0 Mobile Safari/604.1", "iPhone", "Safari"},
		{"Mozilla/5.0 (iPad; CPU OS 17_0) FxiOS/120 Mobile Safari/605.1", "iPad", "Firefox"},
		{"Mozilla/5.0 (iPhone) CriOS/120 Mobile Safari/605.1", "iPhone", "Chrome"},
		{"Mozilla/5.0 (Linux; Android 14) Chrome/120 EdgA/120", "Android", "Other"},
		{"curl/8.0", "Unknown", "Other"},
	}
	for _, c := range cases {
		device, browser := DetectAgent(c.agent)
		if device != c.device || browser != c.browser {
			t.Errorf("%q: got %s/%s, want %s/%s", c.agent, device, browser, c.device, c.browser)
		}
	}
	r := httptest.NewRequest("GET", "/token", nil)
	r.RemoteAddr = "[2001:db8::1]:2345"
	r.Header.Set("X-Forwarded-For", "192.0.2.200")
	if entry := NewEntry(r, nil, 0); entry.IP != "2001:db8::1" {
		t.Fatalf("wrong remote IP: %s", entry.IP)
	}
}

func TestStoreLifecycleAndLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sunny", "history.json")
	store := Open(path)
	if entries, err := store.List(); err != nil || len(entries) != 0 {
		t.Fatalf("empty store: %v %v", entries, err)
	}
	now := time.Now()
	if err := store.change(func([]Entry) []Entry {
		entries := make([]Entry, Limit)
		for i := range entries {
			entries[i] = Entry{ID: fmt.Sprint(i), Timestamp: now.Add(-time.Duration(i+1) * time.Minute), Status: Done}
		}
		return entries
	}); err != nil {
		t.Fatal(err)
	}
	entry := Entry{ID: "new", Timestamp: now, Status: Sending, Items: []Item{{Name: "example", Path: "/tmp/example"}}}
	if err := store.Save(entry); err != nil {
		t.Fatal(err)
	}
	entry.Status = Done
	entry.Duration = 1
	entry.AverageSpeed = 42
	if err := store.Save(entry); err != nil {
		t.Fatal(err)
	}
	reopened := Open(path)
	entries, err := reopened.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != Limit || entries[0].ID != "new" || entries[0].Status != Done || entries[0].AverageSpeed != 42 {
		t.Fatalf("invalid capped history: %d entries, first=%+v", len(entries), entries[0])
	}
	if err := reopened.Delete("new"); err != nil {
		t.Fatal(err)
	}
	entries, err = store.List()
	if err != nil || len(entries) != Limit-1 {
		t.Fatalf("delete: %d %v", len(entries), err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	entries, err = reopened.List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("clear: %d %v", len(entries), err)
	}
}

func TestDefaultHistoryPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	newPath := filepath.Join(home, ".local", "share", "sunny", "history.json")
	legacyPath := filepath.Join(home, ".local", "share", "sharecli", "history.json")

	store, err := Default()
	if err != nil || store.path != newPath {
		t.Fatalf("fresh install: got %v, %v", store, err)
	}
	if err := Open(legacyPath).Save(Entry{ID: "previous"}); err != nil {
		t.Fatal(err)
	}
	store, err = Default()
	if err != nil || store.path != legacyPath {
		t.Fatalf("existing install: got %v, %v", store, err)
	}
	if err := Open(newPath).Save(Entry{ID: "current"}); err != nil {
		t.Fatal(err)
	}
	store, err = Default()
	if err != nil || store.path != newPath {
		t.Fatalf("both histories exist: got %v, %v", store, err)
	}
}
