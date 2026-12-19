package search

import (
	"fmt"
	"io"

	"charm.land/bubbles/v2/list"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// delegate draws each row. It's the default delegate except for one thing:
// the default never highlights the selected row while the filter box is
// active (and greys out every row while it's empty). Search is always in
// filter mode, so with it you couldn't see the cursor move.
type delegate struct {
	list.DefaultDelegate
}

func newDelegate() delegate {
	return delegate{list.NewDefaultDelegate()}
}

func (d delegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	it, ok := item.(Item)
	if !ok || m.Width() <= 0 {
		return
	}
	s := &d.Styles

	titleStyle, descStyle := s.NormalTitle, s.NormalDesc
	if index == m.Index() {
		titleStyle, descStyle = s.SelectedTitle, s.SelectedDesc
	}

	width := m.Width() - titleStyle.GetHorizontalPadding()
	title := ansi.Truncate(it.Title(), width, "…")
	desc := ansi.Truncate(it.Description(), width, "…")

	// Underline the letters the fuzzy filter matched.
	if m.FilterValue() != "" {
		if matched := m.MatchesForItem(index); len(matched) > 0 {
			plain := titleStyle.Inline(true)
			title = lipgloss.StyleRunes(title, matched, plain.Inherit(s.FilterMatch), plain)
		}
	}

	fmt.Fprintf(w, "%s\n%s", titleStyle.Render(title), descStyle.Render(desc)) //nolint:errcheck
}
