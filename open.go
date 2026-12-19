package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ArnabChatterjee20k/potter/importer"
	"github.com/ArnabChatterjee20k/potter/storage"

	tea "charm.land/bubbletea/v2"
)

const (
	fetchTimeout = 20 * time.Second
	maxFetchSize = 10 << 20 // 10 MB
)

func isURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// openTarget opens a local file (relative to where potter runs; ~ is your
// home folder) or downloads an http(s) URL into a new note.
func openTarget(notes, drafts *storage.Local, target string) (loaded, error) {
	target = strings.Trim(strings.TrimSpace(target), `"'`)
	if target == "" {
		return loaded{}, fmt.Errorf("nothing to open")
	}
	if isURL(target) {
		return fetchNote(target)
	}
	if rest, ok := strings.CutPrefix(target, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		home, err := os.UserHomeDir()
		if err != nil {
			return loaded{}, err
		}
		target = filepath.Join(home, rest)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return loaded{}, err
	}
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		return loaded{}, fmt.Errorf("%s is a folder", target)
	}
	return loadNote(notes, drafts, abs, "")
}

func openTargetCmd(notes, drafts *storage.Local, target string) tea.Cmd {
	return func() tea.Msg {
		l, err := openTarget(notes, drafts, target)
		return openedMsg{loaded: l, err: err}
	}
}

// fetchNote downloads a URL into a new note (nothing is ever sent back).
// GitHub and gist page links are turned into their raw files first; PDF
// and Word files are imported like local ones.
func fetchNote(target string) (loaded, error) {
	u := rawURL(target)
	client := http.Client{Timeout: fetchTimeout}
	resp, err := client.Get(u)
	if err != nil {
		return loaded{}, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return loaded{}, fmt.Errorf("download failed: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchSize+1))
	if err != nil {
		return loaded{}, fmt.Errorf("download failed: %w", err)
	}
	if len(data) > maxFetchSize {
		return loaded{}, fmt.Errorf("too big to open (over %d MB)", maxFetchSize>>20)
	}

	n := newNote()
	n.source = u
	name := webName(u)

	if importer.Supported(name) {
		text, err := importDownloaded(name, data)
		if err != nil {
			return loaded{}, err
		}
		return loaded{note: n, text: text, imported: true}, nil
	}
	text := string(data)
	if looksBinary(text) {
		return loaded{}, fmt.Errorf("can't open %s: not a UTF-8 text file", name)
	}
	return loaded{note: n, text: text, imported: true}, nil
}

// importDownloaded converts a downloaded PDF/Word file via a temporary file.
func importDownloaded(name string, data []byte) (string, error) {
	f, err := os.CreateTemp("", "potter-*"+path.Ext(name))
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return "", werr
	}
	return importer.ToMarkdown(f.Name())
}

// rawURL turns a link to a file's page on GitHub or a gist into the file
// itself, so you get the markdown rather than GitHub's web page:
//
//	github.com/o/r/blob/main/README.md → raw.githubusercontent.com/o/r/main/README.md
//	gist.github.com/user/id            → gist.githubusercontent.com/user/id/raw
func rawURL(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch strings.ToLower(u.Host) {
	case "github.com", "www.github.com":
		if len(parts) >= 5 && parts[2] == "blob" {
			u.Host = "raw.githubusercontent.com"
			u.Path = "/" + strings.Join(append(parts[:2], parts[3:]...), "/")
			u.RawQuery = ""
		}
	case "gist.github.com":
		if len(parts) == 2 {
			u.Host = "gist.githubusercontent.com"
			u.Path = "/" + parts[0] + "/" + parts[1] + "/raw"
		}
	}
	return u.String()
}

// webName is the file name at the end of a URL, or "page" if it has none.
func webName(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return "page"
	}
	name := path.Base(u.Path)
	if name == "." || name == "/" || name == "" || name == "raw" {
		return "page"
	}
	if unescaped, err := url.PathUnescape(name); err == nil {
		name = unescaped
	}
	return name
}

// webDir is the "folder" of a URL, for images written relative to the note.
func webDir(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	u.Path = path.Dir(u.Path) + "/"
	u.RawQuery, u.Fragment = "", ""
	return u.String()
}
