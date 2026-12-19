package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"potter/components/commandBox"
	"potter/components/editor"
	"potter/components/preview"
	"potter/components/search"
	"potter/components/statusbar"
	"potter/debuglog"
	"potter/messages"
	"potter/storage"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type MODE int

const (
	EDITOR MODE = iota // zero value, so the app starts in the editor
	COMMAND
	PREVIEW
	SEARCH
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
	command commandBox.Model
	search  search.Model
	status  statusbar.Model
	mode    MODE
	prompt  prompt

	notes   *storage.Local // real files
	drafts  *storage.Local // autosaved drafts (cache)
	note    note
	retired string // draft name replaced by the last save; late writes to it are removed
}

func initialModel(notes, drafts *storage.Local) model {
	return model{
		editor:  editor.InitialModel(),
		preview: preview.InitialModel(),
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
	// 1. Global keys and app-level messages
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit // the draft is flushed in flushOnQuit
		case "ctrl+s":
			return m.startSave()
		case "ctrl+p": // toggles the preview
			if m.mode == PREVIEW {
				return m.backToEditor()
			}
			return m.startPreview()
		case "ctrl+k": // toggles the search tab
			if m.mode == SEARCH {
				return m.backToEditor()
			}
			return m.startSearch()
		}

	case tea.WindowSizeMsg:
		m.editor.SetSize(msg.Width, msg.Height-1) // 1 row for the command/status line
		m.search.SetSize(msg.Width, msg.Height-1)
		m.command.SetWidth(msg.Width)
		m.status.SetWidth(msg.Width)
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
	case PREVIEW:
		m.preview, cmd = m.preview.Update(msg)
	case SEARCH:
		m.search, cmd = m.search.Update(msg)
	}
	return m, cmd
}

func (m model) backToEditor() (tea.Model, tea.Cmd) {
	m.mode = EDITOR
	m.prompt = promptCommand
	m.command.Blur()
	return m, m.editor.Focus()
}

func (m model) startPreview() (tea.Model, tea.Cmd) {
	m.mode = PREVIEW
	m.prompt = promptCommand
	m.editor.Blur()
	m.command.Blur()
	m.preview.SetContent(m.editor.GetValue())
	return m, nil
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

	switch strings.TrimPrefix(value, "/") {
	case "p":
		return m.startPreview()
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

// ---- saving ----

// startSave: a note with a file saves straight away; a new note asks for a name.
func (m model) startSave() (tea.Model, tea.Cmd) {
	if m.note.path != "" {
		return m, saveCmd(m.notes, m.drafts, m.note.path, m.note.draft, m.editor.GetValue(), m.note.version, true)
	}
	m.mode = COMMAND
	m.prompt = promptSaveAs
	m.editor.Blur()
	return m, m.command.Ask("save as: ", suggestName(m.editor.GetValue()))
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
	switch m.mode {
	case PREVIEW:
		main = m.preview.View()
	case SEARCH:
		main = m.search.View()
	default: // EDITOR and COMMAND both show the editor
		main = m.editor.View()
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

	notes, drafts, err := setupDirs()
	if err != nil {
		log.Fatal(err)
	}
	m := initialModel(notes, drafts)

	// potter <filename> opens that file (relative to where you run it).
	if len(os.Args) > 1 {
		path, err := filepath.Abs(os.Args[1])
		if err != nil {
			log.Fatal(err)
		}
		l, err := loadNote(notes, drafts, path, "")
		if err != nil {
			log.Fatal(err)
		}
		m = m.apply(l)
	}

	p := tea.NewProgram(m, tea.WithFilter(flushOnQuit))
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
	if quitFlushErr != nil {
		fmt.Fprintln(os.Stderr, "potter: could not save draft on exit:", quitFlushErr)
		os.Exit(1)
	}
}
