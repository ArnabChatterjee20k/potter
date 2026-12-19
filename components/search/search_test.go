package search

import (
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The list must show every item as soon as it opens, before anything is typed.
func TestStartShowsAllItems(t *testing.T) {
	m := New()
	m.SetSize(60, 20)
	cmd := m.Start([]Item{{Name: "alpha.md"}, {Name: "beta.md"}})

	// Run the filter pass the way Bubble Tea would, and feed its result back.
	if cmd == nil {
		t.Fatal("Start returned no cmd, so the filtered list is never filled")
	}
	m, _ = m.Update(cmd())

	view := m.View()
	for _, name := range []string{"alpha.md", "beta.md"} {
		if !strings.Contains(view, name) {
			t.Fatalf("%s not shown before typing:\n%s", name, view)
		}
	}
}

func TestArrowsMoveWhileFiltering(t *testing.T) {
	m := New()
	m.SetSize(60, 20)
	m, _ = m.Update(m.Start([]Item{{Name: "a.md"}, {Name: "b.md"}, {Name: "c.md"}})())

	press := func(key string) {
		t.Helper()
		var k tea.KeyPressMsg
		switch key {
		case "down":
			k = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			k = tea.KeyPressMsg{Code: tea.KeyUp}
		}
		m, _ = m.Update(k)
	}
	selected := func() string { return m.list.SelectedItem().(Item).Name }

	press("down") // one press must move: no "accept filter" step first
	if got := selected(); got != "b.md" {
		t.Fatalf("after down: selected %q, want b.md", got)
	}
	press("down")
	press("up")
	if got := selected(); got != "b.md" {
		t.Fatalf("after down, up: selected %q, want b.md", got)
	}
	if m.list.FilterState() != list.Filtering {
		t.Fatal("moving left filter mode; typing would no longer filter")
	}
}

// The selected row must be drawn highlighted (with the left bar) while typing,
// otherwise moving looks like it does nothing.
func TestSelectionVisibleWhileFiltering(t *testing.T) {
	m := New()
	m.SetSize(60, 20)
	m, _ = m.Update(m.Start([]Item{{Name: "a.md"}, {Name: "b.md"}})())
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
		if strings.Contains(line, "b.md") {
			if !strings.Contains(line, "│") {
				t.Fatalf("selected row not highlighted: %q", line)
			}
			return
		}
	}
	t.Fatal("b.md not shown")
}
