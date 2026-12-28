package preview

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDashboardConfig(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sunny", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		json              string
		screen            string
		icons, animations bool
	}{
		{`{"preview_width":50}`, "dashboard", true, true},
		{`{"start_screen":"files","icons":false,"animations":false}`, "files", false, false},
	} {
		if err := os.WriteFile(path, []byte(tc.json), 0600); err != nil {
			t.Fatal(err)
		}
		config, err := ReadConfig()
		if err != nil || config.StartScreen != tc.screen || config.Icons != tc.icons || config.Animations != tc.animations {
			t.Fatalf("config = %+v, err = %v", config, err)
		}
	}
	if err := os.WriteFile(path, []byte(`{"start_screen":"invalid"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConfig(); err == nil {
		t.Fatal("invalid start screen was accepted")
	}
}
