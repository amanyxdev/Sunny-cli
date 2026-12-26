package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"sunny/internal/netutil"
	"sunny/internal/qr"
	"sunny/internal/server"
	"sunny/internal/web"
)

type receiveState struct {
	folder, browserPath, url, code, message string
	expires                                 time.Time
	browserList                             list.Model
	picking, confirm, ended, showQR         bool
	session                                 *server.Receiver
	files                                   []server.UploadEvent
	scroll                                  int
}

type receiveEventMsg struct {
	session *server.Receiver
	event   server.UploadEvent
	ok      bool
}

type folderOpenedMsg struct{ err error }

func openFolder(path string) tea.Cmd {
	return func() tea.Msg {
		command := "xdg-open"
		if runtime.GOOS == "darwin" {
			command = "open"
		}
		return folderOpenedMsg{exec.Command(command, path).Run()}
	}
}

func waitReceive(session *server.Receiver) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-session.Events
		return receiveEventMsg{session, event, ok}
	}
}

func (m *Model) beginReceive() {
	home, err := os.UserHomeDir()
	m.receive = &receiveState{folder: filepath.Join(home, "Downloads", "ShareCLI"), browserPath: m.path, browserList: m.files}
	if err != nil {
		m.receive.folder = m.path
		m.receive.message = "Could not find home folder. Choose a save folder."
	}
}

func (m *Model) startReceive() tea.Cmd {
	r := m.receive
	ip, err := netutil.LANIP()
	if err != nil {
		r.message = err.Error()
		return nil
	}
	options := server.ReceiveOptions{Page: web.UploadPage(), History: m.history.store}
	if value := os.Getenv("SHARECLI_MAX_FILE_SIZE"); value != "" {
		options.MaxFileSize, err = strconv.ParseInt(value, 10, 64)
		if err != nil || options.MaxFileSize <= 0 {
			r.message = "SHARECLI_MAX_FILE_SIZE must be a positive number of bytes."
			return nil
		}
	}
	session, err := server.StartReceive(r.folder, ip, options)
	if err != nil {
		r.message = err.Error()
		return nil
	}
	url, expires := session.Pairing()
	code, err := qr.Render(url)
	if err != nil {
		session.Close()
		r.message = err.Error()
		return nil
	}
	r.session, r.url, r.code, r.expires, r.message = session, url, code, expires, ""
	if r.ended {
		r.showQR = true
	}
	r.ended = false
	r.folder = session.Folder
	return waitReceive(session)
}

func (m *Model) restoreBrowser() {
	r := m.receive
	r.picking = false
	m.path = r.browserPath
	m.files = r.browserList
	m.files.SetSize(max(10, m.leftWidth()-4), max(3, m.height-6))
	m.err = ""
}

func (m *Model) leaveReceive() {
	if m.receive.picking {
		m.restoreBrowser()
	}
	if m.receive.session != nil {
		m.receive.session.Close()
	}
	m.receive = nil
}

func (r receiveState) active() bool {
	for _, file := range r.files {
		if file.State == server.Receiving {
			return true
		}
	}
	return false
}

func (m *Model) receiveKey(key string) tea.Cmd {
	r := m.receive
	if r.confirm {
		switch key {
		case "y", "Y":
			m.leaveReceive()
		case "n", "N", "esc":
			r.confirm = false
		}
		return nil
	}
	if r.picking {
		if m.files.FilterState() == list.Filtering {
			return nil
		}
		switch key {
		case "esc":
			m.restoreBrowser()
		case "backspace":
			m.load(filepath.Dir(m.path))
		case "enter":
			if i, ok := m.files.SelectedItem().(item); ok && i.info.IsDir() {
				m.load(i.path)
			}
		case " ":
			r.folder = m.path
			r.message = ""
			m.restoreBrowser()
		}
		return nil
	}
	switch key {
	case "esc":
		if r.session != nil && !r.ended && (r.active() || r.session.Active()) {
			r.confirm = true
		} else {
			m.leaveReceive()
		}
	case "enter":
		if r.session == nil || r.ended {
			return m.startReceive()
		}
	case "f":
		if r.session == nil {
			r.picking = true
			m.files.SetSize(max(10, m.width*55/100-4), max(3, m.height-6))
			if info, err := os.Stat(r.folder); err == nil && info.IsDir() {
				m.load(r.folder)
			} else {
				m.load(r.browserPath)
			}
		}
	case "v":
		if r.session != nil && !r.ended {
			r.showQR = !r.showQR
		}
	case "o":
		return openFolder(r.folder)
	case "up", "k":
		r.scroll = max(0, r.scroll-1)
	case "down", "j":
		r.scroll = min(max(0, len(r.files)-1), r.scroll+1)
	}
	return nil
}

