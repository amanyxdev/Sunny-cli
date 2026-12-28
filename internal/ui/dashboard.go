package ui

import (
	"fmt"
	"strconv"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"sunny/internal/netutil"
	"sunny/internal/update"
)

type dashboardState struct {
	selected     int
	shown        bool
	animating    bool
	frame        int
	updateOpen   bool
	infoRevision uint64
	ip           string
	transfers    int
}

type dashboardItem struct {
	key, label, icon string
}

type dashboardInfoMsg struct {
	revision  uint64
	ip        string
	transfers int
}

type dashboardFrameMsg struct{}

func (m Model) dashboardItems() []dashboardItem {
	items := []dashboardItem{
		{"f", "Files", iconFolder},
		{"h", "History", iconHistory},
		{"r", "Receive", iconReceive},
	}
	if m.updater.release != nil {
		items = append(items, dashboardItem{"u", "Update", iconUpdate})
	}
	return append(items, dashboardItem{"q", "Quit", iconQuit})
}

func (m Model) dashboardInfo() tea.Cmd {
	store, revision := m.history.store, m.dashboard.infoRevision
	return func() tea.Msg {
		info := dashboardInfoMsg{revision: revision, ip: "unavailable", transfers: -1}
		if ip, err := netutil.LANIP(); err == nil {
			info.ip = ip.String()
		}
		if store != nil {
			if entries, err := store.List(); err == nil {
				info.transfers = len(entries)
			}
		}
		return info
	}
}

func (d dashboardState) animationTick() tea.Cmd {
	if !d.animating {
		return nil
	}
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg {
		return dashboardFrameMsg{}
	})
}

func (m *Model) openDashboard() tea.Cmd {
	m.root = screenDashboard
	m.help = false
	m.dashboard.updateOpen = false
	m.dashboard.infoRevision++
	if !m.dashboard.shown {
		m.dashboard.shown = true
		m.dashboard.animating = m.preview.config.Animations
	}
	return tea.Batch(m.dashboardInfo(), m.dashboard.animationTick())
}

func (m *Model) activateDashboard(item dashboardItem) tea.Cmd {
	m.dashboard.animating = false
	switch item.key {
	case "f":
		m.root = screenFiles
	case "h":
		m.root = screenFiles
		m.openHistory()
	case "r":
		m.root = screenFiles
		m.beginReceive()
	case "u":
		m.dashboard.updateOpen = true
		m.updater.dismissed = false
		return m.updateKey("u")
	case "q":
		return tea.Quit
	}
	return nil
}

func (m *Model) dashboardKey(key string) tea.Cmd {
	if key == "ctrl+c" || key == "q" {
		return tea.Quit
	}
	if m.help {
		if key == "?" || key == "esc" {
			m.help = false
		}
		return nil
	}
	items := m.dashboardItems()
	switch key {
	case "up", "k":
		m.dashboard.selected = max(0, m.dashboard.selected-1)
	case "down", "j":
		m.dashboard.selected = min(len(items)-1, m.dashboard.selected+1)
	case "enter":
		return m.activateDashboard(items[m.dashboard.selected])
	case "?":
		m.help = true
	default:
		for i, item := range items {
			if key == item.key {
				m.dashboard.selected = i
				return m.activateDashboard(item)
			}
		}
	}
	return nil
}

func (m *Model) dashboardMouse(msg tea.MouseMsg) tea.Cmd {
	if m.help {
		return nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.dashboardKey("up")
	case tea.MouseButtonWheelDown:
		return m.dashboardKey("down")
	case tea.MouseButtonLeft:
		if msg.Action == tea.MouseActionPress {
			layout := m.dashboardLayout()
			row := msg.Y - layout.menuTop
			if layout.menuCount > 0 && row >= 0 && row%layout.menuStride == 0 && row/layout.menuStride < layout.menuCount &&
				msg.X >= layout.menuLeft && msg.X < layout.menuLeft+layout.menuWidth {
				m.dashboard.selected = layout.first + row/layout.menuStride
				return m.activateDashboard(m.dashboardItems()[m.dashboard.selected])
			}
		}
	}
	return nil
}

func (m Model) dashboardRow(item dashboardItem, selected bool, width int) string {
	key := accent.Render(item.key)
	if width <= 1 {
		return key
	}
	marker, icon := " ", item.icon
	if !m.preview.config.Icons {
		icon = "-"
	}
	label := lipgloss.NewStyle().Foreground(text).Render(item.label)
	if selected {
		marker = accent.Render(">")
		label = accent.Render(item.label)
	}
	left := marker + " " + dim.Render(icon) + "  " + label
	left = ansi.Truncate(left, width-1, "…")
	return lipgloss.PlaceHorizontal(width-1, lipgloss.Left, left) + key
}

