package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/ArnabChatterjee20k/potter/components/commandBox"
	"github.com/ArnabChatterjee20k/potter/components/editor"
	"github.com/ArnabChatterjee20k/potter/components/preview"
	"github.com/ArnabChatterjee20k/potter/components/search"
	"github.com/ArnabChatterjee20k/potter/components/statusbar"
	"github.com/ArnabChatterjee20k/potter/debuglog"
	"github.com/ArnabChatterjee20k/potter/messages"
	"github.com/ArnabChatterjee20k/potter/ppt"
	"github.com/ArnabChatterjee20k/potter/serve"
	"github.com/ArnabChatterjee20k/potter/storage"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type MODE int

const (
	EDITOR MODE = iota // zero value, so the app starts in the editor
	COMMAND
	SEARCH
	HELP // the :instruction page
)

// What the command line is being used for right now.
type prompt int

const (
	promptCommand prompt = iota // a normal ":" command
	promptSaveAs                // asking for a file name
)

type model struct {
	editor  editor.Model
	preview preview.Model
	help    preview.Model // the :instruction page
	height  int
	command commandBox.Model
	search  search.Model
	status  statusbar.Model
	mode    MODE
	prompt  prompt
	raw     bool // show the raw text instead of the live rendered view

	notes   *storage.Local // real files
	drafts  *storage.Local // autosaved drafts (cache)
	note    note
	retired string // draft name replaced by the last save; late writes to it are removed

	server *serve.Server // the browser view (:serve), or nil
}

func initialModel(notes, drafts *storage.Local) model {
	return model{
		editor:  editor.InitialModel(),
		preview: preview.InitialModel(),
		help:    preview.InitialModel(),
		command: commandBox.InitialModel(),
		search:  search.New(),
		status:  statusbar.New(),
		mode:    EDITOR,
		notes:   notes,
		drafts:  drafts,
		note:    newNote(),
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.editor.Init(), flushEvery())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	tm, cmd := m.update(msg)
	mm := tm.(model)
	// Keep the live view in step with the editor, whatever just happened
	// (typing, cursor moves, opening a note, a resize). Show does nothing
	// if the text, cursor and width are unchanged.
	if !mm.raw && (mm.mode == EDITOR || mm.mode == COMMAND) {
		row, col := mm.editor.Cursor()
		if mm.mode == COMMAND {
			row = -1 // no cursor mark while typing a command
		}
		mm.preview.SetBase(mm.baseDir())
		cmd = tea.Batch(cmd, mm.preview.Show(mm.docName(), mm.editor.GetValue(), row, col))
	}
	if mm.server != nil { // the browser view follows along (no-op if unchanged)
		mm.server.Update(mm.docName(), mm.note.title(), mm.editor.GetValue(), mm.baseDir())
	}
	return mm, cmd
}

// baseDir is the folder the note's relative image paths start from: the
// note's folder, or for a note opened from the web, the URL's "folder".
func (m model) baseDir() string {
	switch {
	case m.note.path != "":
		return filepath.Dir(m.note.path)
	case isURL(m.note.source):
		return webDir(m.note.source)
	case m.note.source != "":
		return filepath.Dir(m.note.source)
	}
	return m.notes.Dir
}

// docName names the note for choosing how to show it (markdown, JSON, code):
// its file, or the file at the end of the URL it came from.
func (m model) docName() string {
	switch {
	case m.note.path != "":
		return m.note.path
	case isURL(m.note.source):
		return webName(m.note.source)
	}
	return "" // untitled, or imported from a document: markdown
}

