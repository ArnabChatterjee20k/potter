package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ArnabChatterjee20k/potter/clipimage"

	tea "charm.land/bubbletea/v2"
)

// readClipboardImage is a variable so tests can stand in for the clipboard.
var readClipboardImage = clipimage.Read

// imagesDir is where pasted images go, next to the note.
const imagesDir = "images"

type pastedMsg struct {
	rel      string // path to put in the note, relative to it, with /
	fallback bool   // no image: let the editor paste text instead
	err      error
}

// pasteImageCmd saves the clipboard's image next to the note. With
// fallbackToText (ctrl+v), "no image" means paste text as usual instead.
func pasteImageCmd(baseDir string, fallbackToText bool) tea.Cmd {
	return func() tea.Msg {
		data, err := readClipboardImage()
		if errors.Is(err, clipimage.ErrNoImage) && fallbackToText {
			return pastedMsg{fallback: true}
		}
		if err != nil {
			return pastedMsg{err: err}
		}
		rel, err := saveImage(baseDir, data, time.Now())
		return pastedMsg{rel: rel, err: err}
	}
}

// saveImage writes data as images/paste-<time>.png under baseDir, never
// overwriting a file, and returns its path relative to baseDir.
func saveImage(baseDir string, data []byte, now time.Time) (string, error) {
	dir := filepath.Join(baseDir, imagesDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stamp := now.Format("20060102-150405")
	for i := 1; ; i++ {
		name := "paste-" + stamp + ".png"
		if i > 1 {
			name = fmt.Sprintf("paste-%s-%d.png", stamp, i)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return "", werr
		}
		return imagesDir + "/" + name, nil
	}
}

// pasted inserts the saved image into the note, on a line of its own so the
// rendered view draws it.
func (m model) pasted(msg pastedMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.fallback: // ctrl+v without an image: the editor pastes text
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
		return m, tea.Batch(cmd, m.edited())
	case msg.err != nil:
		m.status.Error("paste: " + msg.err.Error())
		return m, nil
	}

	snippet := "![](" + msg.rel + ")"
	if m.editor.CurrentLine() != "" {
		snippet = "\n" + snippet
	}
	m.editor.Insert(snippet + "\n")
	cmd := m.edited()
	m.status.Info("pasted image " + msg.rel)
	return m, cmd
}

// edited records a change made to the text by the app rather than by typing:
// it bumps the version and schedules the autosave, like typing does.
func (m *model) edited() tea.Cmd {
	m.note.version++
	m.status.Clear()
	return autosaveAfter(m.note.version)
}
