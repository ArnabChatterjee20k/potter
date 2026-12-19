package commandBox

import (
	"github.com/ArnabChatterjee20k/potter/messages"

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
	ti.Placeholder = "instruction for help, open <file|url>, p, w, goto 12:5, paste, serve, q"
	return Model{input: ti}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			return m, messages.Send(messages.FocusEditorMsg{})
		case "enter":
			// send the raw text; the root decides if it's a command or an answer
			value := m.input.Value()
			m.input.Reset()
			return m, messages.Send(messages.SubmitMsg{Value: value})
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

// Focus opens the command line for a command (":").
func (m *Model) Focus() tea.Cmd {
	return m.Ask(":", "")
}

// Ask opens the command line as a question, e.g. Ask("save as: ", "my-note.md").
func (m *Model) Ask(prompt, value string) tea.Cmd {
	m.input.Prompt = prompt
	m.input.SetValue(value)
	m.input.CursorEnd()
	return m.input.Focus()
}

func (m *Model) SetWidth(w int) {
	m.input.SetWidth(w)
}

// Value is the text typed so far.
func (m Model) Value() string {
	return m.input.Value()
}
