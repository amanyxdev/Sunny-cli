package ui

import (
	"context"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"sunny/internal/update"
)

type releaseCheckedMsg struct{ release *update.Release }
type releaseInstalledMsg struct{ err error }

type updateState struct {
	release    *update.Release
	dismissed  bool
	installing bool
	installed  bool
	err        string
}

func checkRelease() tea.Cmd {
	if !update.IsRelease() {
		return nil
	}
	return func() tea.Msg {
		release, _ := update.Check(context.Background())
		return releaseCheckedMsg{release}
	}
}

func installRelease(release update.Release) tea.Cmd {
	return func() tea.Msg {
		return releaseInstalledMsg{update.Install(context.Background(), release)}
	}
}

func (m Model) updateAvailable() bool {
	if m.root == screenDashboard {
		return m.updater.release != nil
	}
	return m.updater.release != nil && m.receive == nil && m.transfer == nil && m.result == nil && !m.starting && !m.historyTab && m.files.FilterState() != list.Filtering
}

func (m Model) updatePopup() bool {
	if m.root == screenDashboard && !m.dashboard.updateOpen {
		return false
	}
	return m.updateAvailable() && !m.updater.dismissed
}

func (m *Model) updateKey(key string) tea.Cmd {
	if m.updater.installing {
		return nil
	}
	if m.updater.installed {
		if key == "enter" || key == "q" || key == "ctrl+c" {
			return tea.Quit
		}
		return nil
	}
	switch key {
	case "u":
		m.updater.installing = true
		m.updater.err = ""
		return installRelease(*m.updater.release)
	case "esc":
		m.updater.dismissed = true
		m.dashboard.updateOpen = false
	case "q", "ctrl+c":
		return tea.Quit
	}
	return nil
}

func (m Model) updateView() string {
	heading := accent.Render("New update available")
	body := update.Version + " → " + m.updater.release.Version
	hint := dim.Render("[u] Update   [Esc] Later")
	switch {
	case m.updater.installing:
		heading = accent.Render("Updating Sunny")
		hint = m.spinner.View() + " Downloading and verifying..."
	case m.updater.installed:
		heading = lipgloss.NewStyle().Bold(true).Foreground(green).Render("Sunny updated")
		body = "Installed " + m.updater.release.Version
		hint = dim.Render("[Enter] Quit and reopen Sunny")
	case m.updater.err != "":
		heading = lipgloss.NewStyle().Bold(true).Foreground(red).Render("Update failed")
		body = lipgloss.NewStyle().Width(max(20, min(46, m.width-10))).Align(lipgloss.Center).MaxHeight(5).Render(m.updater.err)
		hint = dim.Render("[u] Retry   [Esc] Later")
	}
	box := centeredBlock(min(46, m.width-6), heading+"\n\n"+body+"\n\n"+hint)
	if m.width >= 60 {
		box = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(mauve).Padding(1, 2).Width(50).Align(lipgloss.Center).Render(box)
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
