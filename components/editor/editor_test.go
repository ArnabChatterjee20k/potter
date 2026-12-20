package editor

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// typeText sends each character as a key press, like typing quickly.
func typeText(m Model, s string) Model {
	for _, r := range s {
		var k tea.KeyPressMsg
		if r == '\n' {
			k = tea.KeyPressMsg{Code: tea.KeyEnter}
		} else {
			k = tea.KeyPressMsg{Code: r, Text: string(r)}
		}
		m, _ = m.Update(k)
	}
	return m
}

func pause(m Model) Model {
	m, _ = m.Update(SnapshotMsg{seq: m.seq})
	return m
}

func undo(t *testing.T, m *Model, want string) {
	t.Helper()
	if !m.Undo() {
		t.Fatalf("undo refused, want %q", want)
	}
	if got := m.GetValue(); got != want {
		t.Fatalf("after undo: %q, want %q", got, want)
	}
}

func redo(t *testing.T, m *Model, want string) {
	t.Helper()
	if !m.Redo() {
		t.Fatalf("redo refused, want %q", want)
	}
	if got := m.GetValue(); got != want {
		t.Fatalf("after redo: %q, want %q", got, want)
	}
}

func TestUndoByWord(t *testing.T) {
	m := typeText(InitialModel(), "hello big world")
	undo(t, &m, "hello big ")
	undo(t, &m, "hello ")
	undo(t, &m, "")
	if m.Undo() {
		t.Fatal("undo past the start")
	}
	redo(t, &m, "hello ")
	redo(t, &m, "hello big ")
	redo(t, &m, "hello big world")
	if m.Redo() {
		t.Fatal("redo past the end")
	}
}

func TestPauseKeepsPartWord(t *testing.T) {
	m := typeText(InitialModel(), "hel")
	m = pause(m)
	m = typeText(m, "lo")
	undo(t, &m, "hel")
	undo(t, &m, "")
}

func TestStalePauseIsIgnored(t *testing.T) {
	m := typeText(InitialModel(), "ab")
	stale := m.seq
	m = typeText(m, "c")
	m, _ = m.Update(SnapshotMsg{seq: stale}) // typing went on: no version
	undo(t, &m, "")
}

func TestTypingStartsPauseTimer(t *testing.T) {
	m := InitialModel()
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if cmd == nil {
		t.Fatal("typing should start a pause timer")
	}
}

func TestBigChangeIsItsOwnStep(t *testing.T) {
	m := typeText(InitialModel(), "abc")
	m, _ = m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}) // delete line before cursor
	if m.GetValue() != "" {
		t.Fatalf("ctrl+u: %q", m.GetValue())
	}
	undo(t, &m, "abc") // the text from before it was kept, though typing hadn't paused
	undo(t, &m, "")
}

func TestNewlineEndsWord(t *testing.T) {
	m := typeText(InitialModel(), "one\ntwo")
	undo(t, &m, "one\n")
}

func TestTypingAfterUndoDropsRedo(t *testing.T) {
	m := typeText(InitialModel(), "one two")
	undo(t, &m, "one ")
	m = typeText(m, "three")
	if m.Redo() {
		t.Fatal("redo should be gone after typing")
	}
	undo(t, &m, "one ")
}

func TestSetValueResetsHistory(t *testing.T) {
	m := typeText(InitialModel(), "old note ")
	m.SetValue("new note")
	if m.Undo() {
		t.Fatal("undo must not reach into the previous note")
	}
	m.GoTo(0, 8)
	m = typeText(m, " more")
	undo(t, &m, "new note ")
	undo(t, &m, "new note")
}

func TestInsertIsOneStep(t *testing.T) {
	m := typeText(InitialModel(), "ab")
	m.Insert("![](x.png)")
	undo(t, &m, "ab")
	redo(t, &m, "ab![](x.png)")
}

func TestUndoPutsCursorAtChange(t *testing.T) {
	m := typeText(InitialModel(), "line one\nline two ")
	m = typeText(m, "extra")
	undo(t, &m, "line one\nline two ")
	if row, col := m.Cursor(); row != 1 || col != 9 {
		t.Fatalf("cursor at %d:%d, want 1:9", row, col)
	}
}

func TestChangedRunes(t *testing.T) {
	for _, c := range []struct {
		a, b string
		n    int
	}{
		{"abc", "abxc", 1}, {"abc", "ac", 1}, {"abc", "", 3}, {"héllo", "hello", 1}, {"aaa", "aaaa", 1},
	} {
		if got := changedRunes(c.a, c.b); got != c.n {
			t.Errorf("changedRunes(%q, %q) = %d, want %d", c.a, c.b, got, c.n)
		}
	}
}
