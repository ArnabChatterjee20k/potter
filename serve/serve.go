// Package serve shows the note being edited as a web page on this machine,
// updated live while you type: the page listens for change events
// (Server-Sent Events) and fetches the new version.
//
// It listens on 127.0.0.1 only, and answers only requests addressed to that
// host, so other machines and other websites can't read your notes.
package serve

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ArnabChatterjee20k/potter/components/preview"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// Server serves one note. Update it whenever the note changes.
type Server struct {
	URL string

	ln  net.Listener
	srv *http.Server
	md  goldmark.Markdown

	mu      sync.Mutex
	name    string // file name: decides markdown, JSON, code ...
	title   string
	text    string
	baseDir string // images in the note are relative to this
	version int
	waiters map[chan struct{}]bool
}

// heartbeat keeps idle event streams from being closed by the browser.
const heartbeat = 20 * time.Second

// Start serves on a free port on 127.0.0.1.
func Start() (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{
		URL:     "http://" + ln.Addr().String() + "/",
		ln:      ln,
		md:      goldmark.New(goldmark.WithExtensions(extension.GFM)), // tables, task lists, ~~strike~~
		waiters: map[chan struct{}]bool{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handle)
	s.srv = &http.Server{Handler: s.onlyLocal(mux), ReadHeaderTimeout: 5 * time.Second}
	go s.srv.Serve(ln) //nolint:errcheck // returns when closed
	return s, nil
}

// Update sets what the page shows. name is the note's file name ("" for an
// untitled note), baseDir the folder its images are relative to.
func (s *Server) Update(name, title, text, baseDir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == s.name && title == s.title && text == s.text && baseDir == s.baseDir {
		return
	}
	s.name, s.title, s.text, s.baseDir = name, title, text, baseDir
	s.version++
	for ch := range s.waiters {
		select {
		case ch <- struct{}{}:
		default: // already has a change waiting to be sent
		}
	}
}

// Close stops the server and ends the open pages' event streams.
func (s *Server) Close() error {
	return s.srv.Close()
}

// onlyLocal rejects requests whose Host isn't this server, so a website
// can't reach it through a DNS name pointed at 127.0.0.1.
func (s *Server) onlyLocal(next http.Handler) http.Handler {
	port := s.ln.Addr().(*net.TCPAddr).Port
	allowed := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", port): true,
		fmt.Sprintf("localhost:%d", port): true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[r.Host] {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/":
		s.page(w)
	case "/content":
		s.content(w)
	case "/events":
		s.events(w, r)
	default:
		s.file(w, r)
	}
}

// ---- the page ----

var pageTemplate = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
  :root { color-scheme: light dark; }
  body { max-width: 46rem; margin: 2rem auto; padding: 0 1rem;
         font: 17px/1.6 system-ui, sans-serif; }
  pre, code { font-family: ui-monospace, Consolas, monospace; font-size: 0.9em; }
  pre { padding: 0.8rem; overflow-x: auto; border-radius: 6px;
        background: color-mix(in srgb, currentColor 8%, transparent); }
  img { max-width: 100%; }
  table { border-collapse: collapse; }
  th, td { border: 1px solid color-mix(in srgb, currentColor 25%, transparent); padding: 0.3rem 0.6rem; }
  blockquote { margin-left: 0; padding-left: 1rem; opacity: 0.8;
               border-left: 3px solid color-mix(in srgb, currentColor 30%, transparent); }
  #live { position: fixed; top: 0.5rem; right: 0.8rem; font-size: 0.75rem; opacity: 0.5; }
</style>
</head>
<body>
<div id="live">live</div>
<article id="doc">{{.HTML}}</article>
<script>
  const live = document.getElementById("live");
  let timer;
  async function refresh() {
    const r = await fetch("/content");
    const j = await r.json();
    document.getElementById("doc").innerHTML = j.html;
    document.title = j.title;
  }
  const events = new EventSource("/events");
  events.onopen = () => { live.textContent = "live"; };
  events.onerror = () => { live.textContent = "potter closed"; };
  events.onmessage = () => { clearTimeout(timer); timer = setTimeout(refresh, 80); };
</script>
</body>
</html>
`))

func (s *Server) page(w http.ResponseWriter) {
	title, html := s.render()
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' https: http: data:")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	pageTemplate.Execute(w, struct { //nolint:errcheck
		Title string
		HTML  template.HTML
	}{title, template.HTML(html)}) // goldmark leaves out raw HTML and javascript: links
}

func (s *Server) content(w http.ResponseWriter) {
	title, html := s.render()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]string{"title": title, "html": html}) //nolint:errcheck
}

// render turns the note into HTML, the same way the terminal view shows it
// (code files highlighted as a block, CSV as a table, diagrams drawn).
func (s *Server) render() (title, html string) {
	s.mu.Lock()
	name, title, text := s.name, s.title, s.text
	s.mu.Unlock()

	var buf bytes.Buffer
	if err := s.md.Convert([]byte(preview.AsMarkdown(name, text, 100)), &buf); err != nil {
		return title, "<p>couldn't render: " + template.HTMLEscapeString(err.Error()) + "</p>"
	}
	return title, buf.String()
}

// events streams "changed" to the page each time the note changes.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")

	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.waiters[ch] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.waiters, ch)
		s.mu.Unlock()
	}()

	io.WriteString(w, ": connected\n\n") //nolint:errcheck
	flusher.Flush()
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			io.WriteString(w, "data: changed\n\n") //nolint:errcheck
		case <-tick.C:
			io.WriteString(w, ": ping\n\n") //nolint:errcheck
		}
		flusher.Flush()
	}
}

// ---- images next to the note ----

var imageTypes = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".bmp": true, ".svg": true,
}

// file serves images from the note's folder, for ![](cat.png). Nothing else
// is served, and nothing outside that folder.
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	base := s.baseDir
	s.mu.Unlock()

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	ext := strings.ToLower(path.Ext(name))
	if base == "" || !imageTypes[ext] {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(base) // refuses ../ and links leading outside
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime.TypeByExtension(ext))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'") // no scripts in SVGs
	http.ServeContent(w, r, name, info.ModTime(), f)
}
