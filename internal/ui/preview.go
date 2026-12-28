package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"sunny/internal/preview"
)

type previewState struct {
	backend preview.Backend
	config  preview.Config
	output  *preview.Output
	cache   *preview.Cache
	key     preview.Key

	hidden     bool
	path       string
	generation uint64
	result     preview.Result
	scroll     int
	loading    bool
}
type previewResultMsg struct {
	generation uint64
	result     preview.Result
}

func (m Model) previewVisible() bool { return !m.preview.hidden && m.width >= 80 && m.height >= 15 }
func (m Model) leftWidth() int {
	if m.previewVisible() {
		return m.width - m.width*m.preview.config.Width/100
	}
	return m.width
}
func (m Model) browserActive() bool {
	return !m.help && !m.historyTab && m.receive == nil && !m.starting && m.transfer == nil && m.result == nil && !m.updatePopup()
}

type previewDebounceMsg struct{ generation uint64 }

func (m Model) previewDimensions() (int, int) {
	return max(1, m.width-m.leftWidth()-4), max(1, m.height-6-7)
}

func (m *Model) syncPreview() tea.Cmd {
	key := preview.Key{}
	if m.browserActive() && m.previewVisible() {
		if i, ok := m.files.SelectedItem().(item); ok {
			cols, rows := m.previewDimensions()
			key = preview.Key{Path: i.path, Mtime: i.info.ModTime().UnixNano(), Size: i.info.Size(), Cols: cols, Rows: rows, Backend: m.preview.backend.Name()}
		}
	}
	if key == m.preview.key {
		return nil
	}
	m.preview.key = key
	m.preview.path = key.Path
	m.preview.generation++
	m.preview.result = preview.Result{}
	m.preview.scroll = 0
	m.preview.loading = key.Path != ""
	if key.Path == "" {
		return nil
	}
	gen := m.preview.generation
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return previewDebounceMsg{gen} })
}

func (m Model) loadPreview() tea.Cmd {
	maxMB := m.preview.config.MaxImageMB
	key, gen, cache, backend := m.preview.key, m.preview.generation, m.preview.cache, m.preview.backend
	return func() tea.Msg {
		if info, err := os.Stat(key.Path); err == nil {
			key.Mtime = info.ModTime().UnixNano()
			key.Size = info.Size()
		}
		result, ok := cache.Get(key)
		if !ok {
			result = preview.Load(key.Path, backend, key.Cols, key.Rows, maxMB)
			cache.Put(key, result)
		}
		return previewResultMsg{gen, result}
	}
}

func safeLine(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(preview.Clean(s), "\n", " "), "\t", "    ")
}

func (m Model) previewScrollMax() int {
	r := m.preview.result
	if r.Graphic != "" {
		return 0
	}
	count := len(r.Lines) + len(r.Entries)
	if r.Note != "" {
		count++
	}
	return max(0, count-max(0, m.height-6-6))
}

func (m Model) previewView(width, height int) string {
	i, ok := m.files.SelectedItem().(item)
	if !ok {
		return dim.Render("Select an item to preview.")
	}
	kind := "File"
	size := bytes(i.info.Size())
	if i.info.IsDir() {
		kind = "Folder"
		size = "Calculated when sending"
	} else if ext := filepath.Ext(i.info.Name()); ext != "" {
		kind = strings.ToUpper(ext[1:]) + " file"
	}
	r := m.preview.result
	header := []string{accent.Render("PREVIEW"), lipgloss.NewStyle().Foreground(blue).Bold(true).Render(fileIcon(i.info.Name(), i.info.IsDir()) + " " + safeLine(i.info.Name())), dim.Render(kind + " · " + size), dim.Render("Modified " + i.info.ModTime().Format("2006-01-02 15:04"))}
	if r.Width > 0 {
		header = append(header, fmt.Sprintf("%d × %d pixels", r.Width, r.Height))
	}
	lines := []string{}
	if m.preview.loading || m.preview.path != i.path {
		lines = append(lines, "Loading…")
	} else {
		if r.Graphic != "" {
			if m.preview.backend.Name() == "halfblock" {
				lines = append(lines, strings.Split(r.Graphic, "\n")...)
			} else {
				header[0] += preview.Marker(m.preview.generation)
			}
		}
		if r.Note != "" {
			lines = append(lines, dim.Render(r.Note))
		}
		for n, line := range r.Lines {
			lines = append(lines, fmt.Sprintf("%3d  %s", n+1, safeLine(line)))
		}
		for _, e := range r.Entries {
			lines = append(lines, fileIcon(e.Name, e.Dir)+" "+safeLine(e.Name))
		}
	}
	footer := ""
	if len(m.selected) > 0 {
		footer = dim.Render(m.selectionStatus())
	}
	bodyHeight := max(0, height-len(header)-1-1)
	start := min(m.preview.scroll, max(0, len(lines)-bodyHeight))
	body := lines[start:min(len(lines), start+bodyHeight)]
	all := append(header, "")
	all = append(all, body...)
	for len(all) < height-1 {
		all = append(all, "")
	}
	all = append(all, footer)
	for n, line := range all {
		all[n] = ansi.Truncate(line, width, "")
	}
	return strings.Join(all, "\n")
}

func (m Model) publishGraphic() {
	if m.preview.output == nil {
		return
	}
	if !m.browserActive() || !m.previewVisible() || m.preview.result.Graphic == "" || m.preview.backend.Name() == "halfblock" {
		m.preview.output.Set(nil)
		return
	}
	cols, rows := m.previewDimensions()
	m.preview.output.Set(&preview.Placement{Generation: m.preview.generation, Col: m.leftWidth() + 3, Row: 10, Cols: cols, Rows: rows, Data: m.preview.result.Graphic, Delete: m.preview.backend.Clear()})
}

func (m Model) helpView() string {
	keys := "↑/↓ or j/k   Move\nEnter        Open folder\nBackspace    Parent folder\n/            Filter\nSpace        Toggle selection\na / A        Select all / clear\nTab / h      History\ns            Send selection\nr            Receive files\np            Toggle preview\nJ / K        Scroll preview\nu            Available update\n? / Esc      Back\nq            Quit"
	return lipgloss.JoinVertical(lipgloss.Center, accent.Render("KEYBOARD"), lipgloss.JoinVertical(lipgloss.Left, strings.Split(keys, "\n")...))
}
