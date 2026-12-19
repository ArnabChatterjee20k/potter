// Package importer turns documents potter can't edit directly (PDF, Word)
// into markdown, so they can be read, edited and saved as a note.
package importer

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ledongthuc/pdf"
)

// Supported reports whether path is a document ToMarkdown can convert.
func Supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf", ".docx":
		return true
	}
	return false
}

// ToMarkdown converts the document at path to markdown.
func ToMarkdown(path string) (string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		return pdfToMarkdown(path)
	case ".docx":
		return docxToMarkdown(path)
	}
	return "", fmt.Errorf("can't import %s files", filepath.Ext(path))
}

// ---- PDF ----

// pdfToMarkdown extracts the text of each page. PDFs only store positioned
// text, so paragraphs are guessed from larger gaps between lines, and pages
// are separated by a rule.
func pdfToMarkdown(path string) (md string, err error) {
	defer func() { // the PDF library panics on some malformed files
		if r := recover(); r != nil {
			err = fmt.Errorf("reading %s: %v", filepath.Base(path), r)
		}
	}()

	f, r, err := pdf.Open(path)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", filepath.Base(path), err)
	}
	defer f.Close()

	var pages []string
	for i := 1; i <= r.NumPage(); i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		rows, err := p.GetTextByRow()
		if err != nil {
			return "", fmt.Errorf("reading page %d: %w", i, err)
		}
		if text := pageText(rows); text != "" {
			pages = append(pages, text)
		}
	}
	if len(pages) == 0 {
		return "", errors.New("no text found (a scanned PDF has only images)")
	}
	return strings.Join(pages, "\n\n---\n\n") + "\n", nil
}

// pageText joins a page's rows (top to bottom) into paragraphs.
func pageText(rows pdf.Rows) string {
	type line struct {
		y    int64
		text string
	}
	var lines []line
	for _, row := range rows {
		var b strings.Builder
		for _, t := range row.Content {
			b.WriteString(t.S)
		}
		if s := strings.TrimSpace(b.String()); s != "" {
			lines = append(lines, line{row.Position, escapeMarkdown(s, true)})
		}
	}
	if len(lines) == 0 {
		return ""
	}

	// The usual distance between lines; noticeably more means a new paragraph.
	var gaps []int64
	for i := 1; i < len(lines); i++ {
		gaps = append(gaps, lines[i-1].y-lines[i].y)
	}
	slices.Sort(gaps)
	normal := int64(0)
	if len(gaps) > 0 {
		normal = gaps[len(gaps)/2]
	}

	var b strings.Builder
	b.WriteString(lines[0].text)
	for i := 1; i < len(lines); i++ {
		if gap := lines[i-1].y - lines[i].y; normal > 0 && gap*2 > normal*3 {
			b.WriteString("\n\n")
		} else {
			b.WriteString("\n") // same paragraph: markdown joins the lines
		}
		b.WriteString(lines[i].text)
	}
	return b.String()
}

// ---- Word (.docx) ----

// docxToMarkdown reads word/document.xml: headings, lists, bold/italic and
// tables become markdown; everything else becomes plain paragraphs.
func docxToMarkdown(path string) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", filepath.Base(path), err)
	}
	defer z.Close()

	var doc *zip.File
	for _, f := range z.File {
		if f.Name == "word/document.xml" {
			doc = f
		}
	}
	if doc == nil {
		return "", fmt.Errorf("%s is not a Word document", filepath.Base(path))
	}
	rc, err := doc.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	return documentXMLToMarkdown(rc)
}

type segment struct {
	text         string
	bold, italic bool
}

type paragraph struct {
	style    string // pStyle, e.g. "Heading1"
	listItem bool
	segments []segment
}

func documentXMLToMarkdown(r io.Reader) (string, error) {
	dec := xml.NewDecoder(r)

	var (
		blocks []string // finished paragraphs and tables

		para   *paragraph
		inRun  bool
		inText bool
		bold   bool
		italic bool

		table  [][]string // rows of cells, while inside <w:tbl>
		cell   []string   // paragraphs of the current cell
		inCell bool
		depth  int // nested tables are flattened into their cell
	)

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("reading the document: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tbl":
				depth++
				if depth == 1 {
					table = nil
				}
			case "tr":
				if depth == 1 {
					table = append(table, nil)
				}
			case "tc":
				if depth == 1 {
					inCell, cell = true, nil
				}
			case "p":
				para = &paragraph{}
			case "pStyle":
				if para != nil {
					para.style = attr(t, "val")
				}
			case "numPr":
				if para != nil {
					para.listItem = true
				}
			case "r":
				inRun, bold, italic = true, false, false
			case "b":
				if inRun {
					bold = on(t)
				}
			case "i":
				if inRun {
					italic = on(t)
				}
			case "t":
				inText = true
			case "tab":
				if inRun && para != nil {
					para.segments = append(para.segments, segment{text: " ", bold: bold, italic: italic})
				}
			case "br", "cr":
				if inRun && para != nil {
					para.segments = append(para.segments, segment{text: "\n", bold: bold, italic: italic})
				}
			}

		case xml.CharData:
			if inText && para != nil {
				para.segments = append(para.segments, segment{text: string(t), bold: bold, italic: italic})
			}

		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "r":
				inRun = false
			case "p":
				if para == nil {
					break
				}
				if inCell {
					if s := strings.TrimSpace(inline(para.segments)); s != "" {
						cell = append(cell, s)
					}
				} else if s := para.markdown(); s != "" {
					blocks = append(blocks, s)
				}
				para = nil
			case "tc":
				if depth == 1 && len(table) > 0 {
					row := &table[len(table)-1]
					*row = append(*row, strings.Join(cell, " "))
					inCell = false
				}
			case "tbl":
				depth--
				if depth == 0 {
					if s := markdownTable(table); s != "" {
						blocks = append(blocks, s)
					}
				}
			}
		}
	}
	return joinBlocks(blocks), nil
}

