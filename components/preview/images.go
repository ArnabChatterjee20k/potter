package preview

import (
	"fmt"
	"image"
	_ "image/gif" // register formats for image.DecodeConfig
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// A line holding only an image is shown as a card: its alt text, where the
// picture is (a clickable link in terminals that support links), and for a
// local file its type, size in pixels and file size. Pictures themselves
// aren't drawn: a terminal can only approximate them with coloured blocks.
// :serve shows them properly in the browser.

// imageLine matches a line holding only an image: ![alt](src "title").
var imageLine = regexp.MustCompile(`^\s*!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)\s*$`)

const imageIndent = "  " // matches glamour's page margin

var (
	cardBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#7d56f4")).Padding(0, 1)
	cardTitle = lipgloss.NewStyle().Bold(true)
	cardLabel = lipgloss.NewStyle().Foreground(lipgloss.Color("#7d56f4")).Bold(true)
	cardInfo  = lipgloss.NewStyle().Faint(true)
	cardLink  = lipgloss.NewStyle().Foreground(lipgloss.Color("#00afff")).Underline(true)
	cardError = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff5f5f"))
)

type imageRef struct {
	alt, src string
	mark     bool // the cursor is on this line
}

// block is a run of markdown, or one image on a line of its own.
type block struct {
	markdown string
	image    *imageRef
}

// splitImages cuts markdown at lines that are just an image, so those can be
// drawn as pictures. Lines inside code blocks are left alone.
func splitImages(md string) []block {
	var (
		blocks []block
		text   []string
		fence  string
	)
	flush := func() {
		if len(text) > 0 {
			blocks = append(blocks, block{markdown: strings.Join(text, "\n")})
			text = nil
		}
	}
	for _, line := range strings.Split(md, "\n") {
		if fence != "" {
			if t := strings.TrimSpace(line); strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			text = append(text, line)
			continue
		}
		if f, _, ok := openingFence(line); ok {
			fence = f
			text = append(text, line)
			continue
		}
		plain := strings.Replace(line, CursorMark, "", 1)
		if m := imageLine.FindStringSubmatch(plain); m != nil {
			flush()
			blocks = append(blocks, block{image: &imageRef{alt: m[1], src: m[2], mark: plain != line}})
			continue
		}
		text = append(text, line)
	}
	flush()
	return blocks
}

// renderImage shows ref as a card at most width columns wide.
func renderImage(ref imageRef, baseDir string, width int) []string {
	title := ref.alt
	if title == "" {
		title = displayName(ref.src)
	}
	mark := ""
	if ref.mark {
		mark = CursorMark
	}

	link, info, err := describe(ref.src, baseDir)
	inner := max(10, width-len(imageIndent)*2-4) // borders and padding
	lines := []string{
		mark + cardLabel.Render("image") + "  " + cardTitle.Render(truncate(title, inner-7)),
		cardLink.Hyperlink(link).Render(truncate(ref.src, inner)),
	}
	if err != nil {
		lines = append(lines, cardError.Render(truncate(err.Error(), inner)))
	} else if info != "" {
		lines = append(lines, cardInfo.Render(truncate(info, inner)))
	}

	card := strings.Split(cardBorder.Render(strings.Join(lines, "\n")), "\n")
	for i := range card {
		card[i] = imageIndent + card[i]
	}
	return card
}

// describe finds what the card links to and says about the picture: a local
// file's type, pixel size and file size; for a web address, just where it
// is (nothing is downloaded).
func describe(src, baseDir string) (link, info string, err error) {
	switch {
	case strings.HasPrefix(src, "data:"):
		return "", "embedded in the note", nil
	case isWeb(src):
		return src, "web image · " + hostOf(src), nil
	case isWeb(baseDir): // a note opened from the web
		base, err1 := url.Parse(baseDir)
		ref, err2 := url.Parse(src)
		if err1 != nil || err2 != nil {
			return "", "", fmt.Errorf("bad image address")
		}
		abs := base.ResolveReference(ref).String()
		return abs, "web image · " + hostOf(abs), nil
	}

	path := filepath.FromSlash(src)
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	link = "file:///" + strings.TrimPrefix(filepath.ToSlash(path), "/")
	st, err := os.Stat(path)
	if err != nil {
		return link, "", fmt.Errorf("not found")
	}
	f, err := os.Open(path)
	if err != nil {
		return link, "", err
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		if strings.EqualFold(filepath.Ext(path), ".svg") {
			return link, "SVG · " + fileSize(st.Size()), nil
		}
		return link, "", fmt.Errorf("not a picture potter recognises")
	}
	return link, fmt.Sprintf("%s · %d×%d · %s", strings.ToUpper(format), cfg.Width, cfg.Height, fileSize(st.Size())), nil
}

func isWeb(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func hostOf(s string) string {
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return u.Host
	}
	return s
}

// displayName is a short name for an image without alt text.
func displayName(src string) string {
	if isWeb(src) {
		if u, err := url.Parse(src); err == nil && u.Path != "" && u.Path != "/" {
			return filepath.Base(u.Path)
		}
		return hostOf(src)
	}
	return filepath.Base(filepath.FromSlash(src))
}

func fileSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", (n+512)>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

func truncate(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
