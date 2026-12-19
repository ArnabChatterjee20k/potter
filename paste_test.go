package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ArnabChatterjee20k/potter/clipimage"

	tea "charm.land/bubbletea/v2"
)

// fakeClipboard stands in for the system clipboard during a test.
func fakeClipboard(t *testing.T, data []byte, err error) {
	t.Helper()
	old := readClipboardImage
	readClipboardImage = func() ([]byte, error) { return data, err }
	t.Cleanup(func() { readClipboardImage = old })
}

func TestPasteCommandSavesAndInsertsImage(t *testing.T) {
	notes, drafts := stores(t)
	fakeClipboard(t, []byte("\x89PNG data"), nil)
	m := initialModel(notes, drafts)
	m.editor.SetValue("some text")
	m.editor.GoTo(0, 9) // end of the line

	tm, cmd := m.submit("paste")
	tm, _ = tm.Update(runPaste(t, cmd))
	m = tm.(model)

	text := m.editor.GetValue()
	if !strings.HasPrefix(text, "some text\n![](images/paste-") || !strings.HasSuffix(text, ".png)\n") {
		t.Fatalf("text = %q, want the image on its own line", text)
	}
	rel := strings.TrimSuffix(strings.SplitN(text, "](", 2)[1], ")\n")
	data, err := os.ReadFile(filepath.Join(notes.Dir, filepath.FromSlash(rel)))
	if err != nil || string(data) != "\x89PNG data" {
		t.Fatalf("saved image: %q, %v", data, err)
	}
	if !m.note.dirty() {
		t.Fatal("pasting should count as an edit (autosave, [+])")
	}
}

// runPaste runs a cmd that may be a batch and returns its pastedMsg.
func runPaste(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	var found tea.Msg
	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil || found != nil {
			return
		}
		done := make(chan tea.Msg, 1)
		go func() { done <- c() }()
		select {
		case msg := <-done:
			switch msg := msg.(type) {
			case tea.BatchMsg:
				for _, c := range msg {
					walk(c)
				}
			case pastedMsg:
				found = msg
			}
		case <-time.After(300 * time.Millisecond): // a timer such as the cursor blink
		}
	}
	walk(cmd)
	if found == nil {
		t.Fatal("no paste result")
	}
	return found
}

func TestPasteWithoutImage(t *testing.T) {
	notes, drafts := stores(t)
	fakeClipboard(t, nil, clipimage.ErrNoImage)
	m := initialModel(notes, drafts)

	tm, cmd := m.submit("paste")
	tm, _ = tm.Update(runPaste(t, cmd))
	if got := tm.(model).status.View("", false); !strings.Contains(got, "no image on the clipboard") {
		t.Fatalf("status = %q", got)
	}
	if tm.(model).editor.GetValue() != "" {
		t.Fatal("text changed without an image")
	}
}

func TestCtrlVWithoutImageFallsBackToText(t *testing.T) {
	notes, drafts := stores(t)
	fakeClipboard(t, nil, clipimage.ErrNoImage)
	var tm tea.Model = initialModel(notes, drafts)

	_, cmd := tm.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	msg := runPaste(t, cmd).(pastedMsg)
	if !msg.fallback {
		t.Fatalf("ctrl+v with no image should fall back to a text paste: %+v", msg)
	}

	// alt+v (and :paste) report it instead
	_, cmd = tm.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModAlt})
	if msg := runPaste(t, cmd).(pastedMsg); msg.fallback || !errors.Is(msg.err, clipimage.ErrNoImage) {
		t.Fatalf("alt+v: %+v", msg)
	}
}

func TestSaveImageNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 20, 15, 30, 0, 0, time.Local)
	a, err := saveImage(dir, []byte("a"), now)
	must(t, err)
	b, err := saveImage(dir, []byte("b"), now)
	must(t, err)
	if a != "images/paste-20261220-153000.png" || b != "images/paste-20261220-153000-2.png" {
		t.Fatalf("names: %q, %q", a, b)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "images", "paste-20261220-153000.png"))
	if string(data) != "a" {
		t.Fatal("first image was overwritten")
	}
}
