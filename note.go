package main

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ArnabChatterjee20k/potter/components/search"
	"github.com/ArnabChatterjee20k/potter/importer"
	"github.com/ArnabChatterjee20k/potter/storage"

	tea "charm.land/bubbletea/v2"
)

const (
	autosaveDelay  = time.Second      // save the draft this long after typing stops
	flushInterval  = 30 * time.Second // and at least this often while typing nonstop
	maxNameRunes   = 100              // longest suggested file name, before ".md"
	untitledPrefix = "untitled-"
)

var errExists = errors.New("file already exists")

// note is the document being edited. Versions count edits, so we can tell
// what has reached the real file and the draft without comparing text.
type note struct {
	path    string // real file; "" until the note is first saved
	source  string // document this note was imported from (a PDF, ...), if any
	draft   string // draft file name inside the drafts dir
	version int    // goes up on every edit
	saved   int    // version last written to the real file
	drafted int    // version last written to the draft
}

func newNote() note {
	return note{draft: draftNameFor("")}
}

func (n note) dirty() bool      { return n.version > n.saved }
func (n note) needsDraft() bool { return n.dirty() && n.version > n.drafted }

func (n note) title() string {
	if n.path == "" && isURL(n.source) {
		return webName(n.source) + " (from web)"
	}
	if n.path == "" && n.source != "" {
		return filepath.Base(n.source) + " (imported)"
	}
	if n.path == "" {
		return "untitled"
	}
	return filepath.Base(n.path)
}

// draftNameFor gives each note a stable draft name: untitled notes get a
// timestamp, real files get their name plus a short hash of the full path
// (so two "todo.md" files in different folders don't share a draft).
func draftNameFor(path string) string {
	if path == "" {
		return untitledPrefix + time.Now().Format("20060102-150405") + ".md"
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		path = strings.ToLower(path) // their file names ignore case
	}
	sum := sha1.Sum([]byte(path))
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return fmt.Sprintf("%s-%x.md", base, sum[:4])
}

// suggestName turns the first sentence of the note into a file name:
// "# Shopping list. Eggs..." -> "shopping-list.md".
func suggestName(text string) string {
	var line string
	for l := range strings.SplitSeq(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			line = l
			break
		}
	}
	if i := strings.IndexAny(line, ".!?"); i >= 0 {
		line = line[:i]
	}
	words := strings.FieldsFunc(strings.ToLower(line), func(r rune) bool {
		// marks: vowel signs in scripts like Devanagari are part of the word
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	name := []rune(strings.Join(words, "-"))
	if len(name) > maxNameRunes {
		name = name[:maxNameRunes]
	}
	s := strings.Trim(string(name), "-")
	if s == "" {
		s = untitledPrefix + time.Now().Format("20060102-150405")
	}
	return s + ".md"
}

// withExt adds ".md" when the user typed a name without an extension.
func withExt(name string) string {
	if filepath.Ext(name) == "" {
		return name + ".md"
	}
	return name
}

// ---- opening ----

type loaded struct {
	note      note
	text      string
	imported  bool // text was converted from a document (note.source)
	isNew     bool // the file doesn't exist yet
	recovered bool // unsaved changes were restored from the draft
}

// loadNote opens a real file (path) or, for a never-saved note, its draft.
// If a draft is newer than the real file, the draft wins: the last session
// ended without saving.
func loadNote(notes, drafts *storage.Local, path, draft string) (loaded, error) {
	if path == "" { // untitled note: the draft is all there is
		text, err := drafts.Load(draft)
		if err != nil {
			return loaded{}, err
		}
		return loaded{note: note{draft: draft, version: 1, drafted: 1}, text: text}, nil
	}

	// PDFs and Word files become a new note holding their text; the original
	// is never written to.
	if importer.Supported(path) {
		text, err := importer.ToMarkdown(path)
		if err != nil {
			return loaded{}, err
		}
		n := newNote()
		n.source = path
		return loaded{note: n, text: text, imported: true}, nil
	}

	l := loaded{note: note{path: path, draft: draftNameFor(path)}}
	fileInfo, err := notes.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		l.isNew = true
	case err != nil:
		return loaded{}, err
	default:
		if l.text, err = notes.Load(path); err != nil {
			return loaded{}, err
		}
		if looksBinary(l.text) {
			// Editing it as text and saving would destroy the file.
			return loaded{}, fmt.Errorf("can't open %s: not a UTF-8 text file", filepath.Base(path))
		}
	}

	draftInfo, err := drafts.Stat(l.note.draft)
	if err != nil {
		return l, nil // no draft: nothing to recover
	}
	if l.isNew || draftInfo.ModTime().After(fileInfo.ModTime()) {
		text, err := drafts.Load(l.note.draft)
		if err != nil {
			return loaded{}, err
		}
		l.text, l.recovered = text, true
		l.note.version, l.note.drafted = 1, 1 // unsaved compared with the real file
		return l, nil
	}
	_ = drafts.Remove(l.note.draft) // older than the file: stale, drop it
	return l, nil
}

