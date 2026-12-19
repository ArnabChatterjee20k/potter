package ppt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArnabChatterjee20k/potter/components/preview"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCreate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "talk")
	created, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 3 {
		t.Fatalf("created %v, want 2 slides and the index", created)
	}
	slides, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 2 || slides[0].Name != "01-title.md" || slides[1].Name != "02-agenda.md" {
		t.Fatalf("slides = %+v", slides)
	}

	if _, err := Create(dir); err == nil || !strings.Contains(err.Error(), "already has a presentation") {
		t.Fatalf("second create: err = %v, want a refusal", err)
	}
}

func TestCreateKeepsExistingSlides(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "01-title.md"), "# mine")
	if _, err := Create(dir); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "01-title.md"))
	if string(data) != "# mine" {
		t.Fatalf("overwrote an existing slide: %q", data)
	}
}

func TestLoadFollowsIndex(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.md"), "A")
	write(t, filepath.Join(dir, "b.md"), "B")
	write(t, filepath.Join(dir, IndexFile), "# order\nb.md\n\n  a.md  \nmissing.md\n")

	slides, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range slides {
		got = append(got, s.Name+"="+s.Text)
	}
	if strings.Join(got, " ") != "b.md=B a.md=A missing.md=" {
		t.Fatalf("got %v", got)
	}
	if slides[2].Err == nil {
		t.Fatal("a missing slide should carry its error")
	}
}

func TestLoadWithoutIndexUsesMarkdownFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "2.md"), "two")
	write(t, filepath.Join(dir, "1.md"), "one")
	write(t, filepath.Join(dir, "notes.txt"), "not a slide")

	slides, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 2 || slides[0].Text != "one" || slides[1].Text != "two" {
		t.Fatalf("slides = %+v", slides)
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := Load(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no slides") {
		t.Fatalf("empty folder: err = %v", err)
	}
	file := filepath.Join(t.TempDir(), "x.md")
	write(t, file, "x")
	if _, err := Load(file); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Fatalf("a file: err = %v", err)
	}
}

// ---- presenter ----

// feed runs cmd and delivers preview renders, like Bubble Tea would.
func feed(t *testing.T, m tea.Model, cmd tea.Cmd) tea.Model {
	t.Helper()
	for cmd != nil {
		msg := cmd()
		if _, ok := msg.(preview.RenderedMsg); !ok {
			return m
		}
		m, cmd = m.Update(msg)
	}
	return m
}

func press(t *testing.T, m tea.Model, key tea.KeyPressMsg) tea.Model {
	t.Helper()
	m, cmd := m.Update(key)
	return feed(t, m, cmd)
}

func screen(m tea.Model) string {
	return ansi.Strip(m.View().Content)
}

func presenter(t *testing.T) (tea.Model, string) {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.md"), "## Alpha")
	write(t, filepath.Join(dir, "b.md"), "## Beta")
	write(t, filepath.Join(dir, IndexFile), "a.md\nb.md\ngone.md\n")
	slides, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var m tea.Model = NewPresenter(dir, slides)
	m, cmd := m.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
	return feed(t, m, cmd), dir
}

var (
	right = tea.KeyPressMsg{Code: tea.KeyRight}
	left  = tea.KeyPressMsg{Code: tea.KeyLeft}
)

func TestPresenterMovesBetweenSlides(t *testing.T) {
	m, _ := presenter(t)
	if s := screen(m); !strings.Contains(s, "Alpha") || !strings.Contains(s, "1/3") {
		t.Fatalf("first slide:\n%s", s)
	}
	m = press(t, m, right)
	if s := screen(m); !strings.Contains(s, "Beta") || !strings.Contains(s, "2/3") {
		t.Fatalf("after →:\n%s", s)
	}
	m = press(t, m, right)
	if s := screen(m); !strings.Contains(s, "can't read gone.md: file not found") {
		t.Fatalf("missing slide should say why:\n%s", s)
	}
	m = press(t, m, right) // past the end: stays
	if s := screen(m); !strings.Contains(s, "3/3") {
		t.Fatalf("moved past the last slide:\n%s", s)
	}
	m = press(t, m, tea.KeyPressMsg{Code: tea.KeyHome})
	m = press(t, m, left) // before the start: stays
	if s := screen(m); !strings.Contains(s, "Alpha") || !strings.Contains(s, "1/3") {
		t.Fatalf("home then ←:\n%s", s)
	}
}

func TestPresenterReload(t *testing.T) {
	m, dir := presenter(t)
	write(t, filepath.Join(dir, "a.md"), "## Changed")
	m = press(t, m, tea.KeyPressMsg{Code: 'r', Text: "r"})
	if s := screen(m); !strings.Contains(s, "Changed") || !strings.Contains(s, "reloaded") {
		t.Fatalf("reload didn't pick up the edit:\n%s", s)
	}
}

func TestPresenterQuits(t *testing.T) {
	m, _ := presenter(t)
	for _, k := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: tea.KeyEscape}} {
		_, cmd := m.Update(k)
		if cmd == nil {
			t.Fatalf("%v didn't quit", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%v didn't quit", k)
		}
	}
}

func TestRunUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"create"}, {"fly", "x"}} {
		if err := Run(args); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("Run(%v) = %v, want usage", args, err)
		}
	}
}

func TestRunCreate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deck")
	if err := Run([]string{"create", dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, IndexFile)); err != nil {
		t.Fatal("no index created")
	}
}
