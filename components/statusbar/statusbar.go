package statusbar

import (
	"charm.land/lipgloss/v2"
)

var (
	baseStyle  = lipgloss.NewStyle().Reverse(true)
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
)

// Model is the bottom line: note name, unsaved marker and the last message.
type Model struct {
	width   int
	message string
	isError bool
}

func New() Model { return Model{} }

func (m *Model) SetWidth(w int) { m.width = w }

func (m *Model) Info(s string)  { m.message, m.isError = s, false }
func (m *Model) Error(s string) { m.message, m.isError = s, true }
func (m *Model) Clear()         { m.message, m.isError = "", false }

func (m Model) View(name string, dirty bool) string {
	left := " " + name
	if dirty {
		left += " [+]"
	}
	left += " "

	msg := m.message
	if m.isError {
		msg = errorStyle.Render(msg)
	}

	line := baseStyle.Render(left) + " " + msg
	return lipgloss.NewStyle().MaxWidth(m.width).Render(line)
}
