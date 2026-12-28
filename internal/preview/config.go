package preview

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	Mode        string `json:"preview"`
	Width       int    `json:"preview_width"`
	MaxImageMB  int64  `json:"preview_max_image_mb"`
	StartScreen string `json:"start_screen"`
	Icons       bool   `json:"icons"`
	Animations  bool   `json:"animations"`
}

func Defaults() Config {
	return Config{
		Mode: "auto", Width: 40, MaxImageMB: 25,
		StartScreen: "dashboard", Icons: true, Animations: true,
	}
}
func ReadConfig() (Config, error) {
	c := Defaults()
	root, err := os.UserConfigDir()
	if err != nil {
		return c, err
	}
	path := filepath.Join(root, "sunny", "config.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, c.Validate()
}
func (c Config) Validate() error {
	if c.StartScreen != "dashboard" && c.StartScreen != "files" {
		return fmt.Errorf("invalid start_screen %q (expected dashboard or files)", c.StartScreen)
	}
	switch c.Mode {
	case "auto", "kitty", "iterm", "sixel", "halfblock", "off":
	default:
		return fmt.Errorf("invalid preview mode %q", c.Mode)
	}
	if c.Width < 20 || c.Width > 80 {
		return fmt.Errorf("preview_width must be between 20 and 80")
	}
	if c.MaxImageMB < 1 || c.MaxImageMB > 25 {
		return fmt.Errorf("preview_max_image_mb must be between 1 and 25")
	}
	return nil
}
