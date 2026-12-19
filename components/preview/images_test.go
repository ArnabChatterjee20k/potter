package preview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// pngOf makes a w×h PNG: red on top, blue at the bottom.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{255, 0, 0, 255}
			if y >= h/2 {
				c = color.RGBA{0, 0, 255, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// noteWithImage writes a picture next to a note and returns the note's path.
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
	lines, err := render(request{name: name, text: md, row: row, width: 40, height: 30, withMark: row >= 0})
	if err != nil {
		t.Fatal(err)
	}
	colored = strings.Join(lines, "\n")
	return ansi.Strip(colored), colored
}

func TestImageIsDrawn(t *testing.T) {
	name := noteWithImage(t, 20, 10)
	plain, colored := renderNote(t, name, "# Title\n\n![a cat](cat.png)\n\nafter", -1)

	if n := strings.Count(plain, "▀"); n < 20 {
		t.Fatalf("expected a picture of ▀ cells, got %d:\n%s", n, plain)
	}
	if !strings.Contains(colored, "38;2;255;0;0") || !strings.Contains(colored, "38;2;0;0;255") {
		t.Fatal("picture colours missing (red top, blue bottom)")
	}
	for _, want := range []string{"TITLE", "a cat", "after"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q:\n%s", want, plain)
		}
	}
	// order: heading, picture, caption, text
	if !(strings.Index(plain, "TITLE") < strings.Index(plain, "▀") &&
		strings.Index(plain, "▀") < strings.Index(plain, "a cat") &&
		strings.Index(plain, "a cat") < strings.Index(plain, "after")) {
		t.Fatalf("pieces out of order:\n%s", plain)
	}
}

func TestImageFitsWidthAndKeepsShape(t *testing.T) {
	img, _ := decode(pngOf(t, 200, 100))
	lines := halfBlocks(img, 20, 100)
	if len(lines) != 5 { // 20 wide → 10 pixels tall → 5 rows of 2
		t.Fatalf("got %d rows, want 5", len(lines))
	}
	if w := ansi.StringWidth(lines[0]); w != 20 {
		t.Fatalf("row is %d wide, want 20", w)
	}
}

func TestImageFitsHeight(t *testing.T) {
	img, _ := decode(pngOf(t, 100, 400))
	lines := halfBlocks(img, 80, 10)
	if len(lines) != 10 {
		t.Fatalf("got %d rows, want 10", len(lines))
	}
	if w := ansi.StringWidth(lines[0]); w > 5 { // 10 rows = 20 px tall, so 100×400 becomes 5 wide
		t.Fatalf("row is %d wide; a tall picture should be narrow", w)
	}
}

func TestSmallImageIsNotEnlarged(t *testing.T) {
	img, _ := decode(pngOf(t, 4, 4))
	if lines := halfBlocks(img, 80, 40); len(lines) != 2 || ansi.StringWidth(lines[0]) != 4 {
		t.Fatalf("4×4 picture drawn as %d rows of %d", len(lines), ansi.StringWidth(lines[0]))
	}
}

func TestTransparentPixelsShowBackground(t *testing.T) {
	code, cell := cellFor(color.RGBA{}, color.RGBA{})
	if code != "" || cell != " " {
		t.Fatalf("fully transparent: %q %q", code, cell)
	}
	if _, cell := cellFor(color.RGBA{}, color.RGBA{1, 2, 3, 255}); cell != "▄" {
		t.Fatalf("transparent top: %q, want ▄", cell)
	}
}

func TestMissingImage(t *testing.T) {
	plain, _ := renderNote(t, filepath.Join(t.TempDir(), "n.md"), "![gone](nope.png)", -1)
	if !strings.Contains(plain, "gone — not found") {
		t.Fatalf("no explanation:\n%s", plain)
	}
}

func TestNotAnImage(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644)
	plain, _ := renderNote(t, filepath.Join(dir, "n.md"), "![logo](x.svg)", -1)
	if !strings.Contains(plain, "SVG can't be shown") {
		t.Fatalf("no explanation:\n%s", plain)
	}
}

func TestImageInCodeBlockIsText(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	plain, _ := renderNote(t, name, "```\n![a cat](cat.png)\n```", -1)
	if strings.Contains(plain, "▀") || !strings.Contains(plain, "![a cat](cat.png)") {
		t.Fatalf("image inside a code block should stay text:\n%s", plain)
	}
}

func TestInlineImageIsNotDrawn(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	plain, _ := renderNote(t, name, "see ![a cat](cat.png) here", -1)
	if strings.Contains(plain, "▀") {
		t.Fatalf("only images on their own line are drawn:\n%s", plain)
	}
}

func TestCursorOnImageLine(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	plain, _ := renderNote(t, name, "text\n\n![a cat](cat.png)", 2)
	if !strings.Contains(plain, CursorMark+"a cat") {
		t.Fatalf("cursor should show on the caption:\n%s", plain)
	}
	if !strings.Contains(plain, "▀") {
		t.Fatalf("the mark broke the image:\n%s", plain)
	}
}

func TestImageFromURL(t *testing.T) {
	data := pngOf(t, 8, 8)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/missing.png" {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer srv.Close()

	md := "![remote](" + srv.URL + "/cat.png)"
	plain, _ := renderNote(t, "", md, -1)
	if !strings.Contains(plain, "▀") {
		t.Fatalf("URL image not drawn:\n%s", plain)
	}
	renderNote(t, "", md, -1)
	if n := hits.Load(); n != 1 {
		t.Fatalf("downloaded %d times; should be cached", n)
	}

	plain, _ = renderNote(t, "", "![x]("+srv.URL+"/missing.png)", -1)
	if !strings.Contains(plain, "404") {
		t.Fatalf("no explanation for a failed download:\n%s", plain)
	}
}

func TestEditedImageIsReloaded(t *testing.T) {
	name := noteWithImage(t, 10, 10)
	_, before := renderNote(t, name, "![a](cat.png)", -1)

	// replace it with a solid green picture
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for i := range img.Pix {
		img.Pix[i] = []byte{0, 255, 0, 255}[i%4]
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	path := filepath.Join(filepath.Dir(name), "cat.png")
	os.WriteFile(path, buf.Bytes(), 0o644)
	os.Chtimes(path, timeLater(), timeLater())

	_, after := renderNote(t, name, "![a](cat.png)", -1)
	if before == after || !strings.Contains(after, "38;2;0;255;0") {
		t.Fatal("changed picture wasn't reloaded")
	}
}

func timeLater() time.Time { return time.Now().Add(time.Hour) }
