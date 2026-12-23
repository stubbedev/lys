// Package kernfile reads the files the kernel makes up as they are read:
// those of procfs, sysfs, cgroupfs and debugfs. The os package registers
// what it opens with the runtime's poller, five system calls and more for
// a file that is never waited on; a Reader opens, reads to the end and
// closes, into a buffer it keeps.
package kernfile

import (
	"bytes"
	"errors"
	"io/fs"
	"iter"
	"slices"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Reader reads one file after the other into the same buffer. Its zero
// value is ready to use, and what a method returns is valid until the
// next call of any. It is not safe for concurrent use.
type Reader struct {
	buf []byte
}

// minRead is the room a read starts with: most attributes are shorter.
const minRead = 512

// Read is the whole file at path.
func (r *Reader) Read(path string) ([]byte, error) {
	return r.ReadAt(unix.AT_FDCWD, []byte(path))
}

// ReadAt is the whole file name, relative to the directory open at dir.
func (r *Reader) ReadAt(dir int, name []byte) ([]byte, error) {
	return r.ReadUntil(dir, name, func([]byte) bool { return false })
}

// ReadUntil is ReadAt of no more of the file than it takes until enough
// says so of what was read: a file never read to its end saves the read
// that finds it.
func (r *Reader) ReadUntil(dir int, name []byte, enough func(read []byte) bool) ([]byte, error) {
	fd, err := r.open(dir, name, unix.O_RDONLY|unix.O_CLOEXEC)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(fd) }()
	r.buf = r.buf[:0]
	for {
		if len(r.buf) == cap(r.buf) {
			r.buf = slices.Grow(r.buf, max(len(r.buf), minRead))
		}
		n, err := unix.Read(fd, r.buf[len(r.buf):cap(r.buf)])
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return nil, &fs.PathError{Op: "read", Path: string(name), Err: err}
		}
		r.buf = r.buf[:len(r.buf)+n]
		if n == 0 || enough(r.buf) {
			return r.buf, nil
		}
	}
}

// ReadLinkAt is what the link name, relative to the directory open at dir,
// leads to.
func (r *Reader) ReadLinkAt(dir int, name []byte) ([]byte, error) {
	if err := r.terminate("readlink", name); err != nil {
		return nil, err
	}
	start := len(r.buf)
	for room := minRead; ; room *= 2 {
		r.buf = slices.Grow(r.buf, room)
		target := r.buf[start:cap(r.buf)]
		n, _, errno := unix.Syscall6(unix.SYS_READLINKAT, uintptr(dir), uintptr(unsafe.Pointer(&r.buf[0])), uintptr(unsafe.Pointer(&target[0])), uintptr(len(target)), 0, 0) //nolint:gosec // the name and the target lie apart in the reader's buffer
		if errno != 0 {
			return nil, &fs.PathError{Op: "readlink", Path: string(name), Err: errno}
		}
		if int(n) < len(target) {
			return target[:n], nil
		}
	}
}

// OpenDirAt opens the directory name, relative to the directory open at
// dir, for the caller to list, to read from and to close.
func (r *Reader) OpenDirAt(dir int, name []byte) (int, error) {
	return r.open(dir, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC)
}

func (r *Reader) open(dir int, name []byte, flags int) (int, error) {
	if err := r.terminate("open", name); err != nil {
		return -1, err
	}
	for {
		fd, _, errno := unix.Syscall6(unix.SYS_OPENAT, uintptr(dir), uintptr(unsafe.Pointer(&r.buf[0])), uintptr(flags), 0, 0, 0) //nolint:gosec // the NUL-terminated name in the reader's buffer
		switch errno {
		case 0:
			return int(fd), nil
		case unix.EINTR:
		default:
			return -1, &fs.PathError{Op: "open", Path: string(name), Err: errno}
		}
	}
}

// terminate puts name in the buffer as the kernel takes it, a NUL behind
// it: x/sys/unix allocates a copy of every name it is given.
func (r *Reader) terminate(op string, name []byte) error {
	if bytes.IndexByte(name, 0) >= 0 {
		return &fs.PathError{Op: op, Path: string(name), Err: unix.EINVAL}
	}
	r.buf = append(append(r.buf[:0], name...), 0)
	return nil
}

// Fields are the lines "key: value" of a file such as /proc/<pid>/status,
// without the white space around the value; other lines are left out.
func Fields(raw []byte) iter.Seq2[[]byte, []byte] {
	return func(yield func(key, value []byte) bool) {
		for line := range bytes.Lines(raw) {
			key, value, ok := bytes.Cut(line, []byte(":"))
			if ok && !yield(key, bytes.TrimSpace(value)) {
				return
			}
		}
	}
}
