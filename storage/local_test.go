package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// newStore returns a Local rooted in a fresh temp dir that is removed after the test.
func newStore(t *testing.T) (*Local, string) {
	t.Helper()
	dir := t.TempDir()
	return &Local{Dir: dir}, dir
}

// readRaw reads a file directly from disk, bypassing Local, so tests check
// what really landed on disk rather than trusting Load.
func readRaw(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

// assertNoTempFiles fails if any .potter-*.tmp files were left behind in dir.
func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	leftovers, err := filepath.Glob(filepath.Join(dir, ".potter-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) > 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"plain", "hello world"},
		{"empty", ""},
		{"multiline", "# Title\n\n- one\n- two\n"},
		{"windows line endings", "line1\r\nline2\r\n"},
		{"unicode", "नमस्ते 🌍 ┃ émoji"},
		{"large", strings.Repeat("0123456789abcdef\n", 64*1024)}, // ~1 MiB
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, dir := newStore(t)

			if err := s.Save("note.md", tt.content); err != nil {
				t.Fatalf("Save: %v", err)
			}
			got, err := s.Load("note.md")
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got != tt.content {
				t.Fatalf("Load returned %d bytes, want %d", len(got), len(tt.content))
			}
			if raw := readRaw(t, filepath.Join(dir, "note.md")); raw != tt.content {
				t.Fatalf("file on disk differs from saved content")
			}
		})
	}
}

func TestSaveOverwrites(t *testing.T) {
	s, dir := newStore(t)

	// Shorter content after longer content catches a missing truncate.
	for _, v := range []string{"first version, quite long", "123", "12"} {
		if err := s.Save("note.md", v); err != nil {
			t.Fatalf("Save(%q): %v", v, err)
		}
	}
	got, err := s.Load("note.md")
	if err != nil {
		t.Fatal(err)
	}
	if got != "12" {
		t.Fatalf("got %q, want %q", got, "12")
	}
	assertNoTempFiles(t, dir)
}

func TestSaveRelativeNameGoesIntoDir(t *testing.T) {
	s, dir := newStore(t)

	// Run from a different working directory to make sure Save ignores it.
	other := t.TempDir()
	t.Chdir(other)

	if err := s.Save("note.md", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "note.md")); err != nil {
		t.Fatalf("note not created in Dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(other, "note.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("note was written to the working directory instead of Dir")
	}
}

func TestSaveAbsolutePath(t *testing.T) {
	s, _ := newStore(t)
	target := filepath.Join(t.TempDir(), "elsewhere.md")

	if err := s.Save(target, "abs"); err != nil {
		t.Fatal(err)
	}
	if got := readRaw(t, target); got != "abs" {
		t.Fatalf("got %q, want %q", got, "abs")
	}
	got, err := s.Load(target)
	if err != nil {
		t.Fatal(err)
	}
	if got != "abs" {
		t.Fatalf("Load(abs) = %q, want %q", got, "abs")
	}
}

func TestSaveCreatesMissingDirs(t *testing.T) {
	s, dir := newStore(t)
	name := filepath.Join("drafts", "2026", "note.md")

	if err := s.Save(name, "nested"); err != nil {
		t.Fatalf("Save into missing folders: %v", err)
	}
	if got := readRaw(t, filepath.Join(dir, name)); got != "nested" {
		t.Fatalf("got %q, want %q", got, "nested")
	}
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	s, dir := newStore(t)
	for i := range 5 {
		if err := s.Save("note.md", strings.Repeat("x", i)); err != nil {
			t.Fatal(err)
		}
	}
	assertNoTempFiles(t, dir)
}

func TestSaveFailureKeepsOldContent(t *testing.T) {
	s, dir := newStore(t)
	if err := s.Save("note.md", "safe"); err != nil {
		t.Fatal(err)
	}

	// Put a regular file where a parent folder should be, so the save must fail.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("i am a file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(filepath.Join("blocker", "note.md"), "boom"); err == nil {
		t.Fatal("expected Save to fail when a parent path is a file")
	}

	// The original note must be untouched, and nothing half-written left over.
	if got := readRaw(t, filepath.Join(dir, "note.md")); got != "safe" {
		t.Fatalf("original note changed to %q", got)
	}
	assertNoTempFiles(t, dir)
}

func TestSavePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes don't apply on Windows")
	}
	s, dir := newStore(t)
	if err := s.Save("note.md", "x"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o644 {
		t.Fatalf("mode = %v, want 0644 (CreateTemp defaults to 0600)", got)
	}
}

func TestLoadMissingFile(t *testing.T) {
	s, _ := newStore(t)

	_, err := s.Load("does-not-exist.md")
	if err == nil {
		t.Fatal("expected an error for a missing file")
	}
	// The TUI will use this to tell "new note" apart from a real failure.
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error should wrap fs.ErrNotExist, got: %v", err)
	}
}

func TestList(t *testing.T) {
	s, dir := newStore(t)
	for _, name := range []string{"a.md", "b.md", "c.txt"} {
		if err := s.Save(name, name); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.List("*.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("List(*.md) = %v, want %v", got, want)
	}
}

func TestListNoMatches(t *testing.T) {
	s, _ := newStore(t)
	got, err := s.List("*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no matches, got %v", got)
	}
}

func TestListBadPattern(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.List("[unclosed"); err == nil {
		t.Fatal("expected an error for a malformed pattern")
	}
}

func TestListIgnoresTempFiles(t *testing.T) {
	s, dir := newStore(t)
	if err := s.Save("a.md", "a"); err != nil {
		t.Fatal(err)
	}
	// Simulate a temp file left by a crash mid-save.
	if err := os.WriteFile(filepath.Join(dir, ".potter-123.tmp"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := s.List("*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("List(*.md) = %v, want only a.md", got)
	}
}

func TestStat(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.Stat("missing.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Stat(missing) error = %v, want fs.ErrNotExist", err)
	}
	if err := s.Save("note.md", "12345"); err != nil {
		t.Fatal(err)
	}
	info, err := s.Stat("note.md")
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 5 {
		t.Fatalf("size = %d, want 5", info.Size())
	}
}

func TestRemove(t *testing.T) {
	s, dir := newStore(t)
	if err := s.Save("note.md", "x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("note.md"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "note.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("file still exists after Remove")
	}
	// Callers treat "already gone" as fine, so it must be detectable.
	if err := s.Remove("note.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Remove(missing) error = %v, want fs.ErrNotExist", err)
	}
}

func TestPath(t *testing.T) {
	s, dir := newStore(t)
	if got, want := s.Path("a.md"), filepath.Join(dir, "a.md"); got != want {
		t.Fatalf("Path(rel) = %q, want %q", got, want)
	}
	abs := filepath.Join(t.TempDir(), "b.md")
	if got := s.Path(abs); got != abs {
		t.Fatalf("Path(abs) = %q, want %q", got, abs)
	}
}
