package preview

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register decoders for image.Decode
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Images are drawn with "▀": each character cell shows two pixels, the top
// one in its text colour and the bottom one in its background colour. That
// works in any terminal with colour, unlike the sixel/kitty image protocols,
// which also don't fit Bubble Tea's cell-based screen.

// imageLine matches a line holding only an image: ![alt](src "title").
var imageLine = regexp.MustCompile(`^\s*!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)\s*$`)

const (
	imageIndent  = "  " // matches glamour's page margin
	maxImageRows = 40   // even on a tall window, a picture shouldn't push everything away
	maxImageSize = 20 << 20
	fetchTimeout = 10 * time.Second
	retryFailed  = 30 * time.Second // don't refetch a broken URL on every keystroke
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

// renderImage draws ref as lines of half-blocks, at most width cells wide
// and maxRows tall, with its alt text underneath. A picture that can't be
// loaded becomes a one-line note saying why.
func renderImage(ref imageRef, baseDir string, width, maxRows int) []string {
	caption := ref.alt
	if caption == "" {
		caption = filepath.Base(ref.src)
	}
	faint := lipgloss.NewStyle().Faint(true)
	mark := ""
	if ref.mark {
		mark = CursorMark
	}

	img, err := loadImage(ref.src, baseDir)
	if err != nil {
		return []string{imageIndent + mark + faint.Render("🖼  "+caption+" — "+err.Error())}
	}
	lines := halfBlocks(img, width-len(imageIndent)*2, maxRows)
	for i := range lines {
		lines[i] = imageIndent + lines[i]
	}
	return append(lines, imageIndent+mark+faint.Render(caption))
}

// halfBlocks scales img to fit cols × rows cells (keeping its shape, never
// enlarging it) and draws it.
func halfBlocks(img image.Image, cols, rows int) []string {
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 || cols < 1 || rows < 1 {
		return nil
	}
	// A cell is about twice as tall as wide, and holds 2 pixels stacked,
	// so pixels come out square.
	w := min(b.Dx(), cols)
	h := b.Dy() * w / b.Dx()
	if h > rows*2 {
		h = rows * 2
		w = max(1, b.Dx()*h/b.Dy())
	}
	h = max(2, h+h%2) // an even number of pixel rows

	scaled := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, b, draw.Src, nil)

	lines := make([]string, 0, h/2)
	for y := 0; y < h; y += 2 {
		var sb strings.Builder
		var last string
		for x := 0; x < w; x++ {
			code, cell := cellFor(scaled.RGBAAt(x, y), scaled.RGBAAt(x, y+1))
			if code != last { // only write colours when they change
				sb.WriteString("\x1b[0m" + code)
				last = code
			}
			sb.WriteString(cell)
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}
	return lines
}

// cellFor picks the character and colours for a top and bottom pixel.
// Mostly transparent pixels show the terminal's own background.
func cellFor(top, bottom color.RGBA) (code, cell string) {
	fg := func(c color.RGBA) string { return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B) }
	bg := func(c color.RGBA) string { return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", c.R, c.G, c.B) }
	topOn, bottomOn := top.A >= 128, bottom.A >= 128
	switch {
	case topOn && bottomOn:
		return fg(top) + bg(bottom), "▀"
	case topOn:
		return fg(top), "▀"
	case bottomOn:
		return fg(bottom), "▄"
	}
	return "", " "
}

// ---- loading, with a cache: rendering runs on every keystroke ----

type cached struct {
	img     image.Image
	err     error
	stamp   string    // file size+time, so an edited picture is reloaded
	fetched time.Time // for URLs: when a failure may be retried
}

var (
	cacheMu sync.Mutex
	cache   = map[string]cached{}
)

const maxCached = 32

func loadImage(src, baseDir string) (image.Image, error) {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return loadURL(src)
	}
	if strings.HasPrefix(baseDir, "http://") || strings.HasPrefix(baseDir, "https://") {
		// a note opened from the web: relative to its URL
		base, err := url.Parse(baseDir)
		ref, err2 := url.Parse(src)
		if err != nil || err2 != nil {
			return nil, fmt.Errorf("bad image address")
		}
		return loadURL(base.ResolveReference(ref).String())
	}
	path := src
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, filepath.FromSlash(path))
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("not found")
	}
	stamp := fmt.Sprint(info.Size(), info.ModTime().UnixNano())

	if c, ok := lookup(path); ok && c.stamp == stamp {
		return c.img, c.err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := decode(data)
	store(path, cached{img: img, err: err, stamp: stamp})
	return img, err
}

func loadURL(url string) (image.Image, error) {
	if c, ok := lookup(url); ok && (c.err == nil || time.Since(c.fetched) < retryFailed) {
		return c.img, c.err
	}
	img, err := fetch(url)
	store(url, cached{img: img, err: err, fetched: time.Now()})
	return img, err
}

func fetch(url string) (image.Image, error) {
	client := http.Client{Timeout: fetchTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("couldn't download")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageSize+1))
	if err != nil {
		return nil, fmt.Errorf("couldn't download")
	}
	if len(data) > maxImageSize {
		return nil, fmt.Errorf("too big (over %d MB)", maxImageSize>>20)
	}
	return decode(data)
}

func decode(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		if bytes.Contains(data[:min(len(data), 512)], []byte("<svg")) {
			return nil, fmt.Errorf("SVG can't be shown")
		}
		return nil, fmt.Errorf("not a PNG, JPEG, GIF, WebP or BMP image")
	}
	return img, nil
}

func lookup(key string) (cached, bool) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	c, ok := cache[key]
	return c, ok
}

func store(key string, c cached) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if len(cache) >= maxCached {
		clear(cache) // simple: start over rather than track what's oldest
	}
	cache[key] = c
}
