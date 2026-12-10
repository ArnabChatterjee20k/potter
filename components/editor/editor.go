package editor

import (
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
)

type Model struct {
	textarea textarea.Model
}

func InitialModel() Model {
	ta := textarea.New()
	ta.Placeholder = "Potter.....l."
	ta.Focus()

	ta.Prompt = "┃ "
	ta.CharLimit = 280
	ta.SetWidth(40)
	ta.SetHeight(5)
	return Model{textarea: ta}
}

func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			if m.textarea.Focused() {
				m.textarea.Blur()
			}
		case "ctrl+c":
			return m, tea.Quit
		default:
			if !m.textarea.Focused() {
				cmd = m.textarea.Focus()
				cmds = append(cmds, cmd)
			}
		}
	}
	m.textarea, cmd = m.textarea.Update(msg)
	cmds = append(cmds, cmd)
	return m, tea.Batch(cmds...)
}

func (m Model) View() tea.View {
	return tea.NewView(m.textarea.View())
}

func (m Model) GetValue() string {
	return m.textarea.Value()
}
