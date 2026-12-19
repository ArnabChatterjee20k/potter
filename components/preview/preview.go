// Package preview shows the note rendered as markdown, live while you type.
// It never receives keys itself: the (hidden) editor does, and the root calls
// Show with the editor's text and cursor after every change.
package preview

import (
	"path/filepath"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/charmbracelet/x/ansi"
)

// CursorMark is drawn where the editor's cursor is.
const CursorMark = "▍"

const placeholder = "Start typing… markdown renders as you go. ctrl+p shows the raw text."

// RenderedMsg carries a finished background render. The root must pass it to
// Update whatever mode it's in.
type RenderedMsg struct {
	req   request
	lines []string
	err   error
}

// request is everything a render depends on; if it hasn't changed, the
// screen is already up to date.
type request struct {
	name     string // file name: decides markdown, JSON, CSV or code
	text     string
	row, col int
	width    int
	height   int    // images are scaled to fit it
	base     string // folder or URL relative images start from
	withMark bool
}

type Model struct {
	width, height int
	base          string // see SetBase

	want     request // latest thing asked for
	shown    request // what lines currently show
	inFlight bool    // a render is running; at most one at a time

	lines  []string
	offset int // first line on screen
}

func InitialModel() Model {
	return Model{}
}

// SetBase sets where relative image paths start: a folder, or an http(s)
// URL for a note opened from the web. Without it, the folder of the name
// passed to Show is used.
func (m *Model) SetBase(base string) { m.base = base }

// SetSize sets the area to draw in. The next Show re-renders at the new width.
func (m *Model) SetSize(width, height int) {
	m.width, m.height = width, height
	m.scrollTo(m.markLine())
}

// Show asks for a file's text to be displayed with the cursor at row/col (the
// editor's Line and Column). Pass row -1 to hide the cursor mark. It returns
// a cmd that renders in the background, or nil if nothing changed or a render
// is already running (that one will be followed up with the latest request).
// name is the file's name or path ("" for an untitled note): .json, .csv and
// code files are shown as such, everything else as markdown.
func (m *Model) Show(name, text string, row, col int) tea.Cmd {
	req := request{name: name, text: text, row: row, col: col, width: m.width, height: m.height, base: m.base, withMark: row >= 0}
	if req == m.want {
		return nil
	}
	m.want = req
	if m.inFlight {
		return nil
	}
	m.inFlight = true
	return renderCmd(req)
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	r, ok := msg.(RenderedMsg)
	if !ok {
		return m, nil
	}
	m.inFlight = false
	if r.err != nil {
		m.lines = []string{r.err.Error()}
	} else {
		m.lines = r.lines
	}
	m.shown = r.req
	m.scrollTo(m.markLine())

	// Typed more while that ran? Render the latest text now. (Showing the
	// slightly old result meanwhile beats showing nothing.)
	if m.want != m.shown {
		m.inFlight = true
		return m, renderCmd(m.want)
	}
	return m, nil
}

func (m Model) View() string {
	lines := m.lines
	if m.height > 0 {
		end := min(m.offset+m.height, len(lines))
		lines = lines[min(m.offset, end):end]
	}
	out := strings.Join(lines, "\n")
	if m.height > 0 {
		// fill the area so the status line stays at the bottom
		out = lipgloss.NewStyle().Height(m.height).Render(out)
	}
	return out
}

// RenderNow renders text right away instead of in the background, for
// fixed content like the help page. It starts at the top.
func (m *Model) RenderNow(name, text string) {
	req := request{name: name, text: text, width: m.width, height: m.height}
	lines, err := render(req)
	if err != nil {
		lines = []string{err.Error()}
	}
	m.lines, m.shown, m.want, m.offset = lines, req, req, 0
}

// Scroll moves the view by delta lines (negative = up), for documents shown
// without a cursor, like slides.
func (m *Model) Scroll(delta int) {
	m.offset += delta
	m.scrollTo(-1) // clamp to the content
}

