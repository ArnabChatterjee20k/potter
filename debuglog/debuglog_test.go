package debuglog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOffByDefault(t *testing.T) {
	t.Setenv(EnvVar, "")
	t.Chdir(t.TempDir())

	stop, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	Printf("should go nowhere")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if Enabled() {
		t.Fatal("Enabled() = true with POTTER_DEBUG unset")
	}
	if _, err := os.Stat(defaultFile); err == nil {
		t.Fatal("debug.log was created with logging off")
	}
}

func TestWritesToFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.log")
	t.Setenv(EnvVar, path)

	stop, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	if !Enabled() {
		t.Fatal("Enabled() = false after Start")
	}
	Printf("hello %d", 42)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	Printf("after stop") // must not panic or write

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, "hello 42") {
		t.Fatalf("log missing message:\n%s", got)
	}
	if !strings.Contains(got, "debuglog_test.go:") {
		t.Fatalf("log should show the caller's file, got:\n%s", got)
	}
	if strings.Contains(got, "after stop") {
		t.Fatalf("logged after stop:\n%s", got)
	}
}

func TestOneMeansDefaultFile(t *testing.T) {
	t.Setenv(EnvVar, "1")
	t.Chdir(t.TempDir())

	stop, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	Printf("x")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(defaultFile); err != nil {
		t.Fatalf("expected %s: %v", defaultFile, err)
	}
}
