package clipimage

import (
	"errors"
	"testing"
)

func TestParseAppleData(t *testing.T) {
	got, err := parseAppleData("«data PNGf89504E470D0A1A0A»\n")
	if err != nil || string(got) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := parseAppleData("not data"); !errors.Is(err, ErrNoImage) {
		t.Fatalf("err = %v, want ErrNoImage", err)
	}
}

// Read talks to the real clipboard, so it can only be checked loosely:
// it must give PNG data or say why not, never hang or panic.
func TestReadDoesNotFail(t *testing.T) {
	data, err := Read()
	switch {
	case err == nil && len(data) > 0:
	case err != nil:
		t.Logf("clipboard: %v", err)
	default:
		t.Fatal("no data and no error")
	}
}
