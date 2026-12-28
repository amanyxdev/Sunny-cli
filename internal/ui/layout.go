package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// centeredBlock aligns the content within its natural width. Only oversized
// lines are wrapped, and all alignment padding uses the terminal background.
func centeredBlock(width int, body string) string {
	lines := strings.Split(body, "\n")
	wrap := lipgloss.NewStyle().Width(width).Align(lipgloss.Center)
	for i, line := range lines {
		if lipgloss.Width(line) > width {
			lines[i] = wrap.Render(line)
		}
	}
	return lipgloss.JoinVertical(lipgloss.Center, lines...)
}

func (m Model) placeCentered(body string, vertical lipgloss.Position) string {
	block := centeredBlock(m.width, body)
	block = lipgloss.NewStyle().MaxHeight(m.height).Render(block)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, vertical, block)
}

func (m Model) messageHeight(message string) int {
	if message == "" {
		return 0
	}
	return lipgloss.Height(centeredBlock(m.width, message))
}
