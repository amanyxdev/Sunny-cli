package ui

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"sunny/internal/server"
)

type selection struct {
	size     int64
	pending  bool
	err      error
	revision uint64
}

type measuredMsg struct {
	path     string
	revision uint64
	size     int64
	err      error
}

// The delegate reads the same selection map as the model. Re-rendering keeps
// checkmarks visible even when a fuzzy filter or pagination changes the list.
type selectionDelegate struct {
	list.DefaultDelegate
	selected map[string]selection
}

func (d selectionDelegate) Render(w io.Writer, m list.Model, index int, entry list.Item) {
	i, ok := entry.(item)
	if ok {
		if _, marked := d.selected[i.path]; marked {
			i.marked = true
			d.Styles.NormalTitle = d.Styles.NormalTitle.Foreground(green).Bold(true)
			d.Styles.SelectedTitle = d.Styles.SelectedTitle.Foreground(green).BorderForeground(green)
			entry = i
		}
	}
	d.DefaultDelegate.Render(w, m, index, entry)
}

func (m *Model) mark(i item) tea.Cmd {
	if _, exists := m.selected[i.path]; exists {
		return nil
	}
	m.selectionRevision++
	revision := m.selectionRevision
	if !i.info.IsDir() {
		m.selected[i.path] = selection{size: i.info.Size(), revision: revision}
		return nil
	}
	m.selected[i.path] = selection{pending: true, revision: revision}
	return func() tea.Msg {
		size, err := server.Measure(i.path)
		return measuredMsg{path: i.path, revision: revision, size: size, err: err}
	}
}

func (m *Model) toggleSelection() tea.Cmd {
	i, ok := m.files.SelectedItem().(item)
	if !ok {
		return nil
	}
	var cmd tea.Cmd
	if _, exists := m.selected[i.path]; exists {
		delete(m.selected, i.path)
	} else {
		cmd = m.mark(i)
	}
	m.files.CursorDown()
	return cmd
}

func (m *Model) selectAll() tea.Cmd {
	var cmds []tea.Cmd
	for _, entry := range m.files.Items() {
		if i, ok := entry.(item); ok {
			if cmd := m.mark(i); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	return tea.Batch(cmds...)
}

func (m Model) selectedPaths() []string {
	paths := make([]string, 0, len(m.selected))
	for path := range m.selected {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		if i, ok := m.files.SelectedItem().(item); ok {
			paths = append(paths, i.path)
		}
	}
	return paths
}

func (m Model) selectionStatus() string {
	var total int64
	var pending, unavailable int
	for _, selected := range m.selected {
		total += selected.size
		if selected.pending {
			pending++
		}
		if selected.err != nil {
			unavailable++
		}
	}
	parts := []string{fmt.Sprintf("%d selected", len(m.selected)), bytes(total)}
	if pending > 0 {
		parts = append(parts, "calculating…")
	}
	if unavailable > 0 {
		parts = append(parts, fmt.Sprintf("%d unavailable", unavailable))
	}
	return strings.Join(parts, " · ")
}
