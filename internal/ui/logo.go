package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const dashboardLogo = `███████╗██╗   ██╗███╗   ██╗███╗   ██╗██╗   ██╗
██╔════╝██║   ██║████╗  ██║████╗  ██║╚██╗ ██╔╝
███████╗██║   ██║██╔██╗ ██║██╔██╗ ██║ ╚████╔╝
╚════██║██║   ██║██║╚██╗██║██║╚██╗██║  ╚██╔╝
███████║╚██████╔╝██║ ╚████║██║ ╚████║   ██║
╚══════╝ ╚═════╝ ╚═╝  ╚═══╝╚═╝  ╚═══╝   ╚═╝`

const dashboardWordmark = "S U N N Y"

const dashboardSun = ` \   │   /
   ▄███▄
── █████ ──
   ▀███▀
 /   │   \`

var logoColors = []lipgloss.AdaptiveColor{
	mauve,
	{Dark: "#b4befe", Light: "#5850a3"},
	blue,
	{Dark: "#74c7ec", Light: "#18678a"},
	{Dark: "#94e2d5", Light: "#23766e"},
	green,
}

var sunColors = []lipgloss.AdaptiveColor{
	{Dark: "#f9e2af", Light: "#906600"},
	{Dark: "#ffd166", Light: "#a66a00"},
	{Dark: "#ffbd60", Light: "#ad5800"},
	{Dark: "#fab387", Light: "#b94c14"},
	{Dark: "#f9a45e", Light: "#a9480c"},
}

func dashboardSunView() string {
	lines := strings.Split(dashboardSun, "\n")
	for i, line := range lines {
		lines[i] = lipgloss.NewStyle().Foreground(sunColors[i]).Render(line)
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (d dashboardState) logo(large bool) string {
	wordmark := dashboardWordmark
	if large {
		wordmark = dashboardLogo
	}
	lines := strings.Split(wordmark, "\n")
	for i, line := range lines {
		color := logoColors[i]
		if d.animating && d.frame == i {
			color = lipgloss.AdaptiveColor{Dark: "#cdd6f4", Light: "#303446"}
		}
		lines[i] = lipgloss.NewStyle().Foreground(color).Bold(true).Render(line)
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
