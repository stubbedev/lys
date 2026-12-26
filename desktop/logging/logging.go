// Package logging is lys-shell's log setup: a daily file in the state directory,
// "<prefix>.<YYYY-MM-DD>.log", keeping the newest seven, behind the
// standard log package. The CLI logs to the file only, so its output
// stays clean; the shell also echoes to a console writer.
package logging

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
)

// daysToKeep is how many daily log files are kept.
const daysToKeep = 7

// Dir is the log directory: $XDG_STATE_HOME/lys-shell, or
// ~/.local/state/lys-shell when XDG_STATE_HOME is not an absolute path.
func Dir() (string, error) {
	dir, ok := xdg.OS.StateDir(identity.Name)
	if !ok {
		return "", errors.New("logging: neither XDG_STATE_HOME nor HOME is an absolute path")
	}
	return dir, nil
}

// Setup routes the standard logger to prefix's daily file in Dir, and
// also to console when it is non-nil. An old file that cannot be removed
// is logged, there and whenever a new day's file starts. Close flushes
// nothing (writes are unbuffered) but closes the file.
func Setup(prefix string, console io.Writer) (io.Closer, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	w := &dailyFile{dir: dir, prefix: prefix, now: time.Now}
	// The appender opens today's file up front, as tracing_appender's
	// builder does.
	if err := w.open(w.today()); err != nil {
		return nil, err
	}
	if console == nil {
		console = io.Discard
	}
	own := log.New(io.MultiWriter(console, w), "", flags)
	if err := w.prune(); err != nil {
		own.Print(err)
	}
	log.SetOutput(&output{file: w, console: console, own: own})
	log.SetFlags(flags)
	return w, nil
}

const flags = log.LstdFlags | log.Lmicroseconds

// output writes the standard logger's lines to the file and the console.
// That logger drops the error of its output and holds a lock while it
// writes, so own logs what the file could not do.
type output struct {
	file, console io.Writer
	own           *log.Logger
}

func (o *output) Write(p []byte) (int, error) {
	_, failed := o.file.Write(p)
	n, err := o.console.Write(p)
	if failed != nil {
		o.own.Print(failed)
	}
	return n, errors.Join(failed, err)
}

// Library is the logger handed to lys-ui (app.SetLogger): its warnings
// (an optional protocol that failed to bind) and errors (the
// compositor's fatal protocol error) land beside lys-shell's own lines,
// where GTK prints its own. lys-ui stays silent without one.
func Library() *slog.Logger {
	return slog.New(slog.NewTextHandler(log.Writer(), &slog.HandlerOptions{Level: slog.LevelWarn}))
}

// dailyFile is tracing_appender's daily rolling appender.
type dailyFile struct {
	dir    string
	prefix string
	now    func() time.Time

	mu   sync.Mutex
	day  string
	file *os.File
}

func (d *dailyFile) name(day string) string { return d.prefix + "." + day + ".log" }

func (d *dailyFile) today() string { return d.now().UTC().Format(time.DateOnly) }

// Write appends p to today's file. Where that is a new file, the error may
// be that of pruning the old ones: p is written then too.
func (d *dailyFile) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var pruned error
	if day := d.today(); d.file == nil || day != d.day {
		if err := d.open(day); err != nil {
			return 0, err
		}
		pruned = d.prune()
	}
	n, err := d.file.Write(p)
	return n, errors.Join(err, pruned)
}

// open makes day's file the current one.
func (d *dailyFile) open(day string) error {
	if d.file != nil {
		_ = d.file.Close()
		d.file = nil
	}
	f, err := os.OpenFile(filepath.Join(d.dir, d.name(day)), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("logging: open the log of %s: %w", day, err)
	}
	d.file, d.day = f, day
	return nil
}

// prune removes all but the newest daysToKeep files of this prefix.
func (d *dailyFile) prune() error {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return fmt.Errorf("logging: find the old logs: %w", err)
	}
	var logs []string
	for _, e := range entries {
		name := e.Name()
		day, ok := strings.CutPrefix(name, d.prefix+".")
		if !ok || !strings.HasSuffix(day, ".log") {
			continue
		}
		if _, err := time.Parse(time.DateOnly, strings.TrimSuffix(day, ".log")); err == nil {
			logs = append(logs, name)
		}
	}
	sort.Strings(logs)
	var errs []error
	for _, name := range logs[:max(len(logs)-daysToKeep, 0)] {
		if err := os.Remove(filepath.Join(d.dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("logging: remove an old log: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Close closes the current file.
func (d *dailyFile) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file == nil {
		return nil
	}
	err := d.file.Close()
	d.file = nil
	return err
}
