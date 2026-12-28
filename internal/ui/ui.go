// Package ui contains the Bubble Tea application and terminal views.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"sunny/internal/history"
	"sunny/internal/netutil"
	"sunny/internal/preview"
	"sunny/internal/qr"
	"sunny/internal/server"
)

var (
	text    = lipgloss.AdaptiveColor{Dark: "#cdd6f4", Light: "#303446"}
	muted   = lipgloss.AdaptiveColor{Dark: "#a6adc8", Light: "#51576d"}
	surface = lipgloss.AdaptiveColor{Dark: "#45475a", Light: "#74798e"}
	mauve   = lipgloss.AdaptiveColor{Dark: "#cba6f7", Light: "#7044a1"}
	blue    = lipgloss.AdaptiveColor{Dark: "#89b4fa", Light: "#2458a6"}
	green   = lipgloss.AdaptiveColor{Dark: "#a6e3a1", Light: "#287c43"}
	red     = lipgloss.AdaptiveColor{Dark: "#f38ba8", Light: "#b32650"}
	accent  = lipgloss.NewStyle().Foreground(mauve).Bold(true)
	dim     = lipgloss.NewStyle().Foreground(muted)
)

type item struct {
	path   string
	info   os.FileInfo
	marked bool
}

func (i item) Title() string {
	prefix := "  "
	if i.marked {
		prefix = "✓ "
	}
	prefix += fileIcon(i.info.Name(), i.info.IsDir()) + " "
	if i.info.IsDir() {
		return prefix + safeLine(i.info.Name()) + "/"
	}
	return prefix + safeLine(i.info.Name())
}
func (i item) Description() string { return "" }
func (i item) FilterValue() string { return safeLine(i.info.Name()) }

type tickMsg time.Time
type startedMsg struct {
	transfer *server.Transfer
	code     string
	err      error
}

type Model struct {
	root              screen
	dashboard         dashboardState
	path              string
	files             list.Model
	progress          progress.Model
	spinner           spinner.Model
	width, height     int
	transfer          *server.Transfer
	code              string
	err               string
	starting          bool
	help              bool
	selected          map[string]selection
	selectionRevision uint64
	result            *server.Snapshot
	keepSelection     bool
	history           historyState
	historyTab        bool
	notice            string
	receive           *receiveState
	updater           updateState
	preview           previewState
}

func New() Model { return NewWithPreview(preview.Defaults(), preview.Halfblock{TrueColor: true}, nil) }

func NewWithPreview(config preview.Config, backend preview.Backend, output *preview.Output) Model {
	delegate := list.NewDefaultDelegate()
	delegate.ShowDescription = false
	delegate.SetHeight(1)
	delegate.SetSpacing(0)
	delegate.Styles.NormalTitle = lipgloss.NewStyle().Foreground(text).PaddingLeft(2)
	delegate.Styles.SelectedTitle = lipgloss.NewStyle().Foreground(mauve).Bold(true).BorderLeft(true).BorderStyle(lipgloss.NormalBorder()).BorderForeground(mauve).PaddingLeft(1)
	selected := make(map[string]selection)
	files := list.New(nil, selectionDelegate{delegate, selected}, 40, 15)
	files.Title = iconFolder + " FILES"
	files.Filter = fileFilter
	files.Styles.Title = accent
	files.Styles.TitleBar = lipgloss.NewStyle()
	files.SetShowStatusBar(false)
	files.SetShowHelp(false)
	files.SetShowPagination(false)
	files.DisableQuitKeybindings()
	files.FilterInput.PromptStyle = accent
	files.FilterInput.Cursor.Style = accent
	bar := progress.New(progress.WithGradient(blue.Dark, green.Dark), progress.WithoutPercentage(), progress.WithColorProfile(lipgloss.ColorProfile()))
	if !lipgloss.HasDarkBackground() {
		progress.WithGradient(blue.Light, green.Light)(&bar)
	}
	bar.EmptyColor = "#606060"
	spin := spinner.New()
	spin.Spinner = spinner.Dot
	spin.Style = accent
	m := Model{files: files, progress: bar, spinner: spin, width: 80, height: 24, selected: selected}
	m.dashboard.transfers = -1
	if config.StartScreen != "files" {
		m.root = screenDashboard
		m.dashboard.shown = true
		m.dashboard.animating = config.Animations
		m.dashboard.infoRevision = 1
	}
	store, historyErr := history.Default()
	m.history.store = store
	if historyErr != nil {
		m.history.message = historyErr.Error()
	}
	cwd, err := os.Getwd()
	if err != nil {
		m.err = err.Error()
		cwd = "."
	}
	m.preview = previewState{backend: backend, config: config, output: output, hidden: config.Mode == "off", cache: preview.NewCache(50)}
	m.files.SetSize(max(10, m.leftWidth()-4), max(3, m.height-6))
	m.load(cwd)
	return m
}

