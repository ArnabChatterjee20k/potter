// Package debuglog writes debug messages to a file, because a TUI owns the
// terminal and anything printed to it garbles the screen.
//
// Logging is off unless the POTTER_DEBUG environment variable is set:
//
//	$env:POTTER_DEBUG = "1"          # log to debug.log
//	$env:POTTER_DEBUG = "C:\tmp\p.log" # log to that file
//
// Watch it from another terminal with: Get-Content debug.log -Wait
package debuglog

import (
	"fmt"
	"io"
	"log"
	"os"
	"sync/atomic"
)

// EnvVar turns logging on. "1" or "true" means debug.log in the current folder;
// anything else is used as the file path.
const EnvVar = "POTTER_DEBUG"

const defaultFile = "debug.log"

// logger discards everything until Start opens a file. It's swapped atomically
// because tea.Cmds call Printf from their own goroutines.
var logger atomic.Pointer[log.Logger]

func init() {
	logger.Store(log.New(io.Discard, "", 0))
}

// Start opens the log file named by POTTER_DEBUG. When the variable is unset it
// does nothing. Call the returned stop function before the program exits.
func Start() (stop func() error, err error) {
	path := os.Getenv(EnvVar)
	switch path {
	case "":
		return func() error { return nil }, nil
	case "1", "true":
		path = defaultFile
	}
	return StartFile(path)
}

// StartFile logs to path, appending to whatever is already there.
func StartFile(path string) (stop func() error, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("debuglog: %w", err)
	}
	logger.Store(log.New(f, "", log.Ltime|log.Lmicroseconds|log.Lshortfile))
	Printf("---- started (pid %d) ----", os.Getpid())

	return func() error {
		logger.Store(log.New(io.Discard, "", 0))
		return f.Close()
	}, nil
}

// Enabled reports whether messages are going anywhere, so callers can skip
// building expensive log messages.
func Enabled() bool {
	return logger.Load().Writer() != io.Discard
}

// Printf logs one line. The file:line shown is the caller's, not this one's.
func Printf(format string, args ...any) {
	l := logger.Load()
	if l.Writer() == io.Discard {
		return
	}
	_ = l.Output(2, fmt.Sprintf(format, args...))
}