func (m Model) dashboardFooter() string {
	ip := m.dashboard.ip
	if ip == "" {
		ip = "…"
	}
	count := "?"
	if m.dashboard.transfers >= 0 {
		count = strconv.Itoa(m.dashboard.transfers)
	}
	line := fmt.Sprintf("LAN %s · %s transfers", ip, count)
	if lipgloss.Width(line) > m.width {
		line = fmt.Sprintf("%s · %s transfers", ip, count)
	}
	if lipgloss.Width(line+" · ? help") <= m.width {
		line += " · ? help"
	}
	return dim.Render(ansi.Truncate(line, m.width, "…"))
}

func (m Model) dashboardVersion() string {
	version := update.Version
	line := version
	if m.updater.release != nil {
		line += " -> " + m.updater.release.Version + " available (press u)"
		if lipgloss.Width(line) > m.width {
			line = version + " -> " + m.updater.release.Version + " (u)"
		}
	}
	return lipgloss.PlaceHorizontal(m.width, lipgloss.Center, lipgloss.NewStyle().Foreground(text).Render(ansi.Truncate(line, m.width, "…")))
}

type dashboardLayout struct {
	block      string
	menuTop    int
	menuLeft   int
	menuWidth  int
	menuCount  int
	menuStride int
	first      int
}

// Preserve the version row even when there is no room for bottom padding.
func (m Model) dashboardBottomRows() int {
	if m.height >= 4 {
		return 2
	}
	return 1
}

// The menu coordinates come from the same block and placement used by View,
// including Lip Gloss's rounding of odd-sized center gaps.
func (m Model) dashboardLayout() dashboardLayout {
	if m.height <= 1 || m.width <= 0 {
		return dashboardLayout{}
	}
	items := m.dashboardItems()
	height := m.height - m.dashboardBottomRows()
	stride := 1
	if m.height >= 30 {
		stride = 2
	}
	// Reserve the info row before calculating how many menu items fit.
	menuRowsAvailable := height - 1
	layout := dashboardLayout{
		menuWidth:  min(40, m.width),
		menuStride: stride,
		menuCount:  min(len(items), max(0, (menuRowsAvailable+stride-1)/stride)),
	}
	layout.first = max(0, m.dashboard.selected-layout.menuCount+1)
	menuHeight := max(0, layout.menuCount*stride-stride+1)
	remaining := height - menuHeight - 1
	footerGap := remaining > 0 && layout.menuCount > 0
	if footerGap {
		remaining--
	}
	var parts []string
	if remaining >= 2 && m.width >= 24 {
		if m.width >= 80 && m.height >= 28 && remaining >= lipgloss.Height(dashboardLogo)+3 {
			logo := m.dashboard.logo(true)
			if m.height >= 32 && remaining >= lipgloss.Height(dashboardSun)+lipgloss.Height(logo)+4 {
				parts = append(parts, dashboardSunView(), "")
			}
			parts = append(parts, logo, "")
		} else if m.height >= 12 && remaining >= 4 {
			parts = append(parts, m.dashboard.logo(false), "")
		}
		parts = append(parts, dim.Render(ansi.Truncate("Share files across your local network", m.width, "…")), "")
	}
	for _, part := range parts {
		layout.menuTop += lipgloss.Height(part)
	}
	for i := layout.first; i < layout.first+layout.menuCount; i++ {
		if i > layout.first && stride == 2 {
			parts = append(parts, "")
		}
		parts = append(parts, m.dashboardRow(items[i], i == m.dashboard.selected, layout.menuWidth))
	}
	if footerGap {
		parts = append(parts, "")
	}
	parts = append(parts, m.dashboardFooter())
	layout.block = lipgloss.JoinVertical(lipgloss.Center, parts...)
	blockWidth, blockHeight := lipgloss.Size(layout.block)
	layout.menuTop += (height - blockHeight) / 2
	layout.menuLeft = (m.width-blockWidth)/2 + (blockWidth-layout.menuWidth+1)/2
	return layout
}

func (m Model) dashboardHelp() string {
	lines := []string{
		accent.Render("DASHBOARD HELP"),
		"↑/↓ or j/k  Move selection",
		"Enter / click  Open item",
		"f/h/r/u/q  Open by shortcut",
		"? / Esc  Back",
	}
	if m.updater.release == nil {
		lines[3] = "f/h/r/q  Open by shortcut"
	}
	lines = lines[:min(len(lines), m.height-m.dashboardBottomRows())]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, m.width, "…")
	}
	return lipgloss.JoinVertical(lipgloss.Center, lines...)
}

func (m Model) dashboardView() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	version := m.dashboardVersion()
	if m.height == 1 {
		return version
	}
	block := m.dashboardLayout().block
	if m.help {
		block = m.dashboardHelp()
	}
	bottomRows := m.dashboardBottomRows()
	view := lipgloss.Place(m.width, m.height-bottomRows, lipgloss.Center, lipgloss.Center, block) + "\n" + version
	if bottomRows == 2 {
		view += "\n" + lipgloss.PlaceHorizontal(m.width, lipgloss.Center, "")
	}
	return view
}