// looksBinary reports whether text is a binary file (an image, a program)
// rather than UTF-8 text: it has a NUL byte or invalid UTF-8 near the start.
func looksBinary(text string) bool {
	head := text
	if len(head) > 8000 {
		head = head[:8000]
		// a character cut in half at the 8000-byte mark doesn't count
		for i := 0; i < 3 && !utf8.ValidString(head); i++ {
			head = head[:len(head)-1]
		}
	}
	return strings.ContainsRune(head, 0) || !utf8.ValidString(head)
}

// importedName suggests a note name for an imported document: report.pdf
// becomes report.md.
func importedName(source string) string {
	base := filepath.Base(source)
	if isURL(source) {
		// a downloaded file keeps its name (data.json stays data.json),
		// except documents converted to markdown and names without a type
		base = webName(source)
		if !importer.Supported(base) && filepath.Ext(base) != "" {
			return base
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base)) + ".md"
}

// ---- messages from background work ----

type autosaveTickMsg struct{ version int }
type flushTickMsg struct{}

type draftSavedMsg struct {
	draft   string
	version int
	err     error
}

type savedMsg struct {
	path    string
	draft   string // draft of the note that was saved, to match it on return
	version int
	err     error
}

type openedMsg struct {
	loaded loaded
	err    error
}

type listedMsg struct {
	items []search.Item
	err   error
}

// ---- commands (they run in the background, never in Update) ----

func autosaveAfter(version int) tea.Cmd {
	return tea.Tick(autosaveDelay, func(time.Time) tea.Msg { return autosaveTickMsg{version} })
}

func flushEvery() tea.Cmd {
	return tea.Tick(flushInterval, func(time.Time) tea.Msg { return flushTickMsg{} })
}

func saveDraftCmd(drafts *storage.Local, draft, text string, version int) tea.Cmd {
	return func() tea.Msg {
		return draftSavedMsg{draft: draft, version: version, err: drafts.Save(draft, text)}
	}
}

func removeDraftCmd(drafts *storage.Local, draft string) tea.Cmd {
	return func() tea.Msg {
		_ = drafts.Remove(draft) // already gone is fine
		return nil
	}
}

// saveCmd writes the real file, then drops the draft it replaces.
// With overwrite false it refuses to replace an existing file (save-as).
func saveCmd(notes, drafts *storage.Local, path, oldDraft, text string, version int, overwrite bool) tea.Cmd {
	return func() tea.Msg {
		msg := savedMsg{path: path, draft: oldDraft, version: version}
		if !overwrite {
			if _, err := notes.Stat(path); err == nil {
				msg.err = errExists
				return msg
			}
		}
		if msg.err = notes.Save(path, text); msg.err != nil {
			return msg
		}
		_ = drafts.Remove(oldDraft) // the real file is now up to date
		return msg
	}
}

func openCmd(notes, drafts *storage.Local, path, draft string) tea.Cmd {
	return func() tea.Msg {
		l, err := loadNote(notes, drafts, path, draft)
		return openedMsg{loaded: l, err: err}
	}
}

// listCmd collects saved notes and never-saved drafts for the search tab.
func listCmd(notes, drafts *storage.Local) tea.Cmd {
	return func() tea.Msg {
		type entry struct {
			item search.Item
			mod  time.Time
		}
		var entries []entry
		files, err := notes.List("*") // every file, not just .md
		if err != nil {
			return listedMsg{err: err}
		}
		for _, f := range files {
			if !isNoteFile(notes, f) {
				continue
			}
			mod := modTime(notes, f)
			entries = append(entries, entry{search.Item{
				Name: filepath.Base(f), Detail: mod.Format("2006-01-02 15:04"), Path: f,
			}, mod})
		}

		untitled, err := drafts.List(untitledPrefix + "*")
		if err != nil {
			return listedMsg{err: err}
		}
		for _, d := range untitled {
			mod := modTime(drafts, d)
			name := filepath.Base(d)
			entries = append(entries, entry{search.Item{
				Name: name, Detail: "unsaved draft · " + mod.Format("2006-01-02 15:04"), Draft: name,
			}, mod})
		}

		// most recently changed first
		slices.SortFunc(entries, func(a, b entry) int { return b.mod.Compare(a.mod) })
		items := make([]search.Item, len(entries))
		for i, e := range entries {
			items[i] = e.item
		}
		return listedMsg{items: items}
	}
}

// isNoteFile skips folders and hidden files (like .potter-*.tmp left by an
// interrupted save), which "*" would otherwise match.
func isNoteFile(s *storage.Local, path string) bool {
	if strings.HasPrefix(filepath.Base(path), ".") {
		return false
	}
	info, err := s.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func modTime(s *storage.Local, path string) time.Time {
	info, err := s.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