func (m *Model) load(path string) {
	entries, err := os.ReadDir(path)
	if err != nil {
		m.err = err.Error()
		return
	}
	items := make([]list.Item, 0, len(entries))
	for _, d := range entries {
		if strings.HasPrefix(d.Name(), ".") {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		if m.receive != nil && m.receive.picking && !info.IsDir() {
			continue
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			continue
		}
		items = append(items, item{path: filepath.Join(path, d.Name()), info: info})
	}
	// os.ReadDir sorts by name; keep folders first.
	ordered := make([]list.Item, 0, len(items))
	for _, i := range items {
		if i.(item).info.IsDir() {
			ordered = append(ordered, i)
		}
	}
	for _, i := range items {
		if !i.(item).info.IsDir() {
			ordered = append(ordered, i)
		}
	}
	m.files.ResetFilter()
	m.files.SetItems(ordered)
	m.files.Select(0)
	m.path = path
	m.err = ""
}

func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick, tick(), checkRelease()}
	if m.root == screenDashboard {
		cmds = append(cmds, m.dashboardInfo(), m.dashboard.animationTick())
	}
	return tea.Batch(cmds...)
}

func start(paths []string, store *history.Store) tea.Cmd {
	return func() tea.Msg {
		ip, err := netutil.LANIP()
		if err != nil {
			return startedMsg{err: err}
		}
		t, err := server.StartWithHistory(paths, ip, store)
		if err != nil {
			return startedMsg{err: err}
		}
		code, err := qr.Render(t.URL)
		if err != nil {
			t.Close()
			return startedMsg{err: err}
		}
		return startedMsg{transfer: t, code: code}
	}
}

