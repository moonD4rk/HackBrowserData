// Package log writes a run's progress and warnings to stderr, and with -v the details behind them.
package log

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	verbose atomic.Bool
	mutex   sync.Mutex // guards out, and keeps lines whole when a signal is reported while the run logs
	out     io.Writer  = os.Stderr
)

// SetOutput sends the log where a command writes its errors; it goes to the process's stderr until then.
func SetOutput(writer io.Writer) {
	mutex.Lock()
	defer mutex.Unlock()
	out = writer
}

// SetVerbose makes Debugf log, which it does not until then.
func SetVerbose() { verbose.Store(true) }

// Debugf starts its line with the caller's file and line.
func Debugf(format string, args ...any) {
	if !verbose.Load() {
		return
	}
	_, file, line, _ := runtime.Caller(1)
	write("DBG", fmt.Sprintf("%s:%d: %s", filepath.Base(file), line, fmt.Sprintf(format, args...)))
}

func Infof(format string, args ...any) { write("INF", fmt.Sprintf(format, args...)) }

func Warnf(format string, args ...any) { write("WRN", fmt.Sprintf(format, args...)) }

// write lines a message's later lines up under its first, past the label.
func write(label, message string) {
	message = strings.ReplaceAll(strings.TrimRight(message, "\n"), "\n", "\n      ")
	mutex.Lock()
	defer mutex.Unlock()
	_, _ = fmt.Fprintf(out, "[%s] %s\n", label, message)
}