// ResetScroll goes back to the top.
func (m *Model) ResetScroll() { m.offset = 0 }

// markLine finds the line with the cursor mark, or -1.
func (m Model) markLine() int {
	if !m.shown.withMark {
		return -1
	}
	for i, l := range m.lines {
		if strings.Contains(l, CursorMark) {
			return i
		}
	}
	return -1
}

// scrollTo moves the window just enough to keep line visible.
func (m *Model) scrollTo(line int) {
	if m.height <= 0 {
		return
	}
	if line >= 0 {
		if line < m.offset {
			m.offset = line
		} else if line >= m.offset+m.height {
			m.offset = line - m.height + 1
		}
	}
	m.offset = max(0, min(m.offset, len(m.lines)-m.height))
}

func renderCmd(req request) tea.Cmd {
	return func() tea.Msg {
		lines, err := render(req)
		return RenderedMsg{req: req, lines: lines, err: err}
	}
}

func render(req request) ([]string, error) {
	if strings.TrimSpace(req.text) == "" {
		dim := lipgloss.NewStyle().Faint(true)
		return []string{"", "  " + dim.Render(placeholder)}, nil
	}

	doc := toDocument(req.name, req.text)
	md := doc.markdown
	if req.withMark && doc.cursor {
		md = insertCursor(md, req.row+doc.rowOffset, req.col, doc.exact)
	}

	wrap := 80
	if req.width > 0 {
		wrap = req.width
	}
	// A new renderer per render: it's cheap (~20µs) and renders run in their
	// own goroutines, so they mustn't share one.
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(style),
		glamour.WithWordWrap(wrap),
		// true-colour code highlighting; Bubble Tea downgrades it
		// automatically on terminals that can't show it
		glamour.WithChromaFormatter("terminal16m"),
	)
	if err != nil {
		return nil, err
	}
	if doc.images { // markdown
		md = renderDiagrams(md, wrap)
	}
	if !doc.images {
		return renderMarkdown(r, md)
	}

	// Pictures on a line of their own are drawn by us; the markdown between
	// them by glamour, then the pieces are stacked.
	baseDir := req.base
	if baseDir == "" && req.name != "" {
		baseDir = filepath.Dir(req.name)
	}
	maxRows := maxImageRows
	if req.height > 0 {
		maxRows = max(4, min(maxRows, req.height-2)) // leave room for the caption
	}
	var lines []string
	for i, b := range splitImages(md) {
		var part []string
		if b.image != nil {
			part = renderImage(*b.image, baseDir, wrap, maxRows)
		} else {
			if part, err = renderMarkdown(r, b.markdown); err != nil {
				return nil, err
			}
			part = trimBlank(part)
		}
		if i == 0 {
			lines = append(lines, "") // glamour's usual top margin
		} else if len(part) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, part...)
	}
	return lines, nil
}

func renderMarkdown(r *glamour.TermRenderer, md string) ([]string, error) {
	out, err := r.Render(md)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimRight(out, "\n"), "\n"), nil
}

// trimBlank drops empty lines (ignoring colour codes and spaces) at both ends.
func trimBlank(lines []string) []string {
	blank := func(l string) bool { return strings.TrimSpace(ansi.Strip(l)) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// ---- style ----

// style is glamour's dark style with headings that stand out without the
// "##" markers. A terminal can't change font size, so levels are told apart
// by colour, background, underline and capitals instead.
var style = func() gansi.StyleConfig {
	s := styles.DarkStyleConfig
	yes := func() *bool { b := true; return &b }
	color := func(c string) *string { return &c }

	s.H1 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
		Prefix: " ", Suffix: " ", // pad the coloured bar
		Color: color("#ffffff"), BackgroundColor: color("#7d56f4"),
		Bold: yes(), Upper: yes(),
	}}
	s.H2 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
		Color: color("#ff79c6"), Bold: yes(), Underline: yes(),
	}}
	s.H3 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
		Color: color("#00afff"), Bold: yes(),
	}}
	s.H4 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
		Color: color("#5fd7af"), Bold: yes(),
	}}
	s.H5 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
		Color: color("#bcbcbc"), Bold: yes(),
	}}
	s.H6 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
		Color: color("#bcbcbc"), Italic: yes(),
	}}
	return s
}()

