package importer

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeDocx makes a minimal .docx whose body is the given WordprocessingML.
func writeDocx(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "doc.docx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, _ := z.Create("word/document.xml")
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>%s</w:body></w:document>`, body)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

func p(style, runs string) string {
	props := ""
	if style != "" {
		props = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
	}
	return "<w:p>" + props + runs + "</w:p>"
}

func r(text string, props ...string) string {
	return "<w:r><w:rPr>" + strings.Join(props, "") + `</w:rPr><w:t xml:space="preserve">` + text + "</w:t></w:r>"
}

func li(text string) string {
	return `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr>` + r(text) + "</w:p>"
}

func TestDocx(t *testing.T) {
	body := p("Title", r("Report")) +
		p("Heading2", r("Intro", "<w:b/>")) +
		p("", r("Plain and ")+r("bold", "<w:b/>")+r(" and ")+r("ital", "<w:i/>")+r("ic", "<w:i/>")+r(".")) +
		p("", r("not bold", `<w:b w:val="0"/>`)) +
		li("first") + li("second") +
		p("", r("# not a heading, 2*3")) +
		`<w:tbl><w:tr><w:tc>` + p("", r("name")) + `</w:tc><w:tc>` + p("", r("qty")) + `</w:tc></w:tr>` +
		`<w:tr><w:tc>` + p("", r("apple")) + `</w:tc><w:tc>` + p("", r("3")) + `</w:tc></w:tr></w:tbl>` +
		p("", r("after the table"))

	got, err := ToMarkdown(writeDocx(t, body))
	if err != nil {
		t.Fatal(err)
	}
	want := `# Report

## Intro

Plain and **bold** and *italic*.

not bold

- first
- second

\# not a heading, 2\*3

| name | qty |
| --- | --- |
| apple | 3 |

after the table
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDocxSpacesStayOutsideMarkers(t *testing.T) {
	got, err := ToMarkdown(writeDocx(t, p("", r("a")+r(" bold ", "<w:b/>")+r("b"))))
	if err != nil {
		t.Fatal(err)
	}
	if got != "a **bold** b\n" {
		t.Fatalf("got %q", got)
	}
}

func TestDocxNotAWordFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fake.docx")
	os.WriteFile(path, []byte("hello"), 0o644)
	if _, err := ToMarkdown(path); err == nil {
		t.Fatal("expected an error for a file that isn't a zip")
	}
}

// writePDF makes a one-page PDF; each line is "x y text" in points.
func writePDF(t *testing.T, lines ...string) string {
	t.Helper()
	var content strings.Builder
	content.WriteString("BT /F1 12 Tf\n")
	for _, l := range lines {
		var x, y int
		var text string
		fmt.Sscanf(l, "%d %d", &x, &y)
		text = strings.SplitN(l, " ", 3)[2]
		fmt.Fprintf(&content, "1 0 0 1 %d %d Tm (%s) Tj\n", x, y, text)
	}
	content.WriteString("ET")

	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", content.Len(), content.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)

	path := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPDF(t *testing.T) {
	path := writePDF(t,
		"72 720 First line of the",
		"72 706 first paragraph.",
		"72 692 Still the first.",
		"72 650 # Second paragraph",
	)
	got, err := ToMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "First line of the\nfirst paragraph.\nStill the first.\n\n\\# Second paragraph\n"
	if got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestPDFBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.pdf")
	os.WriteFile(path, []byte("%PDF-1.4 garbage"), 0o644)
	if _, err := ToMarkdown(path); err == nil {
		t.Fatal("expected an error for a broken PDF")
	}
}

func TestSupported(t *testing.T) {
	for path, want := range map[string]bool{
		"a.pdf": true, "A.PDF": true, "b.docx": true,
		"c.doc": false, "d.md": false, "e": false,
	} {
		if got := Supported(path); got != want {
			t.Errorf("Supported(%q) = %v, want %v", path, got, want)
		}
	}
}
