package main

import (
	"testing"

	"sunny/internal/preview"
)

func TestStartupOptions(t *testing.T) {
	for _, tc := range []struct {
		name         string
		configScreen string
		args         []string
		wantScreen   string
		wantMode     string
	}{
		{"default", "dashboard", nil, "dashboard", "auto"},
		{"configured files", "files", nil, "files", "auto"},
		{"files flag", "dashboard", []string{"--files"}, "files", "auto"},
		{"files subcommand", "dashboard", []string{"files", "--no-preview"}, "files", "off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := preview.Defaults()
			config.StartScreen = tc.configScreen
			got, _, err := parseStartupOptions(config, tc.args)
			if err != nil || got.StartScreen != tc.wantScreen || got.Mode != tc.wantMode {
				t.Fatalf("config = %+v, err = %v", got, err)
			}
		})
	}
}
