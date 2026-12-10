package main

import (
	"log"
	"potter/components/editor"
	"potter/components/preview"

	tea "charm.land/bubbletea/v2"
)

type MODE int

const (
	PREVIEW MODE = iota
	EDITOR
)

type model struct {
	editor  editor.Model
	preview preview.Model
	mode    MODE
}

func initialModel() model {
	return model{editor: editor.InitialModel(), preview: preview.InitialModel()}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.editor.Init(), m.preview.Init())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	// var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+p":
			m.mode = PREVIEW
			m.preview.SetContent(m.editor.GetValue())
		case "esc":
			m.mode = EDITOR
			m.editor.Update(msg)
		default:
			m.mode = EDITOR
			m.editor.Update(msg)
		}
	}

	return m, tea.Batch(cmds...)
}

func (m model) View() tea.View {
	switch m.mode {
	case PREVIEW:
		return m.preview.View()
	case EDITOR:
		return m.editor.View()
	default:
		return m.editor.View()
	}
}

func main() {
	p := tea.NewProgram(initialModel())
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
