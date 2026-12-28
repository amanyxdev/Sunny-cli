package ui

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"sunny/internal/history"
)

var yellow = lipgloss.AdaptiveColor{Dark: "#f9e2af", Light: "#906000"}

type historyState struct {
	store     *history.Store
	entries   []history.Entry
	cursor    int
	detail    bool
	scroll    int
	confirm   bool
	message   string
	direction history.Direction
}

func (h *historyState) refresh() {
	if h.store == nil {
		h.message = "History storage is unavailable."
		return
	}
	entries, err := h.store.List()
	if err != nil {
		h.message = "Could not read history: " + err.Error()
		return
	}
	h.entries = nil
	for _, entry := range entries {
		if h.direction == "" || entry.Direction == h.direction {
			h.entries = append(h.entries, entry)
		}
	}
	h.cursor = max(0, min(h.cursor, len(h.entries)-1))
}

func (h historyState) selected() (history.Entry, bool) {
	if h.cursor < 0 || h.cursor >= len(h.entries) {
		return history.Entry{}, false
	}
	return h.entries[h.cursor], true
}

func (m *Model) historyKey(key string) tea.Cmd {
	h := &m.history
	if h.confirm {
		switch key {
		case "y", "Y":
			h.confirm = false
			if err := h.store.Clear(); err != nil {
				h.message = "Could not clear history: " + err.Error()
			} else {
				h.refresh()
				h.message = "History cleared."
			}
		case "n", "N", "esc":
			h.confirm = false
			h.message = "Clear cancelled."
		}
		return nil
	}
	if key == "tab" || key == "h" {
		m.historyTab = false
		h.detail = false
		return nil
	}
	if h.detail {
		switch key {
		case "esc", "enter":
			h.detail = false
			return nil
		case "up", "k":
			h.scroll = max(0, h.scroll-1)
			return nil
		case "down", "j":
			h.scroll = min(h.scroll+1, max(0, len(m.detailLines())-m.historyHeight()))
			return nil
		}
	}
	entry, ok := h.selected()
	switch key {
	case "up", "k":
		h.cursor = max(0, h.cursor-1)
	case "down", "j":
		h.cursor = min(max(0, len(h.entries)-1), h.cursor+1)
	case "enter":
		if ok {
			h.detail = true
			h.scroll = 0
		}
	case "esc":
		m.historyTab = false
	case "f":
		switch h.direction {
		case "":
			h.direction = history.Sent
		case history.Sent:
			h.direction = history.Received
		default:
			h.direction = ""
		}
		h.detail = false
		h.cursor = 0
		h.message = ""
		h.refresh()
	case "o":
		if ok && entry.Direction == history.Received {
			return openFolder(entry.SaveFolder)
		}
	case "c":
		if h.store != nil && (len(h.entries) > 0 || h.direction != "") {
			h.confirm = true
		}
	case "d":
		if ok && h.store != nil {
			if err := h.store.Delete(entry.ID); err != nil {
				h.message = "Could not delete entry: " + err.Error()
			} else {
				h.detail = false
				h.refresh()
				h.message = "Entry deleted."
			}
		}
	case "r":
		if !ok || entry.Direction == history.Received {
			return nil
		}
		var paths []string
		skipped := 0
		for _, item := range entry.Items {
			info, err := os.Lstat(item.Path)
			if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
				skipped++
				continue
			}
			paths = append(paths, item.Path)
		}
		if len(paths) == 0 {
			h.message = "Those items are no longer available. Nothing to resend."
			return nil
		}
		m.notice = ""
		if skipped > 0 {
			m.notice = fmt.Sprintf("Skipped %d missing or unavailable item(s).", skipped)
		}
		h.detail = false
		return m.launchSend(paths)
	}
	return nil
}

func (m Model) tabs() string {
	browser, past := accent.Render("[ "+iconFolder+" Browser ]"), dim.Render(" "+iconHistory+" History ")
	if m.historyTab {
		browser, past = dim.Render(" "+iconFolder+" Browser "), accent.Render("[ "+iconHistory+" History ]")
	}
	return "  " + title() + "   " + browser + " " + past
}

func (m Model) historyHeight() int { return max(3, m.height-6) }

func dayLabel(stamp, now time.Time) string {
	local := stamp.In(now.Location())
	switch local.Format("2006-01-02") {
	case now.Format("2006-01-02"):
		return "Today"
	case now.AddDate(0, 0, -1).Format("2006-01-02"):
		return "Yesterday"
	default:
		return local.Format("02 Jan 2006")
	}
}

