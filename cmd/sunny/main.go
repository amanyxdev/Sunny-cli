package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"sunny/internal/ui"
)

func main() {
	if _, err := tea.NewProgram(ui.New(), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "sunny:", err)
		os.Exit(1)
	}
}