func (m model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// 1. Global keys and app-level messages
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch shortcut(msg) {
		case "ctrl+c":
			return m, tea.Quit // the draft is flushed in flushOnQuit
		case "ctrl+s":
			return m.startSave()
		case "ctrl+p": // toggles between the live view and the raw text
			return m.toggleRaw()
		case "ctrl+z":
			if m.mode == EDITOR {
				return m.undo()
			}
		case "ctrl+y", "ctrl+shift+z":
			if m.mode == EDITOR {
				return m.redo()
			}
		case "ctrl+v", "alt+v": // an image on the clipboard; otherwise ctrl+v pastes text
			if m.mode == EDITOR {
				return m, pasteImageCmd(m.baseDir(), shortcut(msg) == "ctrl+v")
			}
		case "ctrl+k": // toggles the search tab
			if m.mode == SEARCH {
				return m.backToEditor()
			}
			return m.startSearch()
		}

	case tea.WindowSizeMsg:
		m.editor.SetSize(msg.Width, msg.Height-1) // 1 row for the command/status line
		m.search.SetSize(msg.Width, msg.Height-1)
		m.preview.SetSize(msg.Width, msg.Height-1) // Update re-renders at the new width
		m.help.SetSize(msg.Width, msg.Height-1)
		m.height = msg.Height
		if m.mode == HELP {
			m.help.RenderNow("", helpText) // re-wrap to the new width
		}
		m.command.SetWidth(msg.Width)
		m.status.SetWidth(msg.Width)
		return m, nil

	case tea.ColorProfileMsg: // what colours Bubble Tea thinks the terminal shows
		debuglog.Printf("color profile: %s", msg.Profile)
		return m, nil

	case tea.BlurMsg: // terminal lost focus: flush the draft now
		return m, m.draftIfNeeded()

	// -- messages sent up by components --
	case messages.FocusCommandMsg:
		m.mode = COMMAND
		m.prompt = promptCommand
		m.editor.Blur()
		return m, m.command.Focus()
	case messages.FocusEditorMsg:
		if m.prompt == promptSaveAs {
			m.status.Info("save cancelled")
		}
		return m.backToEditor()
	case messages.SubmitMsg:
		return m.submit(strings.TrimSpace(msg.Value))
	case messages.OpenMsg:
		// Flush the current note's draft first, then open the new one.
		return m, tea.Sequence(m.draftIfNeeded(), openCmd(m.notes, m.drafts, msg.Path, msg.Draft))

	// -- results of background work --
	case autosaveTickMsg:
		if msg.version == m.note.version { // no typing since this tick was scheduled
			return m, m.draftIfNeeded()
		}
		return m, nil
	case flushTickMsg:
		return m, tea.Batch(m.draftIfNeeded(), flushEvery())
	case draftSavedMsg:
		return m.draftSaved(msg)
	case savedMsg:
		return m.saved(msg)
	case openedMsg:
		return m.opened(msg)
	case editor.SnapshotMsg: // a typing pause, whatever mode we're in now
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd

	case pastedMsg:
		return m.pasted(msg)

	case browserMsg:
		if msg.err != nil {
			m.status.Info("open " + msg.url + " in your browser")
		}
		return m, nil

	case preview.RenderedMsg: // a background render finished
		var cmd tea.Cmd
		m.preview, cmd = m.preview.Update(msg)
		return m, cmd
	case listedMsg:
		if msg.err != nil {
			m.status.Error("listing notes: " + msg.err.Error())
			return m.backToEditor()
		}
		return m, m.search.Start(msg.items)
	}

	// 2. Everything else goes to the active component
	var cmd tea.Cmd
	switch m.mode {
	case EDITOR:
		before := m.editor.GetValue()
		m.editor, cmd = m.editor.Update(msg)
		if m.editor.GetValue() != before { // a real edit, not cursor movement or blink
			m.note.version++
			m.status.Clear()
			cmd = tea.Batch(cmd, autosaveAfter(m.note.version))
		}
	case COMMAND:
		m.command, cmd = m.command.Update(msg)
	case SEARCH:
		m.search, cmd = m.search.Update(msg)
	case HELP:
		return m.helpUpdate(msg)
	}
	return m, cmd
}

// shortcut names a key press for the app's shortcuts. On a Mac, cmd works
// like ctrl: cmd+s saves, cmd+k searches. Terminals report cmd as "super"
// when they support the kitty keyboard protocol (kitty, Ghostty, WezTerm,
// iTerm2 with "CSI u" on); others keep cmd for themselves.
func shortcut(k tea.KeyPressMsg) string {
	s := k.String()
	if rest, ok := strings.CutPrefix(s, "super+"); ok {
		return "ctrl+" + rest
	}
	return s
}

func (m model) backToEditor() (tea.Model, tea.Cmd) {
	m.mode = EDITOR
	m.prompt = promptCommand
	m.command.Blur()
	return m, m.editor.Focus()
}

// toggleRaw switches between the live rendered view and the raw text.
// Typing works the same in both: the editor always gets the keys.
func (m model) toggleRaw() (tea.Model, tea.Cmd) {
	m.raw = !m.raw
	if m.raw {
		m.status.Info("raw text (ctrl+p for the rendered view)")
	} else {
		m.status.Clear()
	}
	return m.backToEditor()
}

