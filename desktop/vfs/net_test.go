package vfs_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/vfs"
)

// hangGuard stops a test waiting on an event the code should have
// caused.
const hangGuard = 10 * time.Second

// CloseWithin answers with what the teardown does, and leaves a
// transport the teardown ended itself alone.
func TestCloseWithinReturnsWhatTheTeardownAnswers(t *testing.T) {
	refused := errors.New("the server refused to say goodbye")
	closed := false
	err := vfs.CloseWithin(
		func(context.Context) error { return refused },
		func() error { closed = true; return nil },
	)
	if !errors.Is(err, refused) {
		t.Errorf("CloseWithin = %v, want %v", err, refused)
	}
	if closed {
		t.Error("a teardown that answered had its transport closed as well")
	}
}

// CloseWithin gives up on a teardown that never answers, once, within
// its bound, and closes the transport on the way out.
func TestCloseWithinGivesUpOnATeardownThatNeverAnswers(t *testing.T) {
	defer func(bound time.Duration) { vfs.CloseTimeout = bound }(vfs.CloseTimeout)
	vfs.CloseTimeout = 100 * time.Millisecond
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{}, 1)
	closed := make(chan struct{}, 1)
	var ran atomic.Int32
	err := vfs.CloseWithin(
		func(context.Context) error {
			ran.Add(1)
			started <- struct{}{}
			<-release
			return nil
		},
		func() error {
			closed <- struct{}{}
			return nil
		},
	)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("CloseWithin of a teardown that never answers = %v, want %v", err, context.DeadlineExceeded)
	}
	select {
	case <-started:
	case <-time.After(hangGuard):
		t.Fatal("the teardown never ran")
	}
	if n := ran.Load(); n != 1 {
		t.Errorf("the teardown ran %d times, want once", n)
	}
	select {
	case <-closed:
	default:
		t.Error("the bound passed but the transport was left open")
	}
}
