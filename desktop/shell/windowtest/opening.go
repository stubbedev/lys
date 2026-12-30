package windowtest

import (
	"runtime/debug"
	"sync/atomic"
	"testing"
)

// Opening is whether the window of a test is there. An app makes what is in its
// window before it opens it, and a real window cannot be asked for anything
// until then.
type Opening struct {
	t    testing.TB
	open atomic.Bool
}

// NotOpen is a window that is not there yet.
func NotOpen(t testing.TB) *Opening { return &Opening{t: t} }

// Open has the window be there.
func (o *Opening) Open() { o.open.Store(true) }

// Needs fails the test where the window is not there for what is asked of it.
func (o *Opening) Needs(what string) {
	if !o.open.Load() {
		o.t.Errorf("%s was asked of a window that is not open yet, which a real one crashes on:\n%s", what, debug.Stack())
	}
}
