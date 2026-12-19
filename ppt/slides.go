// Package ppt keeps a presentation as a folder of markdown slides, with an
// index file giving their order, and presents it full-screen.
package ppt

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// IndexFile lists the slides in order: one file name per line, relative to
// the folder. Blank lines and lines starting with # are ignored.
const IndexFile = "index.txt"

// Slide is one page of a presentation.
type Slide struct {
	Name string // as written in the index
	Path string
	Text string
	Err  error // the file couldn't be read; shown on the slide
}

var starter = []struct{ name, text string }{
	{"01-title.md", "# My presentation\n\nYour name · " + "a date\n"},
	{"02-agenda.md", "## Agenda\n\n- First point\n- Second point\n- Questions\n\n" +
		"Edit a slide with `potter <folder>/02-agenda.md`, add new ones to " + IndexFile + ".\n"},
}

// Create makes a new presentation in dir: an index and two starter slides.
// It refuses a folder that already has an index, so nothing is overwritten.
func Create(dir string) (created []string, err error) {
	index := filepath.Join(dir, IndexFile)
	if _, err := os.Stat(index); err == nil {
		return nil, fmt.Errorf("%s already has a presentation (%s)", dir, IndexFile)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	var names []string
	for _, s := range starter {
		path := filepath.Join(dir, s.name)
		if _, err := os.Stat(path); err == nil {
			names = append(names, s.name) // keep an existing slide as it is
			continue
		}
		if err := os.WriteFile(path, []byte(s.text), 0o644); err != nil {
			return created, err
		}
		created = append(created, path)
		names = append(names, s.name)
	}

	body := "# Slide order: one file per line. Lines starting with # are ignored.\n" +
		strings.Join(names, "\n") + "\n"
	if err := os.WriteFile(index, []byte(body), 0o644); err != nil {
		return created, err
	}
	return append(created, index), nil
}

// Load reads the slides of the presentation in dir, in index order. Without
// an index it uses every .md file, sorted by name.
func Load(dir string) ([]Slide, error) {
	names, err := order(dir)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no slides in %s: add .md files or list them in %s", dir, IndexFile)
	}
	slides := make([]Slide, len(names))
	for i, name := range names {
		s := Slide{Name: name, Path: filepath.Join(dir, filepath.FromSlash(name))}
		data, err := os.ReadFile(s.Path)
		if err != nil {
			s.Err = err
		}
		s.Text = string(data)
		slides[i] = s
	}
	return slides, nil
}

func order(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}

	data, err := os.ReadFile(filepath.Join(dir, IndexFile))
	switch {
	case err == nil:
		var names []string
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				names = append(names, line)
			}
		}
		return names, nil
	case errors.Is(err, fs.ErrNotExist):
		matches, err := filepath.Glob(filepath.Join(dir, "*.md"))
		if err != nil {
			return nil, err
		}
		var names []string
		for _, m := range matches {
			names = append(names, filepath.Base(m))
		}
		slices.Sort(names)
		return names, nil
	default:
		return nil, err
	}
}
