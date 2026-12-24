package daemon

import (
	"errors"
	"fmt"
	"os"

	"github.com/stubbedev/fsd"
	"golang.org/x/sys/unix"
)

// fdWake turns a nonblocking file descriptor becoming readable into
// coalesced wakeups. The descriptor goes through the runtime poller, so
// Close unblocks the reader and ends it. ENOBUFS is a netlink socket that
// lost events to a burst, as much a reason to re-evaluate as an event.
type fdWake struct {
	file *os.File
	c    chan struct{}
}

func newFDWake(fd int, name string, bufSize int) *fdWake {
	w := &fdWake{file: os.NewFile(uintptr(fd), name), c: make(chan struct{}, 1)}
	go func() {
		buf := make([]byte, bufSize)
		for {
			if _, err := w.file.Read(buf); err != nil && !errors.Is(err, unix.ENOBUFS) {
				return
			}
			notify(w.c)
		}
	}()
	return w
}

// wakes returns the wakeup channel; nil (never ready) for a nil watch.
func (w *fdWake) wakes() <-chan struct{} {
	if w == nil {
		return nil
	}
	return w.c
}

func (w *fdWake) Close() error {
	return w.file.Close()
}

// dirWake turns changes in a watched directory into coalesced wakeups.
type dirWake struct {
	w    *fsd.Watcher
	c    chan struct{}
	done chan struct{}
}

// watchDir wakes on every file made, moved, deleted, or closed after
// writing in dir.
func watchDir(dir string) (*dirWake, error) {
	w, err := fsd.New(fsd.WithBaseDir(dir), fsd.WithPaths("*"), fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
	if err != nil {
		return nil, fmt.Errorf("watching %s: %w", dir, err)
	}
	d := &dirWake{w: w, c: make(chan struct{}, 1), done: make(chan struct{})}
	go d.forward(w.Events(), w.Errors())
	return d, nil
}

func (d *dirWake) forward(events <-chan fsd.Event, errs <-chan error) {
	defer close(d.done)
	for events != nil || errs != nil {
		select {
		case _, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			notify(d.c)
		case _, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			notify(d.c)
		}
	}
}

// wakes returns the wakeup channel; nil (never ready) for a nil watch.
func (d *dirWake) wakes() <-chan struct{} {
	if d == nil {
		return nil
	}
	return d.c
}

func (d *dirWake) Close() error {
	err := d.w.Close()
	<-d.done
	return err
}

// notify queues one wakeup, coalescing with any already pending.
func notify(c chan<- struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}
