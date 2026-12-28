package ui

type screen uint8

const (
	screenFiles screen = iota
	screenDashboard
	screenHistory
	screenReceive
	screenPreparing
	screenTransfer
	screenHelp
	screenUpdate
)

// The root is either Files or Dashboard. The current screen can be a nested
// view owned by the existing browser, transfer, history or update state.
func (m Model) currentScreen() screen {
	switch {
	case m.updatePopup():
		return screenUpdate
	case m.receive != nil:
		return screenReceive
	case m.starting:
		return screenPreparing
	case m.transfer != nil || m.result != nil:
		return screenTransfer
	case m.historyTab:
		return screenHistory
	case m.help:
		return screenHelp
	default:
		return m.root
	}
}

func (m *Model) openHistory() {
	m.historyTab = true
	m.history.message = ""
	m.history.refresh()
}