func (m *Model) launchSend(paths []string) tea.Cmd {
	m.starting = true
	m.historyTab = false
	return start(paths, m.history.store)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.update(msg)
	next := updated.(Model)
	previousGraphic := m.preview.result.Graphic != "" && m.preview.backend.Name() != "halfblock"
	previewCmd := next.syncPreview()
	if previousGraphic && next.preview.generation != m.preview.generation && m.preview.backend.Name() != "kitty" {
		// iTerm2 and Sixel have no portable delete-by-ID command.
		cmd = tea.Batch(cmd, tea.ClearScreen)
	}
	if key, ok := msg.(tea.KeyMsg); ok && (key.String() == "ctrl+c" || (key.String() == "q" && next.files.FilterState() != list.Filtering)) && next.preview.output != nil {
		next.preview.output.Set(nil)
	} else {
		next.publishGraphic()
	}
	return next, tea.Batch(cmd, previewCmd)
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case previewDebounceMsg:
		if msg.generation == m.preview.generation && m.preview.loading {
			return m, m.loadPreview()
		}
		return m, nil
	case previewResultMsg:
		if msg.generation == m.preview.generation {
			m.preview.result = msg.result
			m.preview.loading = false
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case releaseCheckedMsg:
		items := m.dashboardItems()
		selected := items[m.dashboard.selected].key
		m.updater.release = msg.release
		if m.root == screenDashboard {
			// An available release is announced in the dashboard menu. Keep
			// the browser's automatic prompt for direct Files launches.
			m.updater.dismissed = true
		}
		items = m.dashboardItems()
		m.dashboard.selected = min(m.dashboard.selected, len(items)-1)
		for i, item := range items {
			if item.key == selected {
				m.dashboard.selected = i
				break
			}
		}
		return m, nil
	case dashboardInfoMsg:
		if msg.revision == m.dashboard.infoRevision {
			m.dashboard.ip, m.dashboard.transfers = msg.ip, msg.transfers
		}
		return m, nil
	case dashboardFrameMsg:
		if m.dashboard.animating {
			m.dashboard.frame++
			m.dashboard.animating = m.dashboard.frame < len(logoColors)
		}
		return m, m.dashboard.animationTick()
	case releaseInstalledMsg:
		m.updater.installing = false
		if msg.err != nil {
			m.updater.err = msg.err.Error()
		} else {
			m.updater.installed = true
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.receive != nil && m.receive.picking {
			m.files.SetSize(max(10, m.width*55/100-4), max(3, m.height-6))
		} else {
			m.files.SetSize(max(10, m.leftWidth()-4), max(3, m.height-6))
		}
		m.progress.Width = max(1, min(50, m.width-6))
		return m, nil
	case receiveEventMsg:
		if m.receive == nil || m.receive.session != msg.session {
			return m, nil
		}
		r := m.receive
		if !msg.ok {
			r.ended = true
			for i := range r.files {
				if r.files[i].State == server.Receiving {
					r.files[i].State = server.Cancelled
				}
			}
			r.confirm = false
			r.message = "Receive session closed after inactivity or server shutdown."
			return m, nil
		}
		found := false
		for i := range r.files {
			if r.files[i].ID == msg.event.ID {
				r.files[i] = msg.event
				found = true
				break
			}
		}
		if !found {
			if msg.event.State == server.Receiving {
				r.showQR = false
			}
			r.files = append(r.files, msg.event)
			r.scroll = len(r.files) - 1
		}
		if msg.event.HistoryError != "" {
			r.message = msg.event.HistoryError
		} else if msg.event.Error != "" {
			r.message = msg.event.Name + ": " + msg.event.Error
		} else if msg.event.State == server.Done {
			r.message = ""
		}
		return m, waitReceive(msg.session)
	case folderOpenedMsg:
		if msg.err != nil {
			if m.receive != nil {
				m.receive.message = "Could not open folder: " + msg.err.Error()
			} else {
				m.history.message = "Could not open folder: " + msg.err.Error()
			}
		}
		return m, nil
	case measuredMsg:
		if current, ok := m.selected[msg.path]; ok && current.revision == msg.revision {
			m.selected[msg.path] = selection{size: msg.size, err: msg.err, revision: msg.revision}
		}
		return m, nil
	case startedMsg:
		m.starting = false
		if msg.err != nil {
			m.result = &server.Snapshot{State: server.Failed, Error: msg.err.Error()}
			return m, nil
		}
		m.transfer, m.code = msg.transfer, msg.code
		return m, m.progress.SetPercent(0)
	case tickMsg:
		if m.receive != nil {
			m.receive.refreshPairing()
		}
		if m.transfer != nil {
			snapshot := m.transfer.Snapshot()
			if snapshot.State == server.Sending && snapshot.Total > 0 {
				return m, tea.Batch(tick(), m.progress.SetPercent(min(1, float64(snapshot.Bytes)/float64(snapshot.Total))))
			}
		}
		return m, tick()
	case progress.FrameMsg:
		updated, cmd := m.progress.Update(msg)
		m.progress = updated.(progress.Model)
		return m, cmd
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case tea.KeyMsg:
		if m.updatePopup() {
			cmd := m.updateKey(msg.String())
			return m, cmd
		}
		if m.root == screenDashboard {
			cmd := m.dashboardKey(msg.String())
			return m, cmd
		}
		if m.updateAvailable() && msg.String() == "u" {
			m.updater.dismissed = false
			return m, nil
		}
		if m.receive != nil {
			if msg.String() == "ctrl+c" || (msg.String() == "q" && (!m.receive.picking || m.files.FilterState() != list.Filtering)) {
				m.leaveReceive()
				return m, tea.Quit
			}
			if m.receive.picking && (m.files.FilterState() == list.Filtering || msg.String() == "/" || msg.String() == "up" || msg.String() == "down" || msg.String() == "j" || msg.String() == "k" || msg.String() == "left" || msg.String() == "right") {
				var cmd tea.Cmd
				m.files, cmd = m.files.Update(msg)
				return m, cmd
			}
			cmd := m.receiveKey(msg.String())
			if m.receive == nil {
				cmd = tea.Batch(cmd, m.openDashboard())
			}
			return m, cmd
		}
		if msg.String() == "ctrl+c" || (msg.String() == "q" && m.files.FilterState() != list.Filtering && !m.starting) {
			if m.transfer != nil {
				m.transfer.Close()
			}
			return m, tea.Quit
		}

		if m.starting {
			return m, nil
		}
		if m.transfer != nil || m.result != nil {
			snapshot := m.transferSnapshot()
			if snapshot.Finished() {
				switch msg.String() {
				case " ", "k":
					m.keepSelection = !m.keepSelection
				case "enter", "esc", "backspace":
					if !m.keepSelection {
						clear(m.selected)
					}
					m.transfer = nil
					m.result = nil
					m.code = ""
					m.keepSelection = false
					m.notice = ""
					m.historyTab = false
				}
			} else if msg.String() == "esc" || msg.String() == "backspace" {
				m.transfer.Close()
			}
			return m, nil
		}
		if m.help {
			if msg.String() == "?" || msg.String() == "esc" {
				m.help = false
			}
			return m, nil
		}
		if m.historyTab {
			cmd := m.historyKey(msg.String())
			if msg.String() == "esc" && !m.historyTab {
				cmd = tea.Batch(cmd, m.openDashboard())
			}
			return m, cmd
		}
		if msg.String() == "esc" && m.files.FilterState() == list.Unfiltered {
			cmd := m.openDashboard()
			return m, cmd
		}
		if m.files.FilterState() != list.Filtering {
			switch msg.String() {
			case "p":
				m.preview.hidden = !m.preview.hidden
				m.files.SetSize(max(10, m.leftWidth()-4), max(3, m.height-6))
				return m, nil
			case "J":
				m.preview.scroll = min(m.preview.scroll+1, m.previewScrollMax())
				return m, nil
			case "K":
				m.preview.scroll = max(0, m.preview.scroll-1)
				return m, nil
			case "r":
				m.beginReceive()
				return m, nil
			case "tab", "h":
				m.openHistory()
				return m, nil
			case "?":
				m.help = !m.help
				return m, nil
			case "backspace":
				m.load(filepath.Dir(m.path))
				return m, nil
			case "enter":
				if i, ok := m.files.SelectedItem().(item); ok && i.info.IsDir() {
					m.load(i.path)
				}
				return m, nil
			case " ":
				return m, m.toggleSelection()
			case "a":
				return m, m.selectAll()
			case "A":
				clear(m.selected)
				return m, nil
			case "s":
				paths := m.selectedPaths()
				if len(paths) > 0 {
					m.err = ""
					m.notice = ""
					cmd := m.launchSend(paths)
					return m, cmd
				}
				m.err = "Select a file or folder first."
				return m, nil
			}
		}
	case tea.MouseMsg:
		if m.help {
			return m, nil
		}
		if m.updatePopup() {
			return m, nil
		}
		if m.root == screenDashboard {
			cmd := m.dashboardMouse(msg)
			return m, cmd
		}
		if m.receive != nil {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				if m.receive.picking {
					m.files.CursorUp()
				} else {
					m.receiveKey("up")
				}
			case tea.MouseButtonWheelDown:
				if m.receive.picking {
					m.files.CursorDown()
				} else {
					m.receiveKey("down")
				}
			}
			return m, nil
		}
		if m.transfer != nil || m.result != nil || m.starting {
			return m, nil
		}
		if m.historyTab {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				m.historyKey("up")
			case tea.MouseButtonWheelDown:
				m.historyKey("down")
			}
			return m, nil
		}
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.files.CursorUp()
			return m, nil
		case tea.MouseButtonWheelDown:
			m.files.CursorDown()
			return m, nil
		case tea.MouseButtonLeft:
			if msg.Action == tea.MouseActionPress && msg.X < m.leftWidth() && msg.Y >= 4 {
				row := msg.Y - 4
				index := m.files.Paginator.Page*m.files.Paginator.PerPage + row
				if row >= 0 && row < m.files.Paginator.PerPage && index < len(m.files.VisibleItems()) {
					m.files.Select(index)
				}
			}
			return m, nil
		}
	}
	if m.root == screenDashboard || m.transfer != nil || m.result != nil || m.starting || m.historyTab || (m.receive != nil && !m.receive.picking) {
		return m, nil
	}
	var cmd tea.Cmd
	m.files, cmd = m.files.Update(msg)
	return m, cmd
}

func bytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		value /= 1024
		if value < 1024 || unit == "TB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return ""
}

func title() string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Dark: "#FFD166", Light: "#906000"}).Render(iconSun + " SUNNY")
}

func (m Model) View() string {
	current := m.currentScreen()
	if current == screenDashboard || (current == screenHelp && m.root == screenDashboard) {
		return m.dashboardView()
	}
	if m.width < 50 || m.height < 15 {
		return "Resize the terminal to use Sunny.\nq quit"
	}
	switch current {
	case screenUpdate:
		return m.updateView()
	case screenReceive:
		return m.receiveView()
	case screenPreparing:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.spinner.View()+" Preparing transfer...")
	case screenTransfer:
		return m.transferView()
	case screenHistory:
		return m.historyView()
	case screenHelp:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.helpView())
	default:
		return m.browserView()
	}
}

func (m Model) browserView() string {
	leftWidth := m.leftWidth()
	rightWidth := m.width - leftWidth
	panelHeight := max(3, m.height-6)
	panel := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(surface).Padding(0, 1).Height(panelHeight)
	left := panel.Width(leftWidth - 2).Render(m.files.View())
	if m.width < 60 {
		left = lipgloss.NewStyle().Padding(1, 2).Width(leftWidth).Height(panelHeight + 2).Render(m.files.View())
	}
	right := ""
	if m.previewVisible() {
		right = panel.Width(rightWidth - 2).Render(m.previewView(rightWidth-4, panelHeight))
	}
	head := m.tabs()
	path := ansi.Truncate("  "+dim.Render(safeLine(m.path)), m.width-4, "…")
	hint := " " + accent.Render("s "+iconSend+" SEND  r "+iconReceive+" RECEIVE") + "  " + dim.Render("↑↓ move  space mark  a/A all/clear  / filter  h history  p preview  ? help")
	status := accent.Render(" "+m.selectionStatus()) + dim.Render(fmt.Sprintf(" · page %d/%d", m.files.Paginator.Page+1, m.files.Paginator.TotalPages))
	if m.files.FilterState() == list.FilterApplied {
		status += dim.Render(" · filter: " + m.files.FilterValue())
	}
	if m.err != "" {
		status = accent.Render(" "+m.selectionStatus()) + lipgloss.NewStyle().Foreground(red).Render(" · "+m.err)
	}
	if m.updateAvailable() && m.updater.dismissed {
		hint = accent.Render(" u Update to "+m.updater.release.Version) + "  " + dim.Render("? help")
	}
	footer := lipgloss.NewStyle().MaxWidth(m.width)
	return head + "\n" + path + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, left, right) + "\n" + footer.Render(status) + "\n" + footer.Render(hint)
}

