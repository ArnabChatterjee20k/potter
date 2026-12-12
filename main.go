package main

import (
	"log"
	"potter/components/commandBox"
	"potter/components/editor"
	"potter/components/preview"
	"potter/messages"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type MODE int

const (
	EDITOR MODE = iota // zero value, so the app starts in the editor
	COMMAND
	PREVIEW
)

type model struct {
	editor  editor.Model
	preview preview.Model
	command commandBox.Model
	mode    MODE
}

func initialModel() model {
	return model{
		editor:  editor.InitialModel(),
		preview: preview.InitialModel(),
		command: commandBox.InitialModel(),
		mode:    EDITOR,
	}
}

func (m model) Init() tea.Cmd {
	return m.editor.Init()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// 1. Global keys and app-level messages
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

	case tea.WindowSizeMsg:
		m.editor.SetSize(msg.Width, msg.Height-1) // 1 row for the command line
		m.command.SetWidth(msg.Width)
		return m, nil

	case messages.ExecuteMsg:
		return m.runCommand(msg.Mode)
	}

	// 2. Everything else goes to the active component
	var cmd tea.Cmd
	switch m.mode {
	case EDITOR:
		m.editor, cmd = m.editor.Update(msg)
	case COMMAND:
		m.command, cmd = m.command.Update(msg)
	case PREVIEW:
		m.preview, cmd = m.preview.Update(msg)
	}
	return m, cmd
}

// runCommand handles messages sent up by the components.
func (m model) runCommand(name string) (tea.Model, tea.Cmd) {
	switch name {
	case "COMMAND":
		m.mode = COMMAND
		m.editor.Blur()
		return m, m.command.Focus()
	case "EDITOR":
		m.mode = EDITOR
		m.command.Blur()
		return m, m.editor.Focus()
	case "p":
		m.mode = PREVIEW
		m.command.Blur()
		m.preview.SetContent(m.editor.GetValue())
		return m, nil
	case "q":
		return m, tea.Quit
	default: // unknown command: back to the editor
		m.mode = EDITOR
		m.command.Blur()
		return m, m.editor.Focus()
	}
}

func (m model) View() tea.View {
	var main string
	switch m.mode {
	case PREVIEW:
		main = m.preview.View()
	default: // EDITOR and COMMAND both show the editor
		main = m.editor.View()
	}

	screen := lipgloss.JoinVertical(lipgloss.Left,
		main,
		m.command.View(), // the command line, always at the bottom
	)

	v := tea.NewView(screen)
	v.AltScreen = true // full-screen mode, like vim
	return v
}

func main() {
	p := tea.NewProgram(initialModel())
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
