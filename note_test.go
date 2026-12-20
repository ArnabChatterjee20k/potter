package main

import (
	"archive/zip"
	"github.com/ArnabChatterjee20k/potter/components/preview"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ArnabChatterjee20k/potter/storage"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
	a := draftNameFor(filepath.FromSlash("/one/todo.md"))
	b := draftNameFor(filepath.FromSlash("/two/todo.md"))
	if a == b {
		t.Fatal("same file name in different folders must get different drafts")
	}
	if !strings.HasPrefix(a, "todo-") || !strings.HasSuffix(a, ".md") {
		t.Fatalf("draft name %q should look like todo-<hash>.md", a)
	}
	upper, lower := draftNameFor(filepath.FromSlash("/One/TODO.md")), draftNameFor(filepath.FromSlash("/one/todo.md"))
	switch runtime.GOOS {
	case "windows", "darwin": // file names ignore case
		if upper != lower {
			t.Fatal("draft name should ignore path case here")
		}
	default:
		if upper == lower {
			t.Fatal("TODO.md and todo.md are different files here")
		}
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
	typeX := tea.KeyPressMsg{Code: 'x', Text: "x"}

	tm, _ = tm.Update(typeX)
	tm, _ = tm.Update(ctrlP)
	if m := tm.(model); !m.raw || m.mode != EDITOR {
		t.Fatalf("first ctrl+p: raw=%v mode=%v, want raw view in EDITOR", m.raw, m.mode)
	}
	tm, _ = tm.Update(typeX) // typing still works in the raw view
	tm, _ = tm.Update(ctrlP)
	m := tm.(model)
	if m.raw || m.mode != EDITOR {
		t.Fatalf("second ctrl+p: raw=%v mode=%v, want the rendered view", m.raw, m.mode)
	}
	if m.editor.GetValue() != "xx" {
		t.Fatalf("text = %q, want %q", m.editor.GetValue(), "xx")
	}
}

// Typing in the rendered view must ask for a render of the new text.
func TestTypingRendersLive(t *testing.T) {
	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)
	var cmd tea.Cmd
	tm, cmd = tm.Update(tea.WindowSizeMsg{Width: 60, Height: 10})
	tm = feed(tm, cmd)

	for _, r := range "## Hi" {
		tm, cmd = tm.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		tm = feed(tm, cmd)
	}
	m := tm.(model)
	if got := m.preview.Plain(); !strings.Contains(got, "Hi"+preview.CursorMark) {
		t.Fatalf("live view doesn't show the typed text:\n%s", got)
	}
}

// feed runs cmd and delivers any preview render it produced, like Bubble Tea
// would. Timers (blink, autosave) don't finish in time and are skipped.
func feed(tm tea.Model, cmd tea.Cmd) tea.Model {
	if cmd == nil {
		return tm
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(200 * time.Millisecond):
		return tm
	}
	switch msg := msg.(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			tm = feed(tm, c)
		}
	case preview.RenderedMsg:
		var next tea.Cmd
		tm, next = tm.Update(msg)
		tm = feed(tm, next)
	}
	return tm
}

func TestParseGoto(t *testing.T) {
	tests := []struct {
		in         string
		line, char int
		ok         bool
	}{
		{"12", 12, 1, true},
		{"12:5", 12, 5, true},
		{"12,5", 12, 5, true},
		{"", 0, 0, false},
		{"0", 0, 0, false},
		{"3:0", 0, 0, false},
		{"a:1", 0, 0, false},
		{"3:", 0, 0, false},
		{"-1", 0, 0, false},
		{"1:2:3", 0, 0, false},
	}
	for _, tt := range tests {
		line, char, ok := parseGoto(tt.in)
		if line != tt.line || char != tt.char || ok != tt.ok {
			t.Errorf("parseGoto(%q) = %d, %d, %v; want %d, %d, %v", tt.in, line, char, ok, tt.line, tt.char, tt.ok)
		}
	}
}

