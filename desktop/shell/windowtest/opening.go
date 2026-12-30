package windowtest

import (
	"errors"
	"runtime/debug"
	"sync/atomic"
	"testing"
)

// Opening is whether the window of a test is there. An app makes what is in its
// window before it opens it, and a real window cannot be asked for anything
// until then, nor for what takes all input until the user first did something
// in it.
type Opening struct {
	t          testing.TB
	open, used atomic.Bool
}

// NotOpen is a window that is not there yet.
func NotOpen(t testing.TB) *Opening { return &Opening{t: t} }

// Open has the window be there.
func (o *Opening) Open() { o.open.Store(true) }

// Use has the user have pressed something in the window.
func (o *Opening) Use() { o.used.Store(true) }

// errUnused is what a compositor's refusal of a grab comes back as.
var errUnused = errors.New("nothing was pressed in the window yet to take the input for")

// Grab is what comes of taking all input for a popover or a menu.
func (o *Opening) Grab() error {
	if !o.used.Load() {
		return errUnused
	}
	return nil
}

// Needs fails the test where the window is not there for what is asked of it.
func (o *Opening) Needs(what string) {
	if !o.open.Load() {
		o.t.Errorf("%s was asked of a window that is not open yet, which a real one crashes on:\n%s", what, debug.Stack())
	}
}