// submit handles enter in the command line: a file name or a command.
func (m model) submit(value string) (tea.Model, tea.Cmd) {
	if m.prompt == promptSaveAs {
		if value == "" {
			m.status.Info("save cancelled")
			return m.backToEditor()
		}
		path := m.notes.Path(withExt(value))
		save := saveCmd(m.notes, m.drafts, path, m.note.draft, m.editor.GetValue(), m.note.version, false)
		mm, focus := m.backToEditor()
		return mm, tea.Batch(focus, save)
	}

	cmd := strings.TrimPrefix(value, "/")
	name, arg, _ := strings.Cut(cmd, " ")
	if isGotoArg(cmd) { // ":12" or ":12:5" works like goto
		name, arg = "goto", cmd
	}

	switch name {
	case "goto":
		return m.gotoCmd(strings.TrimSpace(arg))
	case "serve":
		return m.serveCmd(strings.TrimSpace(arg))
	case "open", "o", "e", "edit":
		return m.openCmd(strings.TrimSpace(arg))
	case "undo", "u":
		mm, focus := m.backToEditor()
		next, cmd := mm.(model).undo()
		return next, tea.Batch(focus, cmd)
	case "redo":
		mm, focus := m.backToEditor()
		next, cmd := mm.(model).redo()
		return next, tea.Batch(focus, cmd)
	case "paste": // an image from the clipboard
		mm, focus := m.backToEditor()
		return mm, tea.Batch(focus, pasteImageCmd(m.baseDir(), false))
	case "instruction", "instructions", "help", "?":
		return m.startHelp()
	case "p":
		return m.toggleRaw()
	case "w":
		return m.startSave()
	case "q":
		return m, tea.Quit
	case "":
		return m.backToEditor()
	default:
		m.status.Error("unknown command: " + value)
		return m.backToEditor()
	}
}

// gotoCmd handles "goto line[:char]" (1-based, like editors show them).
func (m model) gotoCmd(arg string) (tea.Model, tea.Cmd) {
	line, char, ok := parseGoto(arg)
	if !ok {
		m.status.Error("usage: goto line[:char], e.g. goto 12:5")
		return m.backToEditor()
	}
	row, col := m.editor.GoTo(line-1, char-1)
	m.status.Info(fmt.Sprintf("line %d, char %d", row+1, col+1))
	return m.backToEditor()
}

func (m model) undo() (tea.Model, tea.Cmd) {
	if !m.editor.Undo() {
		m.status.Info("nothing to undo")
		return m, nil
	}
	return m, m.edited()
}

func (m model) redo() (tea.Model, tea.Cmd) {
	if !m.editor.Redo() {
		m.status.Info("nothing to redo")
		return m, nil
	}
	return m, m.edited()
}

// openCmd opens a file or URL, saving the current note's draft first.
func (m model) openCmd(target string) (tea.Model, tea.Cmd) {
	if target == "" {
		m.status.Error("usage: open <file or http(s) URL>")
		return m.backToEditor()
	}
	if isURL(target) {
		m.status.Info("downloading " + target + " …")
	}
	mm, focus := m.backToEditor()
	return mm, tea.Batch(focus, tea.Sequence(m.draftIfNeeded(), openTargetCmd(m.notes, m.drafts, target)))
}

// serveCmd shows the note in the browser, live ("serve"), or stops that
// ("serve stop").
func (m model) serveCmd(arg string) (tea.Model, tea.Cmd) {
	switch arg {
	case "stop":
		if m.server == nil {
			m.status.Info("not serving")
		} else {
			m.server.Close()
			m.server = nil
			m.status.Info("stopped serving")
		}
		return m.backToEditor()
	case "":
	default:
		m.status.Error("usage: serve, or serve stop")
		return m.backToEditor()
	}

	if m.server == nil {
		s, err := serve.Start()
		if err != nil {
			m.status.Error("can't serve: " + err.Error())
			return m.backToEditor()
		}
		m.server = s
		m.server.Update(m.note.path, m.note.title(), m.editor.GetValue(), m.baseDir())
	}
	m.status.Info("live at " + m.server.URL + " (serve stop to end)")
	mm, focus := m.backToEditor()
	return mm, tea.Batch(focus, openBrowserCmd(m.server.URL))
}