// ---- cursor mark ----

// Leading markdown syntax on a line: indent, headings, quotes, list bullets,
// numbered items and task boxes. The mark goes after it, or it would stop the
// line being a heading/list item while the cursor is at its start.
var linePrefix = regexp.MustCompile(`^\s*(?:(?:#{1,6}|>|[-*+]|\d+[.)])(?:\s+|$)|\[[ xX]\]\s*)*`)

// insertCursor puts CursorMark into markdown at row/col (in runes). Unless
// exact, it moves past leading markdown syntax (see linePrefix).
func insertCursor(md string, row, col int, exact bool) string {
	lines := strings.Split(md, "\n")
	if row < 0 || row >= len(lines) {
		return md
	}
	line := lines[row]

	// Don't touch lines where an extra character changes the meaning:
	// code fences (it would break the block) and rules like ---.
	if _, _, fence := openingFence(line); fence || isRule(line) {
		return md
	}

	runes := []rune(line)
	col = max(0, min(col, len(runes)))
	if p := len([]rune(linePrefix.FindString(line))); !exact && col < p {
		col = p
	}
	lines[row] = string(runes[:col]) + CursorMark + string(runes[col:])
	return strings.Join(lines, "\n")
}

// isRule reports whether line is a horizontal rule: 3+ of the same -, * or _
// (spaces allowed between them).
func isRule(line string) bool {
	s := strings.ReplaceAll(strings.TrimSpace(line), " ", "")
	if len(s) < 3 || !strings.ContainsRune("-*_", rune(s[0])) {
		return false
	}
	return strings.Count(s, s[:1]) == len(s)
}

// ---- code fences ----

// tagCodeFences adds a language to ``` blocks that don't name one, guessed
// from their contents, so they get highlighted too. Blocks it can't place
// are left as they are.
func tagCodeFences(md string) string {
	lines := strings.Split(md, "\n")
	for i := 0; i < len(lines); i++ {
		fence, info, ok := openingFence(lines[i])
		if !ok {
			continue
		}
		// find the closing fence
		end := -1
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(strings.TrimSpace(lines[j]), fence) &&
				strings.Trim(strings.TrimSpace(lines[j]), fence[:1]) == "" {
				end = j
				break
			}
		}
		if end == -1 {
			break // unclosed block: runs to the end of the note
		}
		if info == "" {
			body := strings.Join(lines[i+1:end], "\n")
			if lang := guessLanguage(body); lang != "" {
				lines[i] += lang
			}
		}
		i = end
	}
	return strings.Join(lines, "\n")
}

// openingFence reports whether line opens a code block (``` or ~~~, up to
// 3 spaces of indent) and returns the fence and its language tag.
func openingFence(line string) (fence, info string, ok bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return "", "", false
	}
	for _, c := range []string{"`", "~"} {
		n := len(trimmed) - len(strings.TrimLeft(trimmed, c))
		if n >= 3 {
			return trimmed[:n], strings.TrimSpace(trimmed[n:]), true
		}
	}
	return "", "", false
}

func guessLanguage(code string) string {
	if strings.TrimSpace(code) == "" {
		return ""
	}
	l := lexers.Analyse(code)
	if l == nil {
		return ""
	}
	cfg := l.Config()
	if len(cfg.Aliases) > 0 {
		return cfg.Aliases[0]
	}
	return strings.ToLower(cfg.Name)
}

// Plain returns the shown lines without colours (for tests and debugging).
func (m Model) Plain() string {
	return ansi.Strip(strings.Join(m.lines, "\n"))
}