func relativeTime(stamp, now time.Time) string {
	elapsed := now.Sub(stamp)
	switch {
	case elapsed < time.Minute:
		return "now"
	case elapsed < time.Hour:
		return fmt.Sprintf("%dm ago", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(elapsed.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(elapsed.Hours()/24))
	}
}

func statusDot(status history.Status) string {
	color := yellow
	switch status {
	case history.Done:
		color = green
	case history.Failed:
		color = red
	}
	return lipgloss.NewStyle().Foreground(color).Render("●")
}

func deviceIcon(device string) string {
	if device == "iPad" {
		return "▣"
	}
	if device == "Unknown" {
		return "◇"
	}
	return "▯"
}

func (m Model) historyRow(entry history.Entry, selected bool, now time.Time) []string {
	width := m.width - 4
	style := lipgloss.NewStyle().Width(width).MaxWidth(width)
	cursor := " "
	if selected {
		style = style.Foreground(mauve).Bold(true)
		cursor = "›"
	}
	device := deviceIcon(entry.DeviceType) + " " + entry.DeviceType
	speed := fmt.Sprintf("%.2f MB/s", entry.AverageSpeed/1e6)
	count := fmt.Sprintf("%d item(s)", len(entry.Items))
	dot := statusDot(entry.Status)
	arrow := iconSend
	if entry.Direction == history.Received {
		arrow = iconReceive
	}
	dot = arrow + " " + dot
	when := relativeTime(entry.Timestamp, now)
	if width >= 76 {
		return []string{style.Render(fmt.Sprintf("%s %s  %-10s %-15s  %-10s %10s  %11s  %s", cursor, dot, device, entry.IP, count, bytes(entry.TotalSize), speed, when))}
	}
	return []string{
		style.Render(fmt.Sprintf("%s %s %s  %s  %s", cursor, dot, device, entry.IP, when)),
		style.Render(fmt.Sprintf("    %s  ·  %s  ·  %s", count, bytes(entry.TotalSize), speed)),
	}
}

func (m Model) historyLines() []string {
	now := time.Now()
	entries := m.history.entries
	height := m.historyHeight()
	rowHeight := 1
	if m.width-4 < 76 {
		rowHeight = 2
	}
	// Find the earliest complete row that keeps the cursor visible. Always
	// include a date heading for the first visible group.
	start := m.history.cursor
	used := rowHeight + 1
	for start > 0 {
		extra := rowHeight
		if dayLabel(entries[start-1].Timestamp, now) != dayLabel(entries[start].Timestamp, now) {
			extra++
		}
		if used+extra > height {
			break
		}
		used += extra
		start--
	}
	var lines []string
	lastDay := ""
	for index := start; index < len(entries); index++ {
		entry := entries[index]
		day := dayLabel(entry.Timestamp, now)
		extra := rowHeight
		if day != lastDay {
			extra++
		}
		if len(lines)+extra > height {
			break
		}
		if day != lastDay {
			lines = append(lines, accent.Render(day))
			lastDay = day
		}
		lines = append(lines, m.historyRow(entry, index == m.history.cursor, now)...)
	}
	return lines
}

func (m Model) detailLines() []string {
	entry, ok := m.history.selected()
	if !ok {
		return nil
	}
	var lines []string
	lines = append(lines, accent.Render("TRANSFER DETAILS"), "",
		fmt.Sprintf("%s %s  ·  %s  ·  %s", statusDot(entry.Status), entry.Status, entry.DeviceType, entry.Browser),
		"IP: "+entry.IP,
		"Started: "+entry.Timestamp.Local().Format("02 Jan 2006, 15:04:05"),
		fmt.Sprintf("Size: %s  ·  Duration: %.2fs  ·  Speed: %.2f MB/s", bytes(entry.TotalSize), entry.Duration, entry.AverageSpeed/1e6),
		"ID: "+entry.ID)
	direction := entry.Direction
	if direction == "" {
		direction = history.Sent
	}
	lines = append(lines, "Direction: "+string(direction))
	if entry.Error != "" {
		lines = append(lines, "Error: "+entry.Error)
	}
	if direction == history.Received {
		lines = append(lines, "Save folder: "+entry.SaveFolder)
	}
	lines = append(lines, "", accent.Render("ITEMS"))
	for _, item := range entry.Items {
		lines = append(lines, "• "+item.Name, "  "+item.Path)
	}
	wrapped := lipgloss.NewStyle().Width(m.width - 4).Render(strings.Join(lines, "\n"))
	return strings.Split(wrapped, "\n")
}

func (m Model) historyView() string {
	h := m.history
	panelHeight := m.historyHeight()
	var body string
	footer := " ↑↓ move  Enter details  r resend  o folder  f filter  d del  c clear  h back"
	filter := string(h.direction)
	if filter == "" {
		filter = "all"
	}
	status := fmt.Sprintf(" %d transfers · %s · last %d saved", len(h.entries), filter, history.Limit)
	switch {
	case h.confirm:
		body = lipgloss.Place(m.width-4, panelHeight, lipgloss.Center, lipgloss.Center,
			centeredBlock(m.width-4, accent.Render("Clear all transfer history?")+"\n\n"+dim.Render("y confirm  ·  n / Esc cancel")))
		footer = " y confirm  n/Esc cancel"
	case h.detail:
		lines := m.detailLines()
		start := min(h.scroll, max(0, len(lines)-panelHeight))
		body = strings.Join(lines[start:min(len(lines), start+panelHeight)], "\n")
		footer = " ↑↓ scroll  Enter/Esc back  r resend  o folder  f filter  d del  h browser"
	case len(h.entries) == 0 && h.direction != "":
		body = lipgloss.Place(m.width-4, panelHeight, lipgloss.Center, lipgloss.Center, centeredBlock(m.width-4, accent.Render("No "+string(h.direction)+" transfers")+"\n\n"+dim.Render("f change direction filter")))
	case len(h.entries) == 0:
		body = lipgloss.Place(m.width-4, panelHeight, lipgloss.Center, lipgloss.Center,
			centeredBlock(m.width-4, accent.Render("No transfers yet")+"\n\n"+dim.Render("Send or receive files to see them here.")))
	default:
		body = strings.Join(m.historyLines(), "\n")
	}
	if h.message != "" {
		status = " " + h.message
	}
	panelStyle := lipgloss.NewStyle().Padding(0, 1).Width(m.width - 2).Height(panelHeight)
	if m.width >= 60 {
		panelStyle = panelStyle.Border(lipgloss.RoundedBorder()).BorderForeground(surface)
	} else {
		panelStyle = panelStyle.Padding(1, 2).Width(m.width).Height(panelHeight + 2)
	}
	panel := panelStyle.Render(body)
	bar := lipgloss.NewStyle().MaxWidth(m.width)
	return m.tabs() + "\n" + dim.Render("  TRANSFER HISTORY") + "\n" + panel + "\n" + bar.Render(dim.Render(status)) + "\n" + bar.Render(dim.Render(footer))
}
