package search

import (
	"github.com/ArnabChatterjee20k/potter/messages"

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
	l := list.New(nil, newDelegate(), 0, 0)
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
	// Enter filter mode BEFORE setting items: in Filtering state the list only
	// shows filtered results, and SetItems only runs a filter pass (which, with an
	// empty filter, returns every item) when it's already filtering.
	m.list.SetFilterState(list.Filtering)
	return m.list.SetItems(listItems)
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

		// Move through the list without leaving filter mode. (The list's own
		// up/down only "accept" the filter while typing, so the first press
		// wouldn't move.) Letters like j/k still go to the filter box.
		case "up", "ctrl+up":
			m.list.CursorUp()
			return m, nil
		case "down", "ctrl+down", "tab":
			m.list.CursorDown()
			return m, nil
		case "shift+tab":
			m.list.CursorUp()
			return m, nil
		case "pgup":
			m.list.PrevPage()
			return m, nil
		case "pgdown":
			m.list.NextPage()
			return m, nil
		case "ctrl+home":
			m.list.GoToStart()
			return m, nil
		case "ctrl+end":
			m.list.GoToEnd()
			return m, nil
		}
		// In case something else made the list leave filter mode,
		// typing goes back to filtering instead of triggering list shortcuts.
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
