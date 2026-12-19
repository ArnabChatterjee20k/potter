package preview

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// shown renders text as the named file and returns it without colours.
func shown(t *testing.T, name, text string, row, col int) (plain, colored string) {
	t.Helper()
	lines, err := render(request{name: name, text: text, row: row, col: col, width: 80, withMark: row >= 0})
	if err != nil {
		t.Fatal(err)
	}
	colored = strings.Join(lines, "\n")
	return ansi.Strip(colored), colored
}

func TestLanguageFor(t *testing.T) {
	for name, want := range map[string]string{
		"main.go":       "go",
		"script.py":     "python",
		"config.yaml":   "yaml",
		"Dockerfile":    "docker",
		"notes.txt":     "",
		"no-extension":  "",
		`C:\dir\app.js`: "js",
	} {
		if got := languageFor(name); got != want {
			t.Errorf("languageFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMarkdownIsDefault(t *testing.T) {
	for _, name := range []string{"", "a.md", "A.MARKDOWN", "untitled-1.md"} {
		if doc := toDocument(name, "# hi"); doc.markdown != "# hi" || doc.exact {
			t.Errorf("%q: not treated as markdown: %+v", name, doc)
		}
	}
}

func TestCodeFileIsHighlighted(t *testing.T) {
	plain, colored := shown(t, "main.go", "package main\n\nfunc main() {}", -1, 0)
	if !strings.Contains(plain, "func main() {}") {
		t.Fatalf("code missing:\n%s", plain)
	}
	if n := strings.Count(colored, "\x1b[38;2;"); n < 3 {
		t.Fatalf("expected highlighting, found %d coloured spans", n)
	}
	if strings.Contains(plain, "```") {
		t.Fatalf("fence shown as text:\n%s", plain)
	}
}

func TestCodeCursorIsExact(t *testing.T) {
	// "# comment" in Python must not move the mark past "# " like a heading
	plain, _ := shown(t, "a.py", "x = 1\n# comment", 1, 0)
	if !strings.Contains(plain, CursorMark+"# comment") {
		t.Fatalf("cursor not at the start of the comment:\n%s", plain)
	}
}

func TestCodeContainingFences(t *testing.T) {
	text := "a = '''\n```\nnot the end\n```\n'''"
	plain, _ := shown(t, "x.py", text, -1, 0)
	if !strings.Contains(plain, "not the end") || !strings.Contains(plain, "```") {
		t.Fatalf("inner ``` closed the block early:\n%s", plain)
	}
}

func TestJSONValid(t *testing.T) {
	plain, colored := shown(t, "a.json", "{\n  \"a\": 1\n}", 1, 2)
	if strings.Contains(plain, "invalid") {
		t.Fatalf("valid JSON flagged:\n%s", plain)
	}
	if !strings.Contains(plain, "  "+CursorMark+"\"a\": 1") {
		t.Fatalf("cursor mark not on line 2:\n%s", plain)
	}
	if strings.Count(colored, "\x1b[38;2;") < 2 {
		t.Fatal("JSON not highlighted")
	}
}

func TestJSONInvalidShowsWhere(t *testing.T) {
	plain, _ := shown(t, "a.json", "{\n  \"a\": 1,\n}", 0, 0)
	if !strings.Contains(plain, "invalid JSON: line 3:1") {
		t.Fatalf("no error with its position:\n%s", plain)
	}
	if !strings.Contains(plain, `"a": 1,`) {
		t.Fatalf("the text itself should still be shown:\n%s", plain)
	}
}

func TestJSONMinifiedIsPrettyPrinted(t *testing.T) {
	long := `{"name":"potter","tags":["a","b","c"],"nested":{"x":1,"y":2},"text":"` + strings.Repeat("z", 100) + `"}`
	doc := toDocument("a.json", long)
	if !strings.Contains(doc.markdown, "\n  \"name\": \"potter\",") {
		t.Fatalf("not pretty-printed:\n%s", doc.markdown)
	}
	if doc.cursor {
		t.Fatal("reformatted JSON can't show the cursor")
	}
}

func TestCSVTable(t *testing.T) {
	plain, _ := shown(t, "data.csv", "name,qty\napple,3\n\"pear, green\",5\nshort", 0, 0)
	for _, want := range []string{"name", "qty", "apple", "pear, green", "short"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, CursorMark) {
		t.Fatal("a table can't show the cursor")
	}
	if !strings.ContainsAny(plain, "│|") {
		t.Fatalf("not drawn as a table:\n%s", plain)
	}
}

func TestCSVPipesAreEscaped(t *testing.T) {
	doc := toDocument("a.csv", "a|b,c")
	if !strings.Contains(doc.markdown, `a\|b`) {
		t.Fatalf("| in a cell would split the column:\n%s", doc.markdown)
	}
}

func TestTSV(t *testing.T) {
	doc := toDocument("a.tsv", "x\ty\n1\t2")
	if !strings.HasPrefix(doc.markdown, "| x | y |") {
		t.Fatalf("tabs not used as separator:\n%s", doc.markdown)
	}
}

func TestPosition(t *testing.T) {
	text := "ab\ncdé\nf"
	for _, tt := range []struct{ off, line, col int }{
		{0, 1, 1}, {1, 1, 1}, {2, 1, 2}, {3, 2, 1}, {7, 2, 3}, {99, 3, 1},
	} {
		if l, c := position(text, tt.off); l != tt.line || c != tt.col {
			t.Errorf("position(%d) = %d:%d, want %d:%d", tt.off, l, c, tt.line, tt.col)
		}
	}
}