type browserMsg struct {
	url string
	err error
}

func openBrowserCmd(url string) tea.Cmd {
	return func() tea.Msg { return browserMsg{url, serve.OpenBrowser(url)} }
}

// parseGoto reads "12", "12:5" or "12,5". The char defaults to 1.
func parseGoto(s string) (line, char int, ok bool) {
	if !isGotoArg(s) {
		return 0, 0, false
	}
	l, c, hasChar := strings.Cut(strings.ReplaceAll(s, ",", ":"), ":")
	line, err := strconv.Atoi(l)
	if err != nil || line < 1 {
		return 0, 0, false
	}
	char = 1
	if hasChar {
		char, err = strconv.Atoi(c)
		if err != nil || char < 1 {
			return 0, 0, false
		}
	}
	return line, char, true
}

// isGotoArg: digits, optionally followed by :digits or ,digits.
func isGotoArg(s string) bool {
	l, c, hasChar := strings.Cut(strings.ReplaceAll(s, ",", ":"), ":")
	digits := func(x string) bool {
		return x != "" && strings.Trim(x, "0123456789") == ""
	}
	return digits(l) && (!hasChar || digits(c))
}

// ---- saving ----

// startSave: a note with a file saves straight away; a new note asks for a name.
func (m model) startSave() (tea.Model, tea.Cmd) {
	if m.note.path != "" {
		return m, saveCmd(m.notes, m.drafts, m.note.path, m.note.draft, m.editor.GetValue(), m.note.version, true)
	}
	name := suggestName(m.editor.GetValue())
	if m.note.source != "" {
		name = importedName(m.note.source) // report.pdf → report.md
	}
	m.mode = COMMAND
	m.prompt = promptSaveAs
	m.editor.Blur()
	return m, m.command.Ask("save as: ", name)
}

func (m model) saved(msg savedMsg) (tea.Model, tea.Cmd) {
	if msg.draft != m.note.draft {
		// We switched notes while this save was running: just report it.
		if msg.err != nil {
			m.status.Error("save failed: " + msg.err.Error())
		} else {
			m.status.Info("saved " + msg.path)
		}
		return m, nil
	}
	if errors.Is(msg.err, errExists) {
		// Don't overwrite another note: ask again with the same name.
		m.status.Error(filepath.Base(msg.path) + " already exists, pick another name")
		m.mode = COMMAND
		m.prompt = promptSaveAs
		m.editor.Blur()
		return m, m.command.Ask("save as: ", filepath.Base(msg.path))
	}
	if msg.err != nil {
		m.status.Error("save failed: " + msg.err.Error())
		return m, nil
	}
	m.note.path = msg.path
	if newDraft := draftNameFor(msg.path); newDraft != m.note.draft {
		m.retired = m.note.draft // removed by saveCmd; see draftSaved
		m.note.draft = newDraft
	}
	m.note.saved = max(m.note.saved, msg.version)
	m.note.drafted = m.note.saved
	m.status.Info("saved " + msg.path)
	return m, nil
}

// draftIfNeeded returns a cmd that writes the draft, or nil if it's up to date.
func (m model) draftIfNeeded() tea.Cmd {
	if !m.note.needsDraft() {
		return nil
	}
	return saveDraftCmd(m.drafts, m.note.draft, m.editor.GetValue(), m.note.version)
}

func (m model) draftSaved(msg draftSavedMsg) (tea.Model, tea.Cmd) {
	if msg.draft == m.retired {
		// An autosave of the old (untitled) name finished after the note was
		// saved under a real name: that draft would linger as a duplicate.
		return m, removeDraftCmd(m.drafts, msg.draft)
	}
	if msg.draft != m.note.draft {
		return m, nil // belongs to a note we've since closed: keep its draft
	}
	if msg.err != nil {
		m.status.Error("autosave failed: " + msg.err.Error())
		return m, nil
	}
	m.note.drafted = max(m.note.drafted, msg.version)
	if msg.version <= m.note.saved {
		// A draft write finished after the real save: it's stale, drop it.
		return m, removeDraftCmd(m.drafts, msg.draft)
	}
	return m, nil
}

// ---- opening and searching ----

func (m model) startSearch() (tea.Model, tea.Cmd) {
	m.mode = SEARCH
	m.prompt = promptCommand
	m.editor.Blur()
	m.command.Blur()
	// Write the current note's draft first, so an untitled note you're in the
	// middle of shows up in the list (and the list shows its latest text's age).
	return m, tea.Sequence(m.draftIfNeeded(), listCmd(m.notes, m.drafts))
}

