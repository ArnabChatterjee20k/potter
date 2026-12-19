package preview

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const flow = "```mermaid\ngraph LR\nA[Start] --> B{Ok?}\nB -->|yes| C[Done]\n```"

func TestFlowchartIsDrawn(t *testing.T) {
	plain, _ := shown(t, "", "# Plan\n\n"+flow+"\n\nafter", -1, 0)
	for _, want := range []string{"│ Start ├", "Ok?", "yes", "Done", "after"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "-->") {
		t.Fatalf("source shown instead of the diagram:\n%s", plain)
	}
}

func TestSequenceDiagramIsDrawn(t *testing.T) {
	plain, _ := shown(t, "", "```mermaid\nsequenceDiagram\nAlice->>Bob: Hi\n```", -1, 0)
	if !strings.Contains(plain, "│ Alice │") || !strings.Contains(plain, "►") {
		t.Fatalf("sequence diagram not drawn:\n%s", plain)
	}
}

func TestBrokenDiagramShowsSourceAndWhy(t *testing.T) {
	plain, _ := shown(t, "", "```mermaid\ngraph XX\nA-->B\n```", -1, 0)
	if !strings.Contains(plain, "diagram: unsupported graph direction 'XX'") {
		t.Fatalf("no reason given:\n%s", plain)
	}
	if !strings.Contains(plain, "A-->B") {
		t.Fatalf("source should still be shown:\n%s", plain)
	}
}

func TestOtherCodeBlocksUntouched(t *testing.T) {
	md := "```go\nx := 1\n```\n\n```\ngraph LR\nA-->B\n```"
	if got := renderDiagrams(md, 80); got != md {
		t.Fatalf("changed a non-mermaid block:\n%s", got)
	}
}

func TestCursorInDiagramSource(t *testing.T) {
	plain, _ := shown(t, "", "intro\n\n"+flow, 4, 3) // on "A[Start] --> ..."
	if !strings.Contains(plain, "│ Start ├") {
		t.Fatalf("the mark broke the diagram:\n%s", plain)
	}
	if !strings.Contains(plain, CursorMark) {
		t.Fatalf("cursor mark not shown:\n%s", plain)
	}
}

func TestWideDiagramFitsWidth(t *testing.T) {
	src := "```mermaid\ngraph LR\nA[First step] --> B[Second step] --> C[Third step] --> D[Fourth step] --> E[Fifth step]\n```"
	lines, err := render(request{text: src, width: 60})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > 60 {
			t.Fatalf("line %d wide in a 60-column view:\n%s", w, ansi.Strip(strings.Join(lines, "\n")))
		}
	}
}

func TestUnclosedMermaidBlockIsLeftAlone(t *testing.T) {
	md := "```mermaid\ngraph LR\nA-->B"
	if got := renderDiagrams(md, 80); got != md {
		t.Fatalf("got:\n%s", got)
	}
}
