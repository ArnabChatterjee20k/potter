package commandBox

import (
	"strings"

	"potter/messages"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// Single-line input, so textinput instead of textarea.
type Model struct {
	input textinput.Model
}

func InitialModel() Model {
	ti := textinput.New()
	ti.Prompt = ":"
	ti.Placeholder = "p preview, q quit (esc to go back)"
	return Model{input: ti}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			return m, messages.ExecuteCommand("EDITOR")
		case "enter":
			// accept both "p" and "/p"
			cmd := strings.TrimPrefix(strings.TrimSpace(m.input.Value()), "/")
			m.input.Reset()
			return m, messages.ExecuteCommand(cmd)
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) View() string {
	return m.input.View()
}

func (m *Model) Blur() {
	m.input.Blur()
}

func (m *Model) Focus() tea.Cmd {
	m.input.Reset()
	return m.input.Focus()
}

func (m *Model) SetWidth(w int) {
	m.input.SetWidth(w)
}
