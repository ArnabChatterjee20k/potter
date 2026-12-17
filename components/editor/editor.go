package editor

import (
	"potter/messages"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
)

type Model struct {
	textarea textarea.Model
}

func InitialModel() Model {
	ta := textarea.New()
	ta.Placeholder = "Potter....."
	ta.Prompt = "┃ "
	ta.CharLimit = 0 // no limit
	ta.SetWidth(40)  // real size is set by the root on WindowSizeMsg
	ta.SetHeight(5)
	ta.Focus()
	return Model{textarea: ta}
}

func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	// esc leaves the editor: tell the root, don't pass it to the textarea
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
		return m, messages.Send(messages.FocusCommandMsg{})
	}
	var cmd tea.Cmd
	m.textarea, cmd = m.textarea.Update(msg)
	return m, cmd
}

func (m Model) View() string {
	return m.textarea.View()
}

func (m Model) GetValue() string {
	return m.textarea.Value()
}

// SetValue replaces the text (when opening a note) and puts the cursor at the top.
func (m *Model) SetValue(s string) {
	m.textarea.SetValue(s)
	m.textarea.MoveToBegin()
}

func (m *Model) Blur() {
	m.textarea.Blur()
}

func (m *Model) Focus() tea.Cmd {
	return m.textarea.Focus()
}

func (m *Model) SetSize(w, h int) {
	m.textarea.SetWidth(w)
	m.textarea.SetHeight(h)
}
