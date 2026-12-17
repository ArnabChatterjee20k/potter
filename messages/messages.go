package messages

import tea "charm.land/bubbletea/v2"

// Send wraps a message in a Cmd, so a component's Update can return it.
func Send(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

// FocusCommandMsg: the editor wants to hand over to the command line (esc).
type FocusCommandMsg struct{}

// FocusEditorMsg: the command line, preview or search wants to go back to the editor (esc).
type FocusEditorMsg struct{}

// SubmitMsg: enter was pressed in the command line. Value is the raw text;
// the root decides whether it's a command or an answer (like a file name).
type SubmitMsg struct {
	Value string
}

// OpenMsg: the search list picked a note to open.
// Path is the real file; for a never-saved note it's empty and Draft names the draft.
type OpenMsg struct {
	Path  string
	Draft string
}
