// Package inotify reads the kernel's file events: a watch on a set of
// paths, each for the events its caller names, and what a read of it
// says.
package inotify

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"os"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
)

const (
	largestEvent = unix.SizeofInotifyEvent + unix.NAME_MAX + 1

	// bufferSize holds at least 64 events, whatever the names in them.
	bufferSize = 64 * largestEvent
)

// Descriptor is one watched inode of a Watch.
type Descriptor int32

// Event is one change: the watch it is of, NoDescriptor for the queue
// overflowing, what happened (unix.IN_CREATE and its kin), and the name
// of the directory entry it happened to, empty for the watched path
// itself. Name lies in the buffer it was read into.
type Event struct {
	Watch Descriptor
	Mask  uint32
	Name  []byte
}

// NoDescriptor is of no watch.
const NoDescriptor Descriptor = -1

// Lost says that events were dropped, so anything may have changed.
func (e Event) Lost() bool { return e.Mask&unix.IN_Q_OVERFLOW != 0 }

// parse is the events of one read of an inotify descriptor.
func parse(read []byte) iter.Seq[Event] {
	return func(yield func(Event) bool) {
		for len(read) >= unix.SizeofInotifyEvent {
			end := unix.SizeofInotifyEvent + int(binary.NativeEndian.Uint32(read[12:]))
			name, _, _ := bytes.Cut(read[unix.SizeofInotifyEvent:end], []byte{0})
			event := Event{
				Watch: Descriptor(intconv.Int32Bits(binary.NativeEndian.Uint32(read))),
				Mask:  binary.NativeEndian.Uint32(read[4:]),
				Name:  name,
			}
			if !yield(event) {
				return
			}
			read = read[end:]
		}
	}
}

// Watch follows paths until it is closed.
type Watch struct {
	file *os.File
	conn syscall.RawConn
	buf  []byte
	// queued and drain are what Wait and Drain run on the descriptor, made
	// once so that neither allocates.
	queued func(fd uintptr) bool
	drain  func(fd uintptr)
	handle func(Event)
	failed error
	closed atomic.Bool
}

// New is a watch of nothing yet.
func New() (*Watch, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("inotify: %w", err)
	}
	file := os.NewFile(uintptr(fd), "inotify")
	conn, err := file.SyscallConn()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("inotify: %w", err), file.Close())
	}
	w := &Watch{file: file, conn: conn, buf: make([]byte, bufferSize)}
	w.queued, w.drain = w.isQueued, w.drainQueue
	return w, nil
}

// Add follows the events of mask at path, beside those already followed
// there: a path of an inode already watched has its descriptor.
func (w *Watch) Add(path string, mask uint32) (Descriptor, error) {
	return w.Set(path, mask|unix.IN_MASK_ADD)
}

// Set follows the events of mask at path, and no longer any other followed
// there.
func (w *Watch) Set(path string, mask uint32) (Descriptor, error) {
	var wd int
	var added error
	if err := w.conn.Control(func(fd uintptr) { wd, added = unix.InotifyAddWatch(int(fd), path, mask) }); err != nil {
		return NoDescriptor, fmt.Errorf("inotify: watch %s: %w", path, w.ended(err))
	}
	if added != nil {
		return NoDescriptor, fmt.Errorf("inotify: watch %s: %w", path, added)
	}
	return Descriptor(intconv.Must[int32](wd)), nil
}

// Read waits for events and is those the kernel had, in order; one
// goroutine reads, and is done with their names before it reads again. It
// fails with os.ErrClosed once the watch is closed.
func (w *Watch) Read() (iter.Seq[Event], error) {
	n, err := w.file.Read(w.buf)
	if err != nil {
		return nil, fmt.Errorf("inotify: read: %w", err)
	}
	return parse(w.buf[:n]), nil
}

// SetReadDeadline is when a Read that waits fails with
// os.ErrDeadlineExceeded.
func (w *Watch) SetReadDeadline(at time.Time) error {
	if err := w.file.SetReadDeadline(at); err != nil {
		return fmt.Errorf("inotify: set the deadline of a read: %w", err)
	}
	return nil
}

// Wait returns once there are events, and leaves them for Drain: what
// happens until then is one batch, wherever it is drained. It fails with
// os.ErrClosed once the watch is closed.
func (w *Watch) Wait() error {
	w.failed = nil
	if err := w.conn.Read(w.queued); err != nil {
		return fmt.Errorf("inotify: wait: %w", w.ended(err))
	}
	return w.failed
}

func (w *Watch) isQueued(fd uintptr) bool {
	bytes, err := unix.IoctlGetInt(int(fd), unix.TIOCINQ)
	if err != nil {
		w.failed = fmt.Errorf("inotify: wait: %w", err)
		return true
	}
	return bytes > 0
}

// Drain hands handle the events the kernel has now, in order, and waits for
// none. An event's name is gone once handle returns. No other goroutine
// reads the watch meanwhile. It fails with os.ErrClosed once the watch is
// closed.
func (w *Watch) Drain(handle func(Event)) error {
	w.handle, w.failed = handle, nil
	err := w.conn.Control(w.drain)
	w.handle = nil
	if err != nil {
		return fmt.Errorf("inotify: drain: %w", w.ended(err))
	}
	return w.failed
}

// drainQueue reads until a read leaves room for another event, which says
// the queue is empty without a read that finds nothing.
func (w *Watch) drainQueue(fd uintptr) {
	for {
		n, err := unix.Read(int(fd), w.buf)
		if errors.Is(err, unix.EAGAIN) {
			return
		}
		if err != nil {
			w.failed = fmt.Errorf("inotify: drain: %w", err)
			return
		}
		for e := range parse(w.buf[:n]) {
			w.handle(e)
		}
		if len(w.buf)-n >= largestEvent {
			return
		}
	}
}

// ended is err of the raw descriptor, which has an error of its own for a
// closed file.
func (w *Watch) ended(err error) error {
	if w.closed.Load() {
		return os.ErrClosed
	}
	return err
}

// Close ends the watch and a Read or Wait waiting on it.
func (w *Watch) Close() error {
	w.closed.Store(true)
	if err := w.file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		return fmt.Errorf("inotify: close: %w", err)
	}
	return nil
}