func (m model) opened(msg openedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.status.Error("open failed: " + msg.err.Error())
		return m.backToEditor()
	}
	m = m.apply(msg.loaded)
	return m.backToEditor()
}

// apply puts a loaded note into the editor.
func (m model) apply(l loaded) model {
	m.note = l.note
	m.editor.SetValue(l.text)
	switch {
	case l.imported && isURL(l.note.source):
		m.status.Info("opened from the web; ctrl+s saves a copy as " + importedName(l.note.source))
	case l.imported:
		m.status.Info("imported " + filepath.Base(l.note.source) + " as markdown; ctrl+s saves it as " + importedName(l.note.source))
	case l.recovered:
		m.status.Info("recovered unsaved changes from the last session (ctrl+s to keep them)")
	case l.isNew:
		m.status.Info("new file")
	default:
		m.status.Clear()
	}
	return m
}

// ---- view ----

func (m model) View() tea.View {
	var main string
	switch {
	case m.mode == SEARCH:
		main = m.search.View()
	case m.mode == HELP:
		main = m.help.View()
	case m.raw: // EDITOR and COMMAND
		main = m.editor.View()
	default:
		main = m.preview.View()
	}

	bottom := m.status.View(m.note.title(), m.note.dirty())
	if m.mode == COMMAND {
		bottom = m.command.View()
	}

	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, main, bottom))
	v.AltScreen = true   // full-screen mode, like vim
	v.ReportFocus = true // get tea.BlurMsg when the terminal loses focus
	return v
}

// ---- startup and shutdown ----

// quitFlushErr is reported after the TUI exits, when there's a terminal to print to.
var quitFlushErr error

// flushOnQuit sees every message before Update. On quit (ctrl+c, :q, or
// SIGTERM, which Bubble Tea turns into QuitMsg without calling Update) it
// writes the draft synchronously so nothing typed is lost.
func flushOnQuit(tm tea.Model, msg tea.Msg) tea.Msg {
	switch msg.(type) {
	case tea.QuitMsg, tea.InterruptMsg:
		if m, ok := tm.(model); ok && m.note.needsDraft() {
			quitFlushErr = m.drafts.Save(m.note.draft, m.editor.GetValue())
		}
	}
	return msg
}

// setupDirs creates the folders on first run: drafts in the user cache
// folder, notes in ~/potter.
func setupDirs() (notes, drafts *storage.Local, err error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, nil, err
	}
	home, err := os.Getwd()
	if err != nil {
		return nil, nil, err
	}
	notes = &storage.Local{Dir: home}
	drafts = &storage.Local{Dir: filepath.Join(cache, "potter", "drafts")}
	for _, d := range []string{notes.Dir, drafts.Dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, nil, err
		}
	}
	return notes, drafts, nil
}

func main() {
	stopLog, err := debuglog.Start()
	if err != nil {
		log.Fatal(err)
	}
	defer stopLog()

	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-v" || os.Args[1] == "version") {
		fmt.Println("potter", buildVersion())
		return
	}

	// potter ppt create|read <folder>
	if len(os.Args) > 1 && os.Args[1] == "ppt" {
		if err := ppt.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "potter:", err)
			os.Exit(1)
		}
		return
	}

	notes, drafts, err := setupDirs()
	if err != nil {
		log.Fatal(err)
	}
	m := initialModel(notes, drafts)

	// potter <file or URL> opens it (a file relative to where you run it).
	if len(os.Args) > 1 {
		l, err := openTarget(notes, drafts, os.Args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "potter:", err)
			os.Exit(1)
		}
		m = m.apply(l)
	}

	p := tea.NewProgram(m, tea.WithFilter(flushOnQuit))
	final, err := p.Run()
	if fm, ok := final.(model); ok && fm.server != nil {
		fm.server.Close()
	}
	if err != nil {
		log.Fatal(err)
	}
	if quitFlushErr != nil {
		fmt.Fprintln(os.Stderr, "potter: could not save draft on exit:", quitFlushErr)
		os.Exit(1)
	}
}

// version is set by release builds (-ldflags "-X main.version=v0.1.0").
var version string

// buildVersion is the release version, or the one go install recorded.
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
