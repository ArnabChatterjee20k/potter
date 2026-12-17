package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"potter/storage"

	tea "charm.land/bubbletea/v2"
)

func stores(t *testing.T) (notes, drafts *storage.Local) {
	t.Helper()
	return &storage.Local{Dir: t.TempDir()}, &storage.Local{Dir: t.TempDir()}
}

func TestSuggestName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"# Shopping list. Eggs and milk", "shopping-list.md"},
		{"\n\n  Meeting notes: Q3 plan!\nmore", "meeting-notes-q3-plan.md"},
		{"Hello, World? yes", "hello-world.md"},
		{"नमस्ते दुनिया", "नमस्ते-दुनिया.md"}, // non-Latin letters are kept
		{`bad<>:"/\|*chars`, "bad-chars.md"},  // characters Windows forbids in names
		{"is it done? maybe", "is-it-done.md"},
	}
	for _, tt := range tests {
		if got := suggestName(tt.in); got != tt.want {
			t.Errorf("suggestName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}

	if got := suggestName("   \n\n"); !strings.HasPrefix(got, untitledPrefix) {
		t.Errorf("empty note should get an untitled name, got %q", got)
	}
	long := strings.Repeat("word ", 100)
	if got := []rune(strings.TrimSuffix(suggestName(long), ".md")); len(got) > maxNameRunes {
		t.Errorf("name has %d runes, want at most %d", len(got), maxNameRunes)
	}
}

func TestWithExt(t *testing.T) {
	for in, want := range map[string]string{"a": "a.md", "a.md": "a.md", "a.txt": "a.txt"} {
		if got := withExt(in); got != want {
			t.Errorf("withExt(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDraftNameFor(t *testing.T) {
	a := draftNameFor(`C:\one\todo.md`)
	b := draftNameFor(`C:\two\todo.md`)
	if a == b {
		t.Fatal("same file name in different folders must get different drafts")
	}
	if !strings.HasPrefix(a, "todo-") || !strings.HasSuffix(a, ".md") {
		t.Fatalf("draft name %q should look like todo-<hash>.md", a)
	}
	if draftNameFor(`C:\One\TODO.md`) != draftNameFor(`c:\one\todo.md`) {
		t.Fatal("draft name should ignore path case (Windows)")
	}
	if !strings.HasPrefix(draftNameFor(""), untitledPrefix) {
		t.Fatal("new notes should get an untitled draft")
	}
}

func TestLoadNote(t *testing.T) {
	t.Run("existing file, no draft", func(t *testing.T) {
		notes, drafts := stores(t)
		path := notes.Path("a.md")
		must(t, notes.Save(path, "saved"))

		l, err := loadNote(notes, drafts, path, "")
		must(t, err)
		if l.text != "saved" || l.recovered || l.isNew || l.note.dirty() {
			t.Fatalf("got %+v", l)
		}
	})

	t.Run("missing file is a new note", func(t *testing.T) {
		notes, drafts := stores(t)
		l, err := loadNote(notes, drafts, notes.Path("new.md"), "")
		must(t, err)
		if !l.isNew || l.text != "" {
			t.Fatalf("got %+v", l)
		}
	})

	t.Run("newer draft is recovered", func(t *testing.T) {
		notes, drafts := stores(t)
		path := notes.Path("a.md")
		must(t, notes.Save(path, "saved"))
		draft := draftNameFor(path)
		must(t, drafts.Save(draft, "unsaved edits"))
		touch(t, drafts.Path(draft), time.Now().Add(time.Minute))

		l, err := loadNote(notes, drafts, path, "")
		must(t, err)
		if l.text != "unsaved edits" || !l.recovered || !l.note.dirty() {
			t.Fatalf("got %+v", l)
		}
	})

	t.Run("older draft is stale and removed", func(t *testing.T) {
		notes, drafts := stores(t)
		path := notes.Path("a.md")
		must(t, notes.Save(path, "saved"))
		draft := draftNameFor(path)
		must(t, drafts.Save(draft, "old"))
		touch(t, drafts.Path(draft), time.Now().Add(-time.Hour))

		l, err := loadNote(notes, drafts, path, "")
		must(t, err)
		if l.text != "saved" || l.recovered {
			t.Fatalf("got %+v", l)
		}
		if _, err := drafts.Stat(draft); err == nil {
			t.Fatal("stale draft should have been removed")
		}
	})

	t.Run("untitled draft", func(t *testing.T) {
		notes, drafts := stores(t)
		must(t, drafts.Save("untitled-1.md", "scratch"))
		l, err := loadNote(notes, drafts, "", "untitled-1.md")
		must(t, err)
		if l.text != "scratch" || l.note.path != "" || !l.note.dirty() {
			t.Fatalf("got %+v", l)
		}
	})
}

func TestSaveCmd(t *testing.T) {
	notes, drafts := stores(t)
	must(t, drafts.Save("untitled-1.md", "text"))
	path := notes.Path("a.md")

	msg := saveCmd(notes, drafts, path, "untitled-1.md", "text", 3, false)().(savedMsg)
	must(t, msg.err)
	if got, _ := notes.Load(path); got != "text" {
		t.Fatalf("file content = %q", got)
	}
	if _, err := drafts.Stat("untitled-1.md"); err == nil {
		t.Fatal("draft should be removed after saving")
	}

	// save-as must not overwrite an existing file
	msg = saveCmd(notes, drafts, path, "x.md", "other", 4, false)().(savedMsg)
	if msg.err != errExists {
		t.Fatalf("err = %v, want errExists", msg.err)
	}
	if got, _ := notes.Load(path); got != "text" {
		t.Fatal("existing file was overwritten")
	}
}

func TestListCmd(t *testing.T) {
	notes, drafts := stores(t)
	must(t, notes.Save("old.md", "a"))
	must(t, notes.Save("new.md", "b"))
	must(t, drafts.Save("untitled-1.md", "c"))
	must(t, notes.Save("todo.txt", "any extension is listed"))
	must(t, drafts.Save("a-1234abcd.md", "draft of a real file"))  // not listed
	must(t, os.Mkdir(notes.Path("subfolder"), 0o755))              // not listed
	must(t, os.WriteFile(notes.Path(".potter-1.tmp"), nil, 0o644)) // not listed
	touch(t, notes.Path("old.md"), time.Now().Add(-time.Hour))

	msg := listCmd(notes, drafts)().(listedMsg)
	must(t, msg.err)
	var names []string
	for _, it := range msg.items {
		names = append(names, it.Name)
	}
	if len(names) != 4 || names[3] != "old.md" {
		t.Fatalf("items = %v, want new.md, todo.txt, untitled-1.md and old.md last", names)
	}
}

// Typing changes the version and marks the note dirty; cursor moves don't.
func TestEditsAreTracked(t *testing.T) {
	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)

	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m := tm.(model)
	if m.note.version != 1 || !m.note.needsDraft() {
		t.Fatalf("version = %d, needsDraft = %v; want 1, true", m.note.version, m.note.needsDraft())
	}
}

// ctrl+s on a new note asks for a name, suggested from the first sentence.
func TestCtrlSAsksForName(t *testing.T) {
	notes, drafts := stores(t)
	m := initialModel(notes, drafts)
	m.editor.SetValue("Groceries for Sunday. Eggs")

	tm, _ := m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m = tm.(model)
	if m.mode != COMMAND || m.prompt != promptSaveAs {
		t.Fatalf("mode = %v, prompt = %v; want COMMAND, promptSaveAs", m.mode, m.prompt)
	}
	if !strings.Contains(m.command.View(), "groceries-for-sunday.md") {
		t.Fatalf("suggested name missing from prompt: %q", m.command.View())
	}
}

func TestFlushOnQuitWritesDraft(t *testing.T) {
	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})

	flushOnQuit(tm, tea.QuitMsg{})
	must(t, quitFlushErr)
	got, err := drafts.Load(tm.(model).note.draft)
	must(t, err)
	if got != "x" {
		t.Fatalf("draft = %q, want %q", got, "x")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func touch(t *testing.T, path string, at time.Time) {
	t.Helper()
	must(t, os.Chtimes(path, at, at))
}

func TestCtrlKToggles(t *testing.T) {
	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)
	ctrlK := tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}

	tm, _ = tm.Update(ctrlK)
	if tm.(model).mode != SEARCH {
		t.Fatalf("first ctrl+k: mode = %v, want SEARCH", tm.(model).mode)
	}
	tm, _ = tm.Update(ctrlK)
	if tm.(model).mode != EDITOR {
		t.Fatalf("second ctrl+k: mode = %v, want EDITOR", tm.(model).mode)
	}
}

func TestCtrlPToggles(t *testing.T) {
	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)
	ctrlP := tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}

	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	tm, _ = tm.Update(ctrlP)
	if tm.(model).mode != PREVIEW {
		t.Fatalf("first ctrl+p: mode = %v, want PREVIEW", tm.(model).mode)
	}
	tm, _ = tm.Update(ctrlP)
	m := tm.(model)
	if m.mode != EDITOR {
		t.Fatalf("second ctrl+p: mode = %v, want EDITOR", m.mode)
	}
	if m.editor.GetValue() != "x" {
		t.Fatalf("ctrl+p changed the text: %q", m.editor.GetValue())
	}
}
