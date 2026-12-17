package preview

import (
	"potter/messages"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
)

type Model struct {
	rendered string
}

func InitialModel() Model {
	return Model{}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
		return m, messages.Send(messages.FocusEditorMsg{})
	}
	return m, nil
}

func (m Model) View() string {
	return m.rendered
}

// Render once here (from the root's Update), not on every View.
func (m *Model) SetContent(markdown string) {
	out, err := glamour.Render(markdown, "dark")
	if err != nil {
		out = err.Error()
	}
	m.rendered = out
}