// joinBlocks separates blocks with blank lines, but keeps list items of the
// same list together.
func joinBlocks(blocks []string) string {
	var b strings.Builder
	for i, s := range blocks {
		if i > 0 {
			if strings.HasPrefix(s, "- ") && strings.HasPrefix(blocks[i-1], "- ") {
				b.WriteString("\n")
			} else {
				b.WriteString("\n\n")
			}
		}
		b.WriteString(s)
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String() + "\n"
}

func (p *paragraph) markdown() string {
	text := strings.TrimSpace(inline(p.segments))
	if text == "" {
		return ""
	}
	if level := headingLevel(p.style); level > 0 {
		// headings are one line, and their own bold is implied
		plain := strings.TrimSpace(strings.ReplaceAll(inline(unstyled(p.segments)), "\n", " "))
		return strings.Repeat("#", level) + " " + plain
	}
	if p.listItem {
		return "- " + strings.ReplaceAll(text, "\n", "\n  ")
	}
	return escapeLineStart(text)
}

// escapeLineStart stops a paragraph starting with #, >, + or - from turning
// into a heading, quote or list.
func escapeLineStart(s string) string {
	if s != "" && strings.ContainsRune("#>+-", rune(s[0])) {
		return `\` + s
	}
	return s
}

// headingLevel maps Word styles ("Title", "Heading1".."Heading6") to # levels.
func headingLevel(style string) int {
	s := strings.ToLower(style)
	if s == "title" {
		return 1
	}
	if rest, ok := strings.CutPrefix(s, "heading"); ok && len(rest) == 1 && rest[0] >= '1' && rest[0] <= '6' {
		return int(rest[0] - '0')
	}
	return 0
}

func unstyled(segs []segment) []segment {
	out := make([]segment, len(segs))
	for i, s := range segs {
		out[i] = segment{text: s.text}
	}
	return out
}

// inline turns styled segments into markdown, merging neighbours with the
// same style (Word splits text into many runs) and keeping spaces outside
// the ** and * markers, where markdown needs them.
func inline(segs []segment) string {
	var merged []segment
	for _, s := range segs {
		if n := len(merged); n > 0 && merged[n-1].bold == s.bold && merged[n-1].italic == s.italic {
			merged[n-1].text += s.text
			continue
		}
		merged = append(merged, s)
	}

	var b strings.Builder
	for _, s := range merged {
		text := escapeMarkdown(s.text, false)
		marker := ""
		if s.bold {
			marker += "**"
		}
		if s.italic {
			marker += "*"
		}
		core := strings.TrimSpace(text)
		if marker == "" || core == "" {
			b.WriteString(text)
			continue
		}
		lead := text[:len(text)-len(strings.TrimLeft(text, " \t\n"))]
		trail := text[len(strings.TrimRight(text, " \t\n")):]
		b.WriteString(lead + marker + core + reverse(marker) + trail)
	}
	return b.String()
}

func reverse(marker string) string {
	r := []rune(marker)
	slices.Reverse(r)
	return string(r)
}

func markdownTable(rows [][]string) string {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	var b strings.Builder
	write := func(r []string) {
		b.WriteString("|")
		for i := range cols {
			c := ""
			if i < len(r) {
				c = strings.ReplaceAll(r[i], "|", `\|`)
			}
			b.WriteString(" " + c + " |")
		}
		b.WriteString("\n")
	}
	write(rows[0])
	b.WriteString("|" + strings.Repeat(" --- |", cols) + "\n")
	for _, r := range rows[1:] {
		write(r)
	}
	return strings.TrimRight(b.String(), "\n")
}

func attr(e xml.StartElement, local string) string {
	for _, a := range e.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// on reads a toggle like <w:b/> (on) or <w:b w:val="0"/> (off).
func on(e xml.StartElement) bool {
	switch attr(e, "val") {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

// escapeMarkdown stops document text from being read as markdown syntax.
// lineStart also escapes characters that only matter at the start of a line.
func escapeMarkdown(s string, lineStart bool) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\`*_[]<", r) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	if lineStart {
		return escapeLineStart(b.String())
	}
	return b.String()
}