func (m Model) receiveView() string {
	r := m.receive
	var body string
	if r.picking {
		return m.tabs() + "\n" + dim.Render("  Choose save folder · "+m.path) + "\n" + m.files.View() + "\n" + dim.Render("Enter open folder · Space choose current · Backspace parent · Esc back") + "\n" + m.err
	}
	if r.session == nil {
		body = accent.Render(iconReceive+" RECEIVE FROM PHONE") + "\n\n" + dim.Render(iconFolder+" Save folder") + "\n" + r.folder + "\n\n" + dim.Render("Enter confirm · f choose folder · Esc back · q quit")
	} else if r.confirm {
		body = accent.Render("Stop receiving files?") + "\n\n" + dim.Render("Incomplete uploads will be removed.") + "\n\n" + dim.Render("y confirm · n / Esc continue")
	} else if r.showQR && !r.ended {
		body = accent.Render("Scan to receive files · "+r.countdown()) + "\n" + r.url + "\n" + r.code + "\n" + dim.Render("v progress · Esc stop · q quit")
		if lipgloss.Height(body) > m.height || lipgloss.Width(r.code) > m.width {
			body = accent.Render("Scan to receive files · "+r.countdown()) + "\n" + r.url + "\n" + dim.Render("Enlarge terminal to show QR · v progress")
		}
	} else {
		state := string(server.Waiting)
		var total int64
		var completed, failed int
		for _, file := range r.files {
			total += file.Bytes
			if file.State == server.Done {
				completed++
			}
			if file.State == server.Failed || file.State == server.Cancelled {
				failed++
			}
		}
		switch {
		case r.ended:
			state = "Session ended"
		case r.active():
			state = iconReceive + " " + string(server.Receiving)
		case completed > 0:
			state = "✓ Done"
		case failed > 0:
			state = "Upload failed · ready to retry"
		}
		stateStyle := accent
		if completed > 0 && !r.active() && !r.ended {
			stateStyle = lipgloss.NewStyle().Foreground(green).Bold(true)
		}
		if !r.ended {
			state += " · QR " + r.countdown()
		}
		body = stateStyle.Render(state)
		if !r.ended {
			body += "\n" + r.url
		}
		body += "\n" + dim.Render(r.folder)
		if len(r.files) > 0 {
			body += "\n" + fmt.Sprintf("%d files · %s  (%d saved, %d failed)", len(r.files), bytes(total), completed, failed)
		}
		footer := "\n" + dim.Render("Esc stop · o folder · v QR · ↑↓ scroll · q quit")
		if r.ended {
			footer = "\n" + dim.Render("Enter start new session · Esc back · o folder · q quit")
		}
		qrBody := body + "\n" + r.code
		qrHeight := lipgloss.Height(qrBody + footer)
		if len(r.files) == 0 && qrHeight > m.height {
			// The folder was confirmed on the previous screen. Keep the QR visible in a standard terminal.
			qrBody = stateStyle.Render(state) + "\n" + r.url + "\n" + r.code
			qrHeight = lipgloss.Height(qrBody + footer)
		}
		if r.message != "" {
			qrHeight++
		}
		if !r.ended && len(r.files) == 0 && lipgloss.Width(r.code) <= m.width && qrHeight <= m.height {
			body = qrBody
		} else if !r.ended && len(r.files) == 0 {
			body += "\n" + dim.Render("Enlarge terminal to show QR · or open URL")
		}
		if len(r.files) > 0 {
			// Reserve the same number of rows for every file so completion
			// cannot move the header or the next upload's progress.
			availableHeight := m.height - lipgloss.Height(body+footer) - 1
			if r.message != "" {
				availableHeight--
			}
			available := max(1, availableHeight/3)
			start := min(r.scroll, max(0, len(r.files)-available))
			for _, file := range r.files[start:min(len(r.files), start+available)] {
				name := lipgloss.NewStyle().MaxWidth(m.width - 2).Render(fileIcon(file.Name, false) + " " + file.Name)
				if file.State == server.Receiving {
					fraction := 0.0
					if file.Total > 0 {
						fraction = min(1, float64(file.Bytes)/float64(file.Total))
					}
					size := bytes(file.Bytes)
					if file.Total >= 0 {
						size += " / " + bytes(file.Total)
					}
					bar := m.progress
					bar.Width = min(30, m.width-8)
					body += "\n" + name + "\n" + bar.ViewAs(fraction) + "\n" + dim.Render(fmt.Sprintf("%s · %.2f MB/s", size, file.Speed/1e6))
				} else {
					status := string(file.State)
					if file.State == server.Done {
						status = lipgloss.NewStyle().Foreground(green).Render("✓ Saved")
					}
					body += "\n" + name + "\n" + dim.Render(bytes(file.Bytes)+" · ") + status + "\n"
				}
			}
			if available < len(r.files) {
				body += "\n" + dim.Render(fmt.Sprintf("Files %d–%d of %d", start+1, min(len(r.files), start+available), len(r.files)))
			}
		}
		body += footer
	}
	if r.message != "" {
		body += "\n" + lipgloss.NewStyle().Foreground(red).Render(r.message)
	}
	vertical := lipgloss.Center
	if r.session != nil && !r.confirm && !r.showQR && len(r.files) > 0 {
		vertical = lipgloss.Top
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, vertical, lipgloss.NewStyle().Width(m.width).MaxHeight(m.height).Align(lipgloss.Center).Render(strings.TrimSpace(body)))
}

func (r receiveState) countdown() string {
	seconds := max(0, int(time.Until(r.expires).Seconds()+0.999))
	return fmt.Sprintf("%02ds", seconds)
}

func (r *receiveState) refreshPairing() {
	if r.session == nil || r.ended {
		return
	}
	url, expires := r.session.Pairing()
	if url == "" || url == r.url {
		return
	}
	code, err := qr.Render(url)
	if err != nil {
		r.message = err.Error()
		return
	}
	r.url, r.expires, r.code = url, expires, code
}
