package preview

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/AlexanderGrooff/mermaid-ascii/pkg/diagram"
	mermaid "github.com/AlexanderGrooff/mermaid-ascii/pkg/render"
	"github.com/sirupsen/logrus"
)

func init() {
	// The diagram library logs through logrus to stderr, which would draw
	// over the TUI.
	logrus.SetOutput(io.Discard)
}

// renderDiagrams replaces ```mermaid blocks with the diagram drawn in text
// (flowcharts/graphs, sequence and ER diagrams). A diagram that can't be
// drawn keeps its source, with the reason above it.
func renderDiagrams(md string, width int) string {
	lines := strings.Split(md, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		fence, info, ok := openingFence(lines[i])
		if !ok {
			out = append(out, lines[i])
			continue
		}
		end := closingFence(lines, i+1, fence)
		lang := strings.ToLower(strings.TrimSpace(strings.Replace(info, CursorMark, "", 1)))
		if lang != "mermaid" || end == -1 {
			// not a diagram: copy the block as it is
			if end == -1 {
				end = len(lines) - 1
			}
			out = append(out, lines[i:end+1]...)
			i = end
			continue
		}

		src := strings.Join(lines[i+1:end], "\n")
		mark := strings.Contains(src, CursorMark) || strings.Contains(lines[i], CursorMark) || strings.Contains(lines[end], CursorMark)
		src = strings.ReplaceAll(src, CursorMark, "")

		drawn, err := drawDiagram(src, width)
		if err != nil {
			out = append(out, "> ⚠ diagram: "+err.Error(), "", fence+"mermaid")
			out = append(out, strings.Split(src, "\n")...)
		} else {
			f := fenceFor(drawn)
			out = append(out, f)
			out = append(out, strings.Split(drawn, "\n")...)
			fence = f
		}
		out = append(out, fence)
		if mark {
			// the cursor is somewhere in the diagram's source: show it below
			out = append(out, "", CursorMark)
		}
		i = end
	}
	return strings.Join(out, "\n")
}

// closingFence finds the line closing a block opened with fence, or -1.
func closingFence(lines []string, from int, fence string) int {
	for j := from; j < len(lines); j++ {
		t := strings.TrimSpace(strings.Replace(lines[j], CursorMark, "", 1))
		if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
			return j
		}
	}
	return -1
}

// maxCached diagrams are kept; then the cache starts over.
const maxCached = 32

var (
	diagramMu    sync.Mutex
	diagramCache = map[string]diagramResult{}
)

type diagramResult struct {
	out string
	err error
}

// drawDiagram renders mermaid source, fitted to width where the library can.
// Results are cached: the view re-renders on every keystroke.
func drawDiagram(src string, width int) (string, error) {
	key := fmt.Sprint(width, "\x00", src)
	diagramMu.Lock()
	r, ok := diagramCache[key]
	diagramMu.Unlock()
	if ok {
		return r.out, r.err
	}

	r.out, r.err = drawUncached(src, width)
	diagramMu.Lock()
	if len(diagramCache) >= maxCached {
		clear(diagramCache)
	}
	diagramCache[key] = r
	diagramMu.Unlock()
	return r.out, r.err
}

func drawUncached(src string, width int) (out string, err error) {
	defer func() { // the library panics on a few inputs
		if p := recover(); p != nil {
			out, err = "", fmt.Errorf("%v", p)
		}
	}()
	if strings.TrimSpace(src) == "" {
		return "", fmt.Errorf("empty")
	}
	cfg := diagram.DefaultConfig()
	if width > 0 {
		cfg.MaxWidth = max(20, width-6) // page margin and code block padding
	}
	out, err = mermaid.RenderDiagram(src, cfg)
	if err != nil {
		// "failed to parse graph diagram: unsupported graph type ..." → keep the useful part
		msg := err.Error()
		if _, rest, ok := strings.Cut(msg, ": "); ok && strings.HasPrefix(msg, "failed") {
			msg = rest
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimRight(out, "\n "), nil
}
