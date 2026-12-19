package preview

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTagCodeFences(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"keeps an existing tag", "```go\nx := 1\n```", "```go\nx := 1\n```"},
		{"guesses a missing tag", "```\n#!/bin/bash\necho hi\n```", "```bash\n#!/bin/bash\necho hi\n```"},
		{"leaves unknown code alone", "```\nhello there\n```", "```\nhello there\n```"},
		{"ignores text outside blocks", "#!/bin/bash\n\n```\n```", "#!/bin/bash\n\n```\n```"},
		{"tilde fences", "~~~\n#!/bin/bash\nls\n~~~", "~~~bash\n#!/bin/bash\nls\n~~~"},
		{"unclosed block is untouched", "```\n#!/bin/bash\n", "```\n#!/bin/bash\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tagCodeFences(tt.in); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCodeIsHighlighted(t *testing.T) {
	lines, err := render(request{text: "```go\nfunc main() {}\n```"})
	if err != nil {
		t.Fatal(err)
	}
	// several different colours inside one line of code = highlighted
	if n := strings.Count(strings.Join(lines, "\n"), "\x1b[38;2;"); n < 2 {
		t.Fatalf("expected true-colour highlighting, found %d coloured spans", n)
	}
}

func TestWrapsToWidth(t *testing.T) {
	lines, err := render(request{text: strings.Repeat("word ", 60), width: 40})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range lines {
		if w := ansi.StringWidth(line); w > 40 {
			t.Fatalf("line is %d wide, width is 40: %q", w, ansi.Strip(line))
		}
	}
}

func TestInsertCursor(t *testing.T) {
	m := CursorMark
	tests := []struct {
		name, md string
		row, col int
		want     string
	}{
		{"middle of a word", "hello", 0, 2, "he" + m + "llo"},
		{"end of line", "hi", 0, 2, "hi" + m},
		{"second line", "a\nbc", 1, 1, "a\nb" + m + "c"},
		{"empty line", "a\n\nb", 1, 0, "a\n" + m + "\nb"},
		{"stays after a heading's #", "# Title", 0, 0, "# " + m + "Title"},
		{"stays after a bullet", "- item", 0, 1, "- " + m + "item"},
		{"stays after a task box", "- [ ] todo", 0, 0, "- [ ] " + m + "todo"},
		{"stays after a quote", "> said", 0, 0, "> " + m + "said"},
		{"inside a heading is fine", "# Title", 0, 4, "# Ti" + m + "tle"},
		{"not on a code fence", "```go\nx\n```", 0, 3, "```go\nx\n```"},
		{"inside code is fine", "```go\nxy\n```", 1, 1, "```go\nx" + m + "y\n```"},
		{"not on a rule", "---", 0, 3, "---"},
		{"unicode columns", "héllo", 0, 2, "hé" + m + "llo"},
		{"column past the end is clamped", "hi", 0, 9, "hi" + m},
		{"row out of range is ignored", "hi", 5, 0, "hi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := insertCursor(tt.md, tt.row, tt.col, false); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// run feeds a cmd's result back into the model, like Bubble Tea would.
func run(t *testing.T, m Model, cmd tea.Cmd) (Model, tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a render cmd")
	}
	return m.Update(cmd())
}

func TestShowRendersInBackground(t *testing.T) {
	var m Model
	m.SetSize(60, 10)

	m, next := run(t, m, m.Show("", "## Hello", 0, 8))
	if next != nil {
		t.Fatal("nothing changed, but another render was started")
	}
	if !strings.Contains(m.Plain(), "Hello"+CursorMark) {
		t.Fatalf("missing heading or cursor:\n%s", m.Plain())
	}
	if m.Show("", "## Hello", 0, 8) != nil {
		t.Fatal("same text and cursor should not render again")
	}
}

func TestShowWhileRenderingCatchesUp(t *testing.T) {
	var m Model
	m.SetSize(60, 10)

	first := m.Show("", "a", 0, 1)
	if m.Show("", "ab", 0, 2) != nil {
		t.Fatal("started a second render while one is running")
	}
	// the first render finishes; the model must follow up with the latest text
	m, follow := run(t, m, first)
	m, _ = run(t, m, follow)
	if !strings.Contains(m.Plain(), "ab"+CursorMark) {
		t.Fatalf("did not catch up to the latest text:\n%s", m.Plain())
	}
}

func TestScrollsToCursor(t *testing.T) {
	var m Model
	m.SetSize(60, 5)

	var md []string
	for i := range 40 {
		md = append(md, fmt.Sprintf("line %d", i), "")
	}
	m, _ = run(t, m, m.Show("", strings.Join(md, "\n"), 60, 0)) // "line 30"

	view := ansi.Strip(m.View())
	if !strings.Contains(view, CursorMark+"line 30") {
		t.Fatalf("cursor line not on screen:\n%s", view)
	}
	if got := strings.Count(view, "\n") + 1; got != 5 {
		t.Fatalf("view is %d lines, want 5", got)
	}
}

func TestEmptyShowsPlaceholder(t *testing.T) {
	var m Model
	m, _ = run(t, m, m.Show("", "", 0, 0))
	if !strings.Contains(m.Plain(), "Start typing") {
		t.Fatalf("no placeholder:\n%s", m.Plain())
	}
}

func TestHeadingsStyledWithoutHashes(t *testing.T) {
	lines, err := render(request{text: "# One\n\n## Two\n\n### Three", width: 60})
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Join(lines, "\n")
	plain := ansi.Strip(out)
	if strings.Contains(plain, "#") {
		t.Fatalf("heading markers still shown:\n%s", plain)
	}
	if !strings.Contains(plain, "ONE") {
		t.Fatalf("h1 should be upper case:\n%s", plain)
	}
	for _, code := range []string{
		"48;2;125;86;244",  // h1 background
		"38;2;255;121;198", // h2 colour
		"38;2;0;175;255",   // h3 colour
	} {
		if !strings.Contains(out, code) {
			t.Errorf("missing colour %s in:\n%q", code, out)
		}
	}
}

func TestScrollStaysInsideContent(t *testing.T) {
	var m Model
	m.SetSize(40, 4)
	var md []string
	for i := range 20 {
		md = append(md, fmt.Sprintf("line %d", i), "")
	}
	m, _ = run(t, m, m.Show("", strings.Join(md, "\n"), -1, 0))

	m.Scroll(-5) // above the top: stays at the top
	if !strings.Contains(ansi.Strip(m.View()), "line 0") {
		t.Fatalf("not at the top:\n%s", m.View())
	}
	m.Scroll(1000) // past the end: last screenful
	if v := ansi.Strip(m.View()); !strings.Contains(v, "line 19") {
		t.Fatalf("not at the end:\n%s", v)
	}
	m.ResetScroll()
	if !strings.Contains(ansi.Strip(m.View()), "line 0") {
		t.Fatal("ResetScroll didn't go back to the top")
	}
}