func TestGotoCommand(t *testing.T) {
	notes, drafts := stores(t)
	m := initialModel(notes, drafts)
	m.editor.SetSize(20, 10) // narrow, so the long line wraps
	m.editor.SetValue("first\n" + strings.Repeat("long ", 10) + "\nthird line\nlast")

	for _, tt := range []struct {
		cmd      string
		row, col int
	}{
		{"goto 3:4", 2, 3},
		{"/goto 2", 1, 0},
		{"4:2", 3, 1},
		{"goto 1,1", 0, 0},
		{"goto 99:99", 3, 4}, // clamped to the last line's end
	} {
		tm, _ := m.submit(tt.cmd)
		got := tm.(model)
		if r, c := got.editor.Cursor(); r != tt.row || c != tt.col {
			t.Errorf("%q: cursor at %d:%d, want %d:%d", tt.cmd, r, c, tt.row, tt.col)
		}
		if got.mode != EDITOR {
			t.Errorf("%q: mode = %v, want EDITOR", tt.cmd, got.mode)
		}
	}

	tm, _ := m.submit("goto x")
	if got := tm.(model).status.View("", false); !strings.Contains(got, "usage") {
		t.Errorf("bad goto: status = %q, want a usage hint", got)
	}
}

func TestCmdWorksLikeCtrl(t *testing.T) {
	cmdK := tea.KeyPressMsg{Code: 'k', Mod: tea.ModSuper}
	if got := shortcut(cmdK); got != "ctrl+k" {
		t.Fatalf("shortcut(cmd+k) = %q, want ctrl+k", got)
	}

	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)
	tm, _ = tm.Update(cmdK)
	if tm.(model).mode != SEARCH {
		t.Fatalf("cmd+k: mode = %v, want SEARCH", tm.(model).mode)
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModSuper})
	if m := tm.(model); !m.raw {
		t.Fatal("cmd+p didn't switch to the raw view")
	}
}

func TestOpenDocxImportsIt(t *testing.T) {
	notes, drafts := stores(t)
	path := filepath.Join(notes.Dir, "report.docx")
	f, err := os.Create(path)
	must(t, err)
	z := zip.NewWriter(f)
	w, _ := z.Create("word/document.xml")
	w.Write([]byte(`<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>Hello doc</w:t></w:r></w:p></w:body></w:document>`))
	must(t, z.Close())
	f.Close()
	before, _ := os.ReadFile(path)

	l, err := loadNote(notes, drafts, path, "")
	must(t, err)
	if !l.imported || l.text != "Hello doc\n" {
		t.Fatalf("imported=%v text=%q", l.imported, l.text)
	}
	if l.note.path != "" || l.note.source != path {
		t.Fatalf("an import must be a new note (path %q, source %q)", l.note.path, l.note.source)
	}
	if got := l.note.title(); got != "report.docx (imported)" {
		t.Fatalf("title = %q", got)
	}

	// ctrl+s offers report.md, never the .docx itself
	m := initialModel(notes, drafts).apply(l)
	tm, cmd := m.startSave()
	if tm.(model).prompt != promptSaveAs || cmd == nil {
		t.Fatal("ctrl+s on an import should ask for a name")
	}
	if got := tm.(model).command.Value(); got != "report.md" {
		t.Fatalf("suggested name = %q, want report.md", got)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("the original document was changed")
	}
}

func TestOpenBinaryIsRefused(t *testing.T) {
	notes, drafts := stores(t)
	path := filepath.Join(notes.Dir, "image.png")
	must(t, os.WriteFile(path, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), 0o644))
	if _, err := loadNote(notes, drafts, path, ""); err == nil || !strings.Contains(err.Error(), "not a UTF-8 text file") {
		t.Fatalf("err = %v, want a refusal", err)
	}
}

func TestLooksBinary(t *testing.T) {
	long := strings.Repeat("a", 7999) + "é" + "rest" // é straddles the 8000-byte cut
	for text, want := range map[string]bool{
		"plain text\n":   false,
		"héllo ✓":        false,
		long:             false,
		"nul\x00inside":  true,
		"bad \xff utf-8": true,
		"":               false,
	} {
		if got := looksBinary(text); got != want {
			t.Errorf("looksBinary(%.20q) = %v, want %v", text, got, want)
		}
	}
}

