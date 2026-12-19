package editor

import (
	"strings"

	"github.com/ArnabChatterjee20k/potter/messages"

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

// Cursor returns the cursor's row and column (in characters), for drawing it
// in the live preview.
func (m Model) Cursor() (row, col int) {
	return m.textarea.Line(), m.textarea.Column()
}

// GoTo moves the cursor to row/col (0-based; col in characters). Both are
// clamped to the text, and it returns where the cursor actually ended up.
func (m *Model) GoTo(row, col int) (gotRow, gotCol int) {
	ta := &m.textarea
	row = max(0, min(row, ta.LineCount()-1))

	ta.MoveToBegin()
	// CursorDown moves one screen row, so a long wrapped line takes several
	// steps; it also scrolls the view to follow the cursor.
	for ta.Line() < row {
		line, at := ta.Line(), ta.LineInfo()
		ta.CursorDown()
		if ta.Line() == line && ta.LineInfo() == at {
			break // can't move further
		}
	}
	ta.SetCursorColumn(max(0, col))
	return ta.Line(), ta.Column()
}

// Insert types s at the cursor, as if it had been typed.
func (m *Model) Insert(s string) {
	m.textarea.InsertString(s)
}

// CurrentLine is the text of the line the cursor is on.
func (m Model) CurrentLine() string {
	lines := strings.Split(m.textarea.Value(), "\n")
	if row := m.textarea.Line(); row < len(lines) {
		return lines[row]
	}
	return ""
}
