// Package logx writes cherry.log: one line per event, rotated at 1 MB, with keys blanked.
package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const maxSize = 1 << 20

// Anything longer than the 7-character prefix of a key, and any bearer token, is cut.
var (
	keyRe    = regexp.MustCompile(`(ck_[A-Za-z0-9]{4})[A-Za-z0-9]+`)
	bearerRe = regexp.MustCompile(`(?i)bearer\s+\S+`)
)

// Redact removes keys from a line of text.
func Redact(s string) string {
	return keyRe.ReplaceAllString(bearerRe.ReplaceAllString(s, "Bearer [removed]"), "$1…")
}

// Logger is safe for concurrent use. A nil Logger discards everything.
type Logger struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

// Open appends to cherry.log in dir.
func Open(dir string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	l := &Logger{path: filepath.Join(dir, "cherry.log")}
	return l, l.open()
}

func (l *Logger) open() error {
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, st.Size()
	return nil
}

func (l *Logger) write(level, format string, args ...any) {
	if l == nil {
		return
	}
	msg := Redact(fmt.Sprintf(format, args...))
	msg = strings.NewReplacer("\r", " ", "\n", " ").Replace(msg)
	line := time.Now().Format("2006-01-02T15:04:05.000Z07:00") + " " + level + " " + msg + "\n"

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size+int64(len(line)) > maxSize && l.f != nil {
		l.f.Close()
		l.f = nil
		os.Rename(l.path, l.path+".1")
	}
	if l.f == nil && l.open() != nil {
		return
	}
	n, _ := l.f.WriteString(line)
	l.size += int64(n)
}

// Info logs a normal event.
func (l *Logger) Info(format string, args ...any) { l.write("INFO", format, args...) }

// Error logs a failure.
func (l *Logger) Error(format string, args ...any) { l.write("ERROR", format, args...) }

// Close closes the file.
func (l *Logger) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
}
