package preview

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// noteWithImage writes a w×h picture next to a note and returns the note's path.
func noteWithImage(t *testing.T, w, h int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cat.png"), pngOf(t, w, h), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "note.md")
}

func renderNote(t *testing.T, name, md string, row int) (plain, colored string) {
	t.Helper()
	lines, err := render(request{name: name, text: md, row: row, width: 60, withMark: row >= 0})
	if err != nil {
		t.Fatal(err)
	}
	colored = strings.Join(lines, "\n")
	return ansi.Strip(colored), colored
}

func TestImageCard(t *testing.T) {
	name := noteWithImage(t, 640, 480)
	plain, colored := renderNote(t, name, "# Title\n\n![a cat](cat.png)\n\nafter", -1)

	for _, want := range []string{"image  a cat", "cat.png", "PNG · 640×480 ·", "╭", "╰", "TITLE", "after"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "▀") {
		t.Fatal("pictures shouldn't be drawn with blocks any more")
	}
	// the path is a clickable link to the file (OSC 8)
	if !strings.Contains(colored, "\x1b]8;;file:///") {
		t.Fatalf("no file link in:\n%q", colored)
	}
	if !(strings.Index(plain, "TITLE") < strings.Index(plain, "a cat") &&
		strings.Index(plain, "a cat") < strings.Index(plain, "after")) {
		t.Fatalf("pieces out of order:\n%s", plain)
	}
}

func TestImageCardFitsWidth(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	long := strings.Repeat("very long alt text ", 10)
	lines, err := render(request{name: name, text: "![" + long + "](cat.png)", width: 40})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > 40 {
			t.Fatalf("line %d wide in 40 columns: %q", w, ansi.Strip(l))
		}
	}
}

func TestMissingImage(t *testing.T) {
	plain, _ := renderNote(t, filepath.Join(t.TempDir(), "n.md"), "![gone](nope.png)", -1)
	if !strings.Contains(plain, "gone") || !strings.Contains(plain, "not found") {
		t.Fatalf("no explanation:\n%s", plain)
	}
}

func TestSVGIsDescribed(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644)
	plain, _ := renderNote(t, filepath.Join(dir, "n.md"), "![logo](x.svg)", -1)
	if !strings.Contains(plain, "SVG ·") {
		t.Fatalf("SVG not described:\n%s", plain)
	}
}

func TestWebImageIsNotDownloaded(t *testing.T) {
	plain, colored := renderNote(t, "", "![remote](https://example.com/pics/cat.png)", -1)
	if !strings.Contains(plain, "web image · example.com") {
		t.Fatalf("web image not described:\n%s", plain)
	}
	if !strings.Contains(colored, "\x1b]8;;https://example.com/pics/cat.png") {
		t.Fatal("web image should link to its URL")
	}
}

func TestImageRelativeToWebNote(t *testing.T) {
	lines, err := render(request{text: "![](img/a.png)", base: "https://example.com/docs/", width: 60})
	if err != nil {
		t.Fatal(err)
	}
	if out := strings.Join(lines, "\n"); !strings.Contains(out, "\x1b]8;;https://example.com/docs/img/a.png") {
		t.Fatalf("not resolved against the note's URL:\n%q", out)
	}
}

func TestNoAltUsesFileName(t *testing.T) {
	name := noteWithImage(t, 4, 4)
	if plain, _ := renderNote(t, name, "![](cat.png)", -1); !strings.Contains(plain, "image  cat.png") {
		t.Fatalf("no name shown:\n%s", plain)
	}
}

func TestImageInCodeBlockIsText(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	plain, _ := renderNote(t, name, "```\n![a cat](cat.png)\n```", -1)
	if strings.Contains(plain, "╭") || !strings.Contains(plain, "![a cat](cat.png)") {
		t.Fatalf("image inside a code block should stay text:\n%s", plain)
	}
}

func TestInlineImageIsNotACard(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	if plain, _ := renderNote(t, name, "see ![a cat](cat.png) here", -1); strings.Contains(plain, "╭") {
		t.Fatalf("only images on their own line become cards:\n%s", plain)
	}
}

func TestCursorOnImageLine(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	plain, _ := renderNote(t, name, "text\n\n![a cat](cat.png)", 2)
	if !strings.Contains(plain, CursorMark+"image  a cat") {
		t.Fatalf("cursor should show on the card:\n%s", plain)
	}
}

func TestFileSize(t *testing.T) {
	for n, want := range map[int64]string{
		12: "12 bytes", 2048: "2 KB", 1536: "2 KB", 3 << 20: "3.0 MB",
	} {
		if got := fileSize(n); got != want {
			t.Errorf("fileSize(%d) = %q, want %q", n, got, want)
		}
	}
}
