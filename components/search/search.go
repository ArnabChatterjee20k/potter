package search

import (
	"potter/messages"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

// Item is one note in the list. Path is the real file, or empty for a
// never-saved note, in which case Draft names its draft.
type Item struct {
	Name   string
	Detail string
	Path   string
	Draft  string
}

func (i Item) Title() string       { return i.Name }
func (i Item) Description() string { return i.Detail }
func (i Item) FilterValue() string { return i.Name } // what fuzzy search matches against

// Model is the search tab: a list of notes with fuzzy filtering.
type Model struct {
	list list.Model
}

func New() Model {
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Notes"
	l.SetShowHelp(false)
	l.KeyMap.Quit.SetEnabled(false) // the list quits the app on q/esc by default
	return Model{list: l}
}

// Start fills the list and puts it straight into typing-to-filter mode.
func (m *Model) Start(items []Item) tea.Cmd {
	listItems := make([]list.Item, len(items))
	for i, it := range items {
		listItems[i] = it
	}
	m.list.ResetFilter()
	cmd := m.list.SetItems(listItems)
	m.list.SetFilterState(list.Filtering)
	return cmd
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			return m, messages.Send(messages.FocusEditorMsg{})
		case "enter":
			if it, ok := m.list.SelectedItem().(Item); ok {
				return m, messages.Send(messages.OpenMsg{Path: it.Path, Draft: it.Draft})
			}
			return m, nil
		}
		// After moving with the arrows the list leaves filter mode;
		// typing again should go back to filtering, not trigger list shortcuts.
		if k.Text != "" && m.list.FilterState() != list.Filtering {
			m.list.SetFilterState(list.Filtering)
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m Model) View() string {
	return m.list.View()
}

func (m *Model) SetSize(w, h int) {
	m.list.SetSize(w, h)
}
