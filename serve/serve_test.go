package serve

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func start(t *testing.T) *Server {
	t.Helper()
	s, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestListensOnLocalhostOnly(t *testing.T) {
	s := start(t)
	if !strings.HasPrefix(s.URL, "http://127.0.0.1:") {
		t.Fatalf("URL = %s, want 127.0.0.1", s.URL)
	}
}

func TestPageShowsTheNote(t *testing.T) {
	s := start(t)
	s.Update("", "my note", "# Hello\n\n| a | b |\n|---|---|\n| 1 | 2 |", "")
	code, body := get(t, s.URL)
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	for _, want := range []string{"<title>my note</title>", "<h1>Hello</h1>", "<table>", "EventSource"} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing %q:\n%s", want, body)
		}
	}
}

func TestContentFollowsUpdates(t *testing.T) {
	s := start(t)
	s.Update("", "one", "first", "")
	s.Update("", "two", "**second**", "")
	_, body := get(t, s.URL+"content")
	var got struct{ Title, HTML string }
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "two" || !strings.Contains(got.HTML, "<strong>second</strong>") {
		t.Fatalf("content = %+v", got)
	}
}

func TestCodeFilesAndDiagramsLikeThePreview(t *testing.T) {
	s := start(t)
	s.Update("main.go", "main.go", "package main", "")
	if _, body := get(t, s.URL+"content"); !strings.Contains(body, "language-go") {
		t.Fatalf("a .go file should be one code block:\n%s", body)
	}
	s.Update("", "d", "```mermaid\ngraph LR\nA-->B\n```", "")
	if _, body := get(t, s.URL+"content"); !strings.Contains(body, "┌") {
		t.Fatalf("diagram not drawn:\n%s", body)
	}
}

func TestRawHTMLAndScriptLinksAreDropped(t *testing.T) {
	s := start(t)
	s.Update("", "x", "<script>alert(1)</script>\n\n[click](javascript:alert(1))", "")
	_, body := get(t, s.URL+"content")
	if strings.Contains(body, "<script>alert") || strings.Contains(body, "javascript:alert") {
		t.Fatalf("unsafe HTML got through:\n%s", body)
	}
}

func TestOtherHostsAreRefused(t *testing.T) {
	s := start(t)
	req, _ := http.NewRequest("GET", s.URL, nil)
	req.Host = "evil.example:80" // e.g. DNS rebinding
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", resp.StatusCode)
	}
}

func TestEventsStreamChanges(t *testing.T) {
	s := start(t)
	resp, err := http.Get(s.URL + "events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	if l := <-lines; l != ": connected" {
		t.Fatalf("first line %q", l)
	}

	s.Update("", "t", "changed text", "")
	deadline := time.After(3 * time.Second)
	for {
		select {
		case l := <-lines:
			if l == "data: changed" {
				return
			}
		case <-deadline:
			t.Fatal("no change event within 3s")
		}
	}
}

func TestUnchangedUpdateSendsNothing(t *testing.T) {
	s := start(t)
	s.Update("", "t", "same", "")
	v := s.version
	s.Update("", "t", "same", "")
	if s.version != v {
		t.Fatal("an identical update counted as a change")
	}
}

func TestImagesBesideTheNote(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "cat.png"), []byte("\x89PNG fake"), 0o644)
	os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("secret"), 0o644)
	outside := filepath.Join(filepath.Dir(dir), "outside.png")
	os.WriteFile(outside, []byte("x"), 0o644)
	t.Cleanup(func() { os.Remove(outside) })

	s := start(t)
	s.Update("", "n", "![](cat.png)", dir)

	if code, body := get(t, s.URL+"cat.png"); code != 200 || body != "\x89PNG fake" {
		t.Fatalf("image: %d %q", code, body)
	}
	if code, _ := get(t, s.URL+"secret.txt"); code != 404 {
		t.Fatalf("non-image served: %d", code)
	}
	if code, _ := get(t, s.URL+"..%2Foutside.png"); code != 404 {
		t.Fatalf("file outside the folder served: %d", code)
	}
}

func TestClosedServerStopsAnswering(t *testing.T) {
	s, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := http.Get(s.URL); err == nil {
		t.Fatal("still answering after Close")
	}
}