func TestServeCommand(t *testing.T) {
	notes, drafts := stores(t)
	m := initialModel(notes, drafts)
	m.editor.SetValue("# served")

	tm, cmd := m.submit("serve")
	m = tm.(model)
	if m.server == nil || cmd == nil {
		t.Fatal("serve didn't start a server")
	}
	defer m.server.Close()
	if got := m.status.View("", false); !strings.Contains(got, m.server.URL) {
		t.Fatalf("status doesn't show the address: %q", got)
	}

	resp, err := http.Get(m.server.URL + "content")
	must(t, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "served") {
		t.Fatalf("page doesn't show the note: %s", body)
	}

	// typing updates it (through Update, like Bubble Tea delivers keys)
	var tmm tea.Model = m
	tmm, _ = tmm.Update(tea.KeyPressMsg{Code: '!', Text: "!"})
	resp, err = http.Get(m.server.URL + "content")
	must(t, err)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "!# served") { // SetValue leaves the cursor at the start
		t.Fatalf("page didn't follow the edit: %s", body)
	}

	tm, _ = tmm.(model).submit("serve stop")
	if tm.(model).server != nil {
		t.Fatal("serve stop left the server running")
	}
	if _, err := http.Get(m.server.URL); err == nil {
		t.Fatal("server still answering after serve stop")
	}
}

func TestInstructionPage(t *testing.T) {
	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 12})

	for _, cmd := range []string{"instruction", "/instruction", "help", "?"} {
		mm, _ := tm.(model).submit(cmd)
		m := mm.(model)
		if m.mode != HELP {
			t.Fatalf("%q: mode = %v, want HELP", cmd, m.mode)
		}
		screen := ansi.Strip(m.View().Content)
		if !strings.Contains(screen, "POTTER") || !strings.Contains(screen, "ctrl+s") {
			t.Fatalf("%q: help page not shown:\n%s", cmd, screen)
		}
	}

	mm, _ := tm.(model).submit("instruction")
	tm = mm
	// scroll to the end: the last section must come into view
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if screen := ansi.Strip(tm.View().Content); !strings.Contains(screen, "POTTER_DEBUG") {
		t.Fatalf("end didn't scroll to the bottom:\n%s", screen)
	}
	// typing on the help page must not edit the note
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if got := tm.(model).editor.GetValue(); got != "" {
		t.Fatalf("typed into the note from the help page: %q", got)
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if tm.(model).mode != EDITOR {
		t.Fatalf("esc: mode = %v, want EDITOR", tm.(model).mode)
	}
}

func TestUndoRedoKeysAndCommands(t *testing.T) {
	notes, drafts := stores(t)
	var tm tea.Model = initialModel(notes, drafts)
	for _, r := range "one two" {
		tm, _ = tm.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	m := tm.(model)
	if m.editor.GetValue() != "one " {
		t.Fatalf("ctrl+z: %q", m.editor.GetValue())
	}
	if !m.note.dirty() {
		t.Fatal("an undo is an edit: it should be autosaved")
	}

	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	if got := tm.(model).editor.GetValue(); got != "one two" {
		t.Fatalf("ctrl+y: %q", got)
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModSuper}) // cmd+z on a Mac
	if got := tm.(model).editor.GetValue(); got != "one " {
		t.Fatalf("cmd+z: %q", got)
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl | tea.ModShift})
	if got := tm.(model).editor.GetValue(); got != "one two" {
		t.Fatalf("ctrl+shift+z: %q", got)
	}

	tm, _ = tm.(model).submit("undo")
	if got := tm.(model).editor.GetValue(); got != "one " {
		t.Fatalf(":undo: %q", got)
	}
	tm, _ = tm.(model).submit("redo")
	if got := tm.(model).editor.GetValue(); got != "one two" {
		t.Fatalf(":redo: %q", got)
	}
	tm, _ = tm.(model).submit("redo")
	if got := tm.(model).status.View("", false); !strings.Contains(got, "nothing to redo") {
		t.Fatalf("status = %q", got)
	}
}
