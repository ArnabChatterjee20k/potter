package preview

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
)

type Model struct {
	content string
}

func InitialModel() Model {
	return Model{content: ""}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, nil
}

func (m Model) View() tea.View {
	preview, err := glamour.Render(m.content, "dark")
	if err != nil {
		preview = err.Error()
	}
	v := tea.NewView(preview)
	return v
}

// to set from root level
func (m *Model) SetContent(content string) {
	m.content = content
}
