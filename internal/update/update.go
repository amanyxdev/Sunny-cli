// Package update checks Sunny's stable GitHub releases and installs verified binaries.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Version is injected by the linker or resolved from the module at startup.
var Version = ""

const repository = "https://github.com/amanyxdev/Sunny-cli"
const latestAPI = "https://api.github.com/repos/amanyxdev/Sunny-cli/releases/latest"
const maxBinarySize = 100 << 20

var stableVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var moduleVersion = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

func init() {
	Version = resolveVersion(Version, debug.ReadBuildInfo)
}

func resolveVersion(injected string, readBuildInfo func() (*debug.BuildInfo, bool)) string {
	version := injected
	if version == "" {
		info, ok := readBuildInfo()
		if !ok || info == nil || !moduleVersion.MatchString(info.Main.Version) {
			return "dev"
		}
		version = info.Main.Version
	}
	// GoReleaser and version strings may omit the prefix on clean tags.
	if stableVersion.MatchString("v" + version) {
		return "v" + version
	}
	return version
}

// IsRelease reports whether the running binary has a stable release version.
func IsRelease() bool { return stableVersion.MatchString(Version) }

type Release struct {
	Version string
}

func newer(candidate, current string) bool {
	a, b := stableVersion.FindStringSubmatch(candidate), stableVersion.FindStringSubmatch(current)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		av, ae := strconv.ParseUint(a[i], 10, 64)
		bv, be := strconv.ParseUint(b[i], 10, 64)
		if ae != nil || be != nil {
			return false
		}
		if av != bv {
			return av > bv
		}
	}
	return false
}

// Check returns nil when the installed version is current.
func Check(ctx context.Context) (*Release, error) {
	if !IsRelease() {
		return nil, fmt.Errorf("updates require a versioned Sunny release")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	return check(ctx, client, latestAPI, Version)
}

func check(ctx context.Context, client *http.Client, endpoint, current string) (*Release, error) {
	body, err := fetch(ctx, client, endpoint)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var response struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&response); err != nil {
		return nil, fmt.Errorf("read release: %w", err)
	}
	if response.Draft || response.Prerelease || !stableVersion.MatchString(response.Tag) {
		return nil, fmt.Errorf("latest release is not a stable version")
	}
	if !newer(response.Tag, current) {
		return nil, nil
	}
	return &Release{Version: response.Tag}, nil
}

func fetch(ctx context.Context, client *http.Client, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Sunny-updater/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("release download returned HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

// Install downloads the release for this OS and architecture and atomically replaces Sunny.
func Install(ctx context.Context, release Release) error {
	if !newer(release.Version, Version) {
		return fmt.Errorf("invalid update version %q", release.Version)
	}
	if (runtime.GOOS != "linux" && runtime.GOOS != "darwin") || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		return fmt.Errorf("no release available for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	asset := "sunny-" + runtime.GOOS + "-" + runtime.GOARCH
	url := repository + "/releases/download/" + release.Version + "/" + asset
	client := &http.Client{Timeout: 2 * time.Minute}
	return install(ctx, client, url, executable)
}

func install(ctx context.Context, client *http.Client, url, executable string) error {
	info, err := os.Stat(executable)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("Sunny executable is not a regular file")
	}
	checksumBody, err := fetch(ctx, client, url+".sha256")
	if err != nil {
		return err
	}
	checksum, err := io.ReadAll(io.LimitReader(checksumBody, 1024))
	checksumBody.Close()
	if err != nil {
		return err
	}
	fields := strings.Fields(string(checksum))
	if len(fields) == 0 {
		return fmt.Errorf("missing release checksum")
	}
	expected, err := hex.DecodeString(fields[0])
	if err != nil || len(expected) != sha256.Size {
		return fmt.Errorf("invalid release checksum")
	}
	body, err := fetch(ctx, client, url)
	if err != nil {
		return err
	}
	defer body.Close()
	file, err := os.CreateTemp(filepath.Dir(executable), ".sunny-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(body, maxBinarySize+1))
	if err != nil {
		return err
	}
	if n == 0 || n > maxBinarySize || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), fields[0]) {
		return fmt.Errorf("release binary failed checksum or size verification")
	}
	if err := file.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), executable)
}
