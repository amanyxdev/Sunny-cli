package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	for _, tc := range []struct {
		name, injected, module, want string
		hasInfo                      bool
	}{
		{"linker wins", "v0.4.1", "v0.3.0", "v0.4.1", true},
		{"unprefixed tag", "0.4.1", "v0.3.0", "v0.4.1", true},
		{"dirty checkout", "v0.4.1-3-gabc123-dirty", "v0.4.0", "v0.4.1-3-gabc123-dirty", true},
		{"commit hash", "abc123", "v0.4.0", "abc123", true},
		{"explicit dev", "dev", "v0.4.1", "dev", true},
		{"module version", "", "v0.4.1", "v0.4.1", true},
		{"unprefixed module", "", "0.4.1", "v0.4.1", true},
		{"prerelease", "", "v0.4.1-rc.1", "v0.4.1-rc.1", true},
		{"dirty module metadata", "", "v0.4.1+dirty", "v0.4.1+dirty", true},
		{"pseudo-version", "", "v0.0.0-20261228000000-abcdef123456", "v0.0.0-20261228000000-abcdef123456", true},
		{"local build", "", "(devel)", "dev", true},
		{"invalid module", "", "unknown", "dev", true},
		{"empty module", "", "", "dev", true},
		{"no build info", "", "", "dev", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveVersion(tc.injected, func() (*debug.BuildInfo, bool) {
				if tc.injected != "" {
					t.Fatal("read module version despite linker override")
				}
				if !tc.hasInfo {
					return nil, false
				}
				return &debug.BuildInfo{Main: debug.Module{Version: tc.module}}, true
			})
			if got != tc.want {
				t.Fatalf("version = %q, want %q", got, tc.want)
			}
		})
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func mockClient(responses map[string]string) *http.Client {
	return &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		body, ok := responses[req.URL.String()]
		status := http.StatusOK
		if !ok {
			status = http.StatusNotFound
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
}

func TestCheckVersions(t *testing.T) {
	const endpoint = "https://example.test/latest"
	for _, tc := range []struct {
		tag       string
		available bool
		wantError bool
	}{
		{"v0.10.0", true, false},
		{"v0.3.0", false, false},
		{"v0.2.9", false, false},
		{"v0.4.0-rc.1", false, true},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			client := mockClient(map[string]string{endpoint: fmt.Sprintf(`{"tag_name":%q}`, tc.tag)})
			release, err := check(context.Background(), client, endpoint, "v0.3.0")
			if (err != nil) != tc.wantError || (release != nil) != tc.available {
				t.Fatalf("release=%v err=%v", release, err)
			}
		})
	}
}

func TestInstallPreservesBinaryOnVerificationFailure(t *testing.T) {
	const url = "https://example.test/sunny-linux-amd64"
	path := filepath.Join(t.TempDir(), "sunny")
	if err := os.WriteFile(path, []byte("old binary"), 0755); err != nil {
		t.Fatal(err)
	}
	checksum := fmt.Sprintf("%x  sunny-linux-amd64\n", sha256.Sum256([]byte("new binary")))
	client := mockClient(map[string]string{url: "corrupt binary", url + ".sha256": checksum})
	if err := install(context.Background(), client, url, path); err == nil {
		t.Fatal("corrupt binary accepted")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "old binary" {
		t.Fatalf("existing binary changed: %q, %v", data, err)
	}
	client = mockClient(map[string]string{url: "new binary", url + ".sha256": checksum})
	if err := install(context.Background(), client, url, path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "new binary" {
		t.Fatalf("binary was not updated: %q, %v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0755 {
		t.Fatalf("executable permissions not preserved: %v", err)
	}
}
