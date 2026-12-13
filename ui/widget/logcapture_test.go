package widget

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/logutil"
)

// logRecorder holds the messages logged at or above its level.
type logRecorder struct {
	level slog.Level
	mu    sync.Mutex
	msgs  []string
}

func (r *logRecorder) Enabled(_ context.Context, l slog.Level) bool { return l >= r.level }

func (r *logRecorder) Handle(_ context.Context, rec slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, rec.Message)
	return nil
}

func (r *logRecorder) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *logRecorder) WithGroup(string) slog.Handler      { return r }

func (r *logRecorder) messages() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.msgs...)
}

func (r *logRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = nil
}

func (r *logRecorder) String() string { return strings.Join(r.messages(), "\n") }

// captureLog installs a recorder of level and above as the library
// logger for the test's run.
func captureLog(t *testing.T, level slog.Level) *logRecorder {
	t.Helper()
	r := &logRecorder{level: level}
	logutil.Set(slog.New(r))
	t.Cleanup(func() { logutil.Set(nil) })
	return r
}
