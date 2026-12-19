package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func webServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/docs/notes.md":
			w.Write([]byte("# From the web\n\n![](img/cat.png)"))
		case "/data.json":
			w.Write([]byte(`{"a": 1}`))
		case "/logo.png":
			w.Write([]byte("\x89PNG\r\n\x1a\n\x00\x00binary"))
		case "/big.md":
			w.Write([]byte(strings.Repeat("x", maxFetchSize+1)))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOpenURL(t *testing.T) {
	srv := webServer(t)
	notes, drafts := stores(t)

	l, err := openTarget(notes, drafts, srv.URL+"/docs/notes.md")
	must(t, err)
	if !strings.HasPrefix(l.text, "# From the web") {
		t.Fatalf("text = %q", l.text)
	}
	if l.note.path != "" || l.note.title() != "notes.md (from web)" {
		t.Fatalf("a web note must be new and unsaved: path %q, title %q", l.note.path, l.note.title())
	}
	if got := importedName(l.note.source); got != "notes.md" {
		t.Fatalf("save name = %q, want notes.md", got)
	}

	m := initialModel(notes, drafts).apply(l)
	if got := m.baseDir(); got != srv.URL+"/docs/" {
		t.Fatalf("images should be relative to the URL, got base %q", got)
	}
	if got := m.docName(); got != "notes.md" {
		t.Fatalf("docName = %q", got)
	}
}

func TestOpenURLKeepsFileType(t *testing.T) {
	srv := webServer(t)
	notes, drafts := stores(t)
	l, err := openTarget(notes, drafts, srv.URL+"/data.json")
	must(t, err)
	m := initialModel(notes, drafts).apply(l)
	if m.docName() != "data.json" || importedName(l.note.source) != "data.json" {
		t.Fatalf("docName %q, save name %q; want data.json for both", m.docName(), importedName(l.note.source))
	}
}

func TestOpenURLErrors(t *testing.T) {
	srv := webServer(t)
	notes, drafts := stores(t)
	for path, want := range map[string]string{
		"/missing.md": "404",
		"/logo.png":   "not a UTF-8 text file",
		"/big.md":     "too big",
	} {
		if _, err := openTarget(notes, drafts, srv.URL+path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", path, err, want)
		}
	}
}

func TestOpenLocal(t *testing.T) {
	notes, drafts := stores(t)
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "a.md"), []byte("local text"), 0o644))
	t.Chdir(dir)

	l, err := openTarget(notes, drafts, "a.md") // relative to where potter runs
	must(t, err)
	if l.text != "local text" || filepath.Base(l.note.path) != "a.md" {
		t.Fatalf("loaded %q from %q", l.text, l.note.path)
	}
	if _, err := openTarget(notes, drafts, dir); err == nil || !strings.Contains(err.Error(), "folder") {
		t.Fatalf("opening a folder: err = %v", err)
	}
	if l, err := openTarget(notes, drafts, `"new note.md"`); err != nil || !l.isNew {
		t.Fatalf("a quoted new file name: %v, isNew %v", err, l.isNew)
	}
}

func TestRawURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/r/blob/main/docs/README.md":      "https://raw.githubusercontent.com/o/r/main/docs/README.md",
		"https://github.com/o/r/blob/main/README.md?plain=1":   "https://raw.githubusercontent.com/o/r/main/README.md",
		"https://gist.github.com/user/abc123":                  "https://gist.githubusercontent.com/user/abc123/raw",
		"https://github.com/o/r":                               "https://github.com/o/r",
		"https://example.com/notes.md":                         "https://example.com/notes.md",
		"https://raw.githubusercontent.com/o/r/main/README.md": "https://raw.githubusercontent.com/o/r/main/README.md",
	} {
		if got := rawURL(in); got != want {
			t.Errorf("rawURL(%s)\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestWebName(t *testing.T) {
	for in, want := range map[string]string{
		"https://x.com/a/b/notes.md":                  "notes.md",
		"https://x.com/":                              "page",
		"https://x.com":                               "page",
		"https://x.com/my%20notes.md":                 "my notes.md",
		"https://gist.githubusercontent.com/u/id/raw": "page",
	} {
		if got := webName(in); got != want {
			t.Errorf("webName(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestOpenCommand(t *testing.T) {
	srv := webServer(t)
	notes, drafts := stores(t)
	m := initialModel(notes, drafts)

	tm, cmd := m.submit("open " + srv.URL + "/docs/notes.md")
	if got := tm.(model).status.View("", false); !strings.Contains(got, "downloading") {
		t.Fatalf("status = %q", got)
	}
	msg := findMsg[openedMsg](t, cmd)
	tm, _ = tm.Update(msg)
	if got := tm.(model).editor.GetValue(); !strings.HasPrefix(got, "# From the web") {
		t.Fatalf("editor = %q", got)
	}

	tm, _ = tm.(model).submit("open")
	if got := tm.(model).status.View("", false); !strings.Contains(got, "usage: open") {
		t.Fatalf("status = %q", got)
	}
}

// findMsg runs cmd (and batches/sequences inside it) until a T comes out.
func findMsg[T any](t *testing.T, cmd tea.Cmd) T {
	t.Helper()
	var zero T
	var walk func(tea.Cmd) (T, bool)
	walk = func(c tea.Cmd) (T, bool) {
		if c == nil {
			return zero, false
		}
		done := make(chan tea.Msg, 1)
		go func() { done <- c() }()
		var msg tea.Msg
		select {
		case msg = <-done:
		case <-timeAfter():
			return zero, false
		}
		if v, ok := msg.(T); ok {
			return v, true
		}
		var cmds []tea.Cmd
		switch m := msg.(type) {
		case tea.BatchMsg:
			cmds = m
		default:
			cmds = sequenceCmds(msg)
		}
		for _, c := range cmds {
			if v, ok := walk(c); ok {
				return v, true
			}
		}
		return zero, false
	}
	v, ok := walk(cmd)
	if !ok {
		t.Fatalf("no %T came out of the cmd", zero)
	}
	return v
}

func timeAfter() <-chan time.Time { return time.After(2 * time.Second) }

// sequenceCmds unpacks tea.Sequence's message, which isn't exported, by
// reflection: it's a slice of tea.Cmd.
func sequenceCmds(msg tea.Msg) []tea.Cmd {
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice {
		return nil
	}
	var cmds []tea.Cmd
	for i := range v.Len() {
		if c, ok := v.Index(i).Interface().(tea.Cmd); ok {
			cmds = append(cmds, c)
		}
	}
	return cmds
}
