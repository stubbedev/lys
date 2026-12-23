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

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
)

// BufferSize holds at least 64 events, whatever the names in them.
const BufferSize = 64 * (unix.SizeofInotifyEvent + unix.NAME_MAX + 1)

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

// Parse is the events of one read of an inotify descriptor.
func Parse(read []byte) iter.Seq[Event] {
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
	buf  []byte
}

// New is a watch of nothing yet.
func New() (*Watch, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("inotify: %w", err)
	}
	return &Watch{file: os.NewFile(uintptr(fd), "inotify"), buf: make([]byte, BufferSize)}, nil
}

// Add follows the events of mask at path, beside those already followed
// there: a path of an inode already watched has its descriptor.
func (w *Watch) Add(path string, mask uint32) (Descriptor, error) {
	return w.Set(path, mask|unix.IN_MASK_ADD)
}

// Set follows the events of mask at path, and no longer any other followed
// there.
func (w *Watch) Set(path string, mask uint32) (Descriptor, error) {
	conn, err := w.file.SyscallConn()
	if err != nil {
		return NoDescriptor, fmt.Errorf("inotify: watch %s: %w", path, err)
	}
	var wd int
	var added error
	if err := conn.Control(func(fd uintptr) { wd, added = unix.InotifyAddWatch(int(fd), path, mask) }); err != nil {
		return NoDescriptor, fmt.Errorf("inotify: watch %s: %w", path, err)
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
	return Parse(w.buf[:n]), nil
}

// Close ends the watch and a Read waiting on it.
func (w *Watch) Close() error {
	if err := w.file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		return fmt.Errorf("inotify: close: %w", err)
	}
	return nil
}
