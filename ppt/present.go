package ppt

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ArnabChatterjee20k/potter/components/preview"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Presenter shows slides full-screen, one at a time.
type Presenter struct {
	dir    string
	slides []Slide
	at     int // current slide
	view   preview.Model
	width  int
	status string // e.g. "reloaded", or why a reload failed
}

func NewPresenter(dir string, slides []Slide) Presenter {
	return Presenter{dir: dir, slides: slides, view: preview.InitialModel()}
}

func (p Presenter) Init() tea.Cmd { return nil }

func (p Presenter) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width = msg.Width
		p.view.SetSize(msg.Width, msg.Height-1) // 1 row for the footer
		return p, p.show()

	case preview.RenderedMsg:
		var cmd tea.Cmd
		p.view, cmd = p.view.Update(msg)
		return p, cmd

	case tea.KeyPressMsg:
		p.status = ""
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return p, tea.Quit
		case "right", "l", "space", "enter", "pgdown", "n":
			return p.goTo(p.at + 1)
		case "left", "h", "backspace", "pgup", "p":
			return p.goTo(p.at - 1)
		case "home", "g":
			return p.goTo(0)
		case "end", "G":
			return p.goTo(len(p.slides) - 1)
		case "down", "j":
			p.view.Scroll(1) // for a slide taller than the screen
		case "up", "k":
			p.view.Scroll(-1)
		case "r": // pick up edits made in another window
			return p.reload()
		}
	}
	return p, nil
}

func (p Presenter) goTo(i int) (tea.Model, tea.Cmd) {
	i = max(0, min(i, len(p.slides)-1))
	if i == p.at {
		return p, nil
	}
	p.at = i
	p.view.ResetScroll()
	return p, p.show()
}

func (p Presenter) reload() (tea.Model, tea.Cmd) {
	slides, err := Load(p.dir)
	if err != nil {
		p.status = "reload failed: " + err.Error()
		return p, nil
	}
	p.slides = slides
	p.at = min(p.at, len(slides)-1)
	p.status = "reloaded"
	return p, p.show()
}

// show asks the preview to render the current slide (no cursor mark).
func (p *Presenter) show() tea.Cmd {
	s := p.slides[p.at]
	text := s.Text
	if s.Err != nil {
		text = "> ⚠ can't read " + s.Name + ": " + errorText(s.Err)
	}
	return p.view.Show(s.Path, text, -1, 0)
}

func errorText(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return "file not found"
	}
	return err.Error()
}

func (p Presenter) View() tea.View {
	faint := lipgloss.NewStyle().Faint(true)
	left := fmt.Sprintf(" %d/%d  %s", p.at+1, len(p.slides), p.slides[p.at].Name)
	if p.status != "" {
		left += "  · " + p.status
	}
	right := "←/→ slides · ↑/↓ scroll · r reload · q quit "
	gap := max(1, p.width-lipgloss.Width(left)-lipgloss.Width(right))
	footer := faint.Render(left + spaces(gap) + right)
	if p.width > 0 {
		footer = lipgloss.NewStyle().MaxWidth(p.width).Render(footer)
	}

	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, p.view.View(), footer))
	v.AltScreen = true
	return v
}

func spaces(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}

// Run handles "potter ppt ...": create and read.
func Run(args []string) error {
	usage := fmt.Errorf("usage: potter ppt create <folder>  |  potter ppt read <folder>")
	if len(args) != 2 {
		return usage
	}
	dir, err := filepath.Abs(args[1])
	if err != nil {
		return err
	}

	switch args[0] {
	case "create", "new":
		created, err := Create(dir)
		if err != nil {
			return err
		}
		for _, f := range created {
			fmt.Println("created", f)
		}
		fmt.Printf("\npresent it with: potter ppt read %s\n", args[1])
		return nil

	case "read", "show", "present":
		slides, err := Load(dir)
		if err != nil {
			return err
		}
		_, err = tea.NewProgram(NewPresenter(dir, slides)).Run()
		return err
	}
	return usage
}