func (m Model) transferSnapshot() server.Snapshot {
	if m.result != nil {
		return *m.result
	}
	return m.transfer.Snapshot()
}

func (m Model) transferView() string {
	s := m.transferSnapshot()
	var body string
	switch s.State {
	case server.Waiting:
		body = m.spinner.View() + " " + accent.Render(string(s.State)) + "\n" + m.transfer.URL + "\n" + m.code + "\n" + dim.Render("Scan with your phone on the same Wi-Fi · Esc cancel · q quit")
		if s.Error != "" {
			body = lipgloss.NewStyle().Foreground(red).Render(s.Error) + "\n" + body
		}
		extraLines := m.messageHeight(m.notice) + m.messageHeight(s.HistoryError)
		if lipgloss.Width(m.code) > m.width || lipgloss.Height(centeredBlock(m.width, body))+extraLines > m.height {
			body = accent.Render(string(s.State)) + "\n\n" + m.transfer.URL + "\n\n" + dim.Render("Enlarge terminal to show QR · Esc cancel · q quit")
		}
	case server.Sending:
		pct := 0.0
		if s.Total > 0 {
			pct = min(1, float64(s.Bytes)/float64(s.Total))
		}
		body = accent.Render(fmt.Sprintf("%s Sending %.0f%%", iconSend, pct*100)) + "\n\n" + m.progress.View() + "\n" + fmt.Sprintf("%s / %s   ·   %.2f MB/s", bytes(s.Bytes), bytes(s.Total), s.Speed/1e6) + "\n\n" + dim.Render("Esc cancel · q quit")
	case server.Done:
		body = lipgloss.NewStyle().Foreground(green).Bold(true).Render("✓  Done") + "\n\n" + m.progress.ViewAs(1) + "\n" + fmt.Sprintf("%s sent · %.2f MB/s", bytes(s.Total), s.Speed/1e6)
	case server.Failed:
		body = lipgloss.NewStyle().Foreground(red).Bold(true).Render("✗  Failed") + "\n\n" + s.Error
	case server.Cancelled:
		body = lipgloss.NewStyle().Foreground(yellow).Bold(true).Render("○  Cancelled") + "\n\n" + s.Error
	}
	if m.notice != "" {
		body += "\n" + lipgloss.NewStyle().Foreground(yellow).Render(m.notice)
	}
	if s.HistoryError != "" {
		body += "\n" + lipgloss.NewStyle().Foreground(red).Render(s.HistoryError)
	}
	if s.Finished() {
		check := "[ ]"
		if m.keepSelection {
			check = "[✓]"
		}
		body += "\n\n" + accent.Render(check+" Keep selection (space)") + "\n\n" + dim.Render("Enter send more · Esc back · q quit")
	}
	return m.placeCentered(body, lipgloss.Center)
}
