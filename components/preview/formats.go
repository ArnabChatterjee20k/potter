package preview

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/alecthomas/chroma/v2/lexers"
)

// document is a file's text turned into markdown for rendering.
type document struct {
	markdown string
	// rowOffset is how many lines were added above the file's first line
	// (e.g. the opening ``` of a code block), to place the cursor mark.
	rowOffset int
	// cursor is false when the text was reformatted (a CSV table, pretty
	// JSON), so the editor's row/col no longer point anywhere shown.
	cursor bool
	// exact puts the cursor mark exactly at the column. Markdown nudges it
	// past "# " and "- " so headings and lists keep rendering; code doesn't.
	exact bool
	// images draws ![alt](src) lines as pictures (markdown only).
	images bool
}

// AsMarkdown returns a file's text as the markdown the preview renders: code
// files in a code block, CSV as a table, mermaid diagrams drawn. For showing
// the same thing elsewhere, like the browser view.
func AsMarkdown(name, text string, width int) string {
	doc := toDocument(name, text)
	if doc.images { // markdown
		return renderDiagrams(doc.markdown, width)
	}
	return doc.markdown
}

// toDocument decides how to show a file from its name: markdown as itself,
// JSON and CSV specially, and anything else chroma recognises as
// highlighted code. Untitled notes (no name) are markdown.
func toDocument(name, text string) document {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case isMarkdown(ext):
		return document{markdown: tagCodeFences(text), cursor: true, images: true}
	case ext == ".json":
		return jsonDocument(text)
	case ext == ".csv":
		return tableDocument(text, ',')
	case ext == ".tsv":
		return tableDocument(text, '\t')
	}
	return codeDocument(text, languageFor(name))
}

func isMarkdown(ext string) bool {
	switch ext {
	case "", ".md", ".markdown", ".mdown", ".mkd", ".mkdn":
		return true
	}
	return false
}

// languageFor names the chroma lexer for a file, or "" for plain text.
func languageFor(name string) string {
	l := lexers.Match(filepath.Base(name))
	if l == nil {
		return ""
	}
	cfg := l.Config()
	if strings.EqualFold(cfg.Name, "plaintext") || len(cfg.Aliases) == 0 {
		return ""
	}
	return cfg.Aliases[0]
}

// codeDocument shows text as one highlighted code block.
func codeDocument(text, lang string) document {
	fence := fenceFor(text)
	return document{
		markdown:  fence + lang + "\n" + text + "\n" + fence,
		rowOffset: 1,
		cursor:    true,
		exact:     true,
	}
}

// fenceFor returns a ``` fence longer than any run of backticks in text, so
// text containing ``` can't close the block early.
func fenceFor(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", max(3, longest+1))
}

// ---- JSON ----

// minifiedWidth: JSON on one line longer than this is pretty-printed.
const minifiedWidth = 120

func jsonDocument(text string) document {
	if strings.TrimSpace(text) == "" {
		return codeDocument(text, "json")
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		// Show the text as typed, with what's wrong above it.
		doc := codeDocument(text, "json")
		warning := "> ⚠ invalid JSON: " + jsonError(text, err)
		doc.markdown = warning + "\n\n" + doc.markdown
		doc.rowOffset += 2
		return doc
	}
	if !strings.Contains(strings.TrimSpace(text), "\n") && len(text) > minifiedWidth {
		var out bytes.Buffer
		if json.Indent(&out, []byte(text), "", "  ") == nil {
			doc := codeDocument(out.String(), "json")
			doc.cursor = false // reformatted: rows no longer match
			return doc
		}
	}
	return codeDocument(text, "json")
}

// jsonError describes err with a line:char position when it has one.
func jsonError(text string, err error) string {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		line, col := position(text, int(syntax.Offset))
		return fmt.Sprintf("line %d:%d: %s", line, col, syntax.Error())
	}
	var typ *json.UnmarshalTypeError
	if errors.As(err, &typ) {
		line, col := position(text, int(typ.Offset))
		return fmt.Sprintf("line %d:%d: %s", line, col, typ.Error())
	}
	return err.Error()
}

// position converts a byte offset into a 1-based line and character.
func position(text string, offset int) (line, col int) {
	offset = max(0, min(offset, len(text)))
	before := text[:offset]
	line = strings.Count(before, "\n") + 1
	col = len([]rune(before[strings.LastIndex(before, "\n")+1:]))
	return line, max(1, col)
}

// ---- CSV / TSV ----

func tableDocument(text string, sep rune) document {
	if strings.TrimSpace(text) == "" {
		return document{markdown: text}
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = sep
	r.FieldsPerRecord = -1 // rows may have different lengths
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil || len(rows) == 0 {
		doc := codeDocument(text, "")
		if err != nil {
			doc.markdown = "> ⚠ couldn't read as a table: " + err.Error() + "\n\n" + doc.markdown
			doc.rowOffset += 2
		}
		return doc
	}

	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	var b strings.Builder
	writeRow := func(row []string) {
		b.WriteString("|")
		for i := range cols {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			cell = strings.ReplaceAll(cell, "|", `\|`)
			cell = strings.ReplaceAll(cell, "\n", " ")
			b.WriteString(" " + cell + " |")
		}
		b.WriteString("\n")
	}
	writeRow(rows[0])
	b.WriteString("|" + strings.Repeat(" --- |", cols) + "\n")
	for _, row := range rows[1:] {
		writeRow(row)
	}
	return document{markdown: b.String()} // a table: no cursor mark
}
