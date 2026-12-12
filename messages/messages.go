package messages

import tea "charm.land/bubbletea/v2"

type ExecuteMsg struct {
	Mode string
}

func ExecuteCommand(mode string) tea.Cmd {
	return func() tea.Msg {
		return ExecuteMsg{Mode: mode}
	}
}
