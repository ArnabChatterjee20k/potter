package editor

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ArnabChatterjee20k/potter/messages"
	"github.com/ArnabChatterjee20k/potter/timeline"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
)

// Undo history: a version is kept when a word is finished, around bigger
// changes (paste, delete word/line), and after a pause in typing.
const (
	historySize = 200
	typingPause = time.Second
)

type Model struct {
	textarea textarea.Model
	history  *timeline.Timeline
	seq      int // counts edits; a pause timer only fires if nothing came since
}

// SnapshotMsg is the end of a typing pause. The root must pass it to the
// editor whatever mode it's in.
type SnapshotMsg struct{ seq int }

func InitialModel() Model {
	ta := textarea.New()
	ta.Placeholder = "Potter....."
	ta.Prompt = "┃ "
	ta.CharLimit = 0 // no limit
	ta.SetWidth(40)  // real size is set by the root on WindowSizeMsg
	ta.SetHeight(5)
	ta.Focus()
	return Model{textarea: ta, history: timeline.NewTimeline(historySize, "")}
}

func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	// esc leaves the editor: tell the root, don't pass it to the textarea
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
		return m, messages.Send(messages.FocusCommandMsg{})
	}
	if s, ok := msg.(SnapshotMsg); ok {
		if s.seq == m.seq { // no typing since the timer started
			m.record()
		}
		return m, nil
	}

	before := m.textarea.Value()
	var cmd tea.Cmd
	m.textarea, cmd = m.textarea.Update(msg)
	after := m.textarea.Value()
	if after == before {
		return m, cmd
	}

	m.seq++
	r, at, single := inserted(before, after)
	switch {
	case single && unicode.IsSpace(r) && at > 0 && !endsInSpace(before[:at]):
		m.record() // a word was just finished
	case !single && changedRunes(before, after) > 1:
		// a paste or a bigger delete is a step of its own: keep the text
		// from before it too, even if typing hadn't paused yet
		m.recordText(before)
		m.record()
	default:
		seq := m.seq
		cmd = tea.Batch(cmd, tea.Tick(typingPause, func(time.Time) tea.Msg { return SnapshotMsg{seq: seq} }))
	}
	return m, cmd
}

// record keeps the current text as a version (if it's new).
func (m *Model) record() { m.recordText(m.textarea.Value()) }

func (m *Model) recordText(s string) {
	if s != m.history.Current() {
		m.history.Add(s)
	}
}

// Undo goes back one version, keeping anything typed since the last one so
// Redo can bring it back. It reports false when there's nothing to undo.
func (m *Model) Undo() bool {
	m.record()
	text, ok := m.history.Undo()
	if ok {
		m.show(text)
	}
	return ok
}

// Redo goes forward one version; false when there's nothing to redo.
func (m *Model) Redo() bool {
	m.record() // typing after an undo starts a new branch: nothing to redo
	text, ok := m.history.Redo()
	if ok {
		m.show(text)
	}
	return ok
}

// show puts a version in the editor with the cursor where it differs from
// what was there, so you see what changed.
func (m *Model) show(text string) {
	at := commonPrefix(m.textarea.Value(), text)
	m.seq++ // a pending pause timer is stale now
	m.textarea.SetValue(text)
	head := text[:at]
	row := strings.Count(head, "\n")
	col := utf8.RuneCountInString(head[strings.LastIndex(head, "\n")+1:])
	m.GoTo(row, col)
}

// inserted reports whether after is before with one rune added, and which
// rune at which byte offset.
func inserted(before, after string) (r rune, at int, ok bool) {
	if utf8.RuneCountInString(after) != utf8.RuneCountInString(before)+1 {
		return 0, 0, false
	}
	at = commonPrefix(before, after)
	r, size := utf8.DecodeRuneInString(after[at:])
	if after[:at]+after[at+size:] != before {
		return 0, 0, false
	}
	return r, at, true
}

// changedRunes is roughly how many characters an edit added or removed.
func changedRunes(before, after string) int {
	p := commonPrefix(before, after)
	b, a := before[p:], after[p:]
	for len(a) > 0 && len(b) > 0 {
		ra, sa := utf8.DecodeLastRuneInString(a)
		rb, sb := utf8.DecodeLastRuneInString(b)
		if ra != rb {
			break
		}
		a, b = a[:len(a)-sa], b[:len(b)-sb]
	}
	return max(utf8.RuneCountInString(a), utf8.RuneCountInString(b))
}

// commonPrefix is the byte length of the longest shared start, on a rune
// boundary.
func commonPrefix(a, b string) int {
	i := 0
	for i < len(a) && i < len(b) {
		ra, sa := utf8.DecodeRuneInString(a[i:])
		rb, _ := utf8.DecodeRuneInString(b[i:])
		if ra != rb {
			break
		}
		i += sa
	}
	return i
}

func endsInSpace(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return unicode.IsSpace(r)
}

func (m Model) View() string {
	return m.textarea.View()
}

func (m Model) GetValue() string {
	return m.textarea.Value()
}

// SetValue replaces the text (when opening a note) and puts the cursor at
// the top. The undo history starts over: it belongs to the note.
func (m *Model) SetValue(s string) {
	m.textarea.SetValue(s)
	m.textarea.MoveToBegin()
	m.history = timeline.NewTimeline(historySize, s)
	m.seq++
}

func (m *Model) Blur() {
	m.textarea.Blur()
}

func (m *Model) Focus() tea.Cmd {
	return m.textarea.Focus()
}

func (m *Model) SetSize(w, h int) {
	m.textarea.SetWidth(w)
	m.textarea.SetHeight(h)
}

// Cursor returns the cursor's row and column (in characters), for drawing it
// in the live preview.
func (m Model) Cursor() (row, col int) {
	return m.textarea.Line(), m.textarea.Column()
}

// GoTo moves the cursor to row/col (0-based; col in characters). Both are
// clamped to the text, and it returns where the cursor actually ended up.
func (m *Model) GoTo(row, col int) (gotRow, gotCol int) {
	ta := &m.textarea
	row = max(0, min(row, ta.LineCount()-1))

	ta.MoveToBegin()
	// CursorDown moves one screen row, so a long wrapped line takes several
	// steps; it also scrolls the view to follow the cursor.
	for ta.Line() < row {
		line, at := ta.Line(), ta.LineInfo()
		ta.CursorDown()
		if ta.Line() == line && ta.LineInfo() == at {
			break // can't move further
		}
	}
	ta.SetCursorColumn(max(0, col))
	return ta.Line(), ta.Column()
}

// Insert puts s at the cursor (a pasted image) as one undo step.
func (m *Model) Insert(s string) {
	m.record()
	m.textarea.InsertString(s)
	m.record()
	m.seq++
}

// CurrentLine is the text of the line the cursor is on.
func (m Model) CurrentLine() string {
	lines := strings.Split(m.textarea.Value(), "\n")
	if row := m.textarea.Line(); row < len(lines) {
		return lines[row]
	}
	return ""
}
