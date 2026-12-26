package preview

import (
	"image"
	"strings"
)

// DetectEnvironment returns an empty mode when startup probing may help.
func DetectEnvironment(getenv func(string) string) string {
	term := strings.ToLower(getenv("TERM"))
	program := strings.ToLower(getenv("TERM_PROGRAM"))
	if getenv("TMUX") != "" || getenv("SSH_CONNECTION") != "" || getenv("SSH_CLIENT") != "" || getenv("SSH_TTY") != "" || strings.HasPrefix(term, "screen") || strings.HasPrefix(term, "tmux") {
		return "halfblock"
	}
	switch {
	case getenv("KITTY_WINDOW_ID") != "" || term == "xterm-kitty" || program == "kitty" || program == "wezterm" || program == "ghostty" || term == "xterm-ghostty":
		return "kitty"
	case program == "iterm.app" || program == "iterm2":
		return "iterm"
	case strings.Contains(term, "sixel") || strings.HasPrefix(term, "foot") || program == "foot":
		return "sixel"
	}
	return ""
}

func Detect(mode string, getenv func(string) string, query func() string) Backend {
	if mode == "auto" {
		mode = DetectEnvironment(getenv)
		if mode == "" && query != nil {
			mode = query()
		}
	}
	switch mode {
	case "kitty", "iterm", "sixel":
		return Protocol{Mode: mode}
	case "off":
		return Disabled{}
	default:
		ct := strings.ToLower(getenv("COLORTERM"))
		term := strings.ToLower(getenv("TERM"))
		return Halfblock{TrueColor: ct == "truecolor" || ct == "24bit", Color256: strings.Contains(term, "256color") || strings.Contains(term, "direct")}
	}
}

type Disabled struct{}

func (Disabled) Name() string                        { return "off" }
func (Disabled) Supported() bool                     { return false }
func (Disabled) Clear() string                       { return "" }
func (Disabled) Render(image.Image, int, int) string { return "" }
