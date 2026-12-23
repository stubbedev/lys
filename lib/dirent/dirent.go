// Package dirent lists a directory through getdents64, handing on each
// entry as the kernel wrote it: no string, os.FileInfo or os.DirEntry is
// made per name, and each entry's inode number comes with it.
package dirent

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"

	"golang.org/x/sys/unix"
)

// BufSize is a buffer Each reads about a thousand names a call into.
const BufSize = 32 << 10

// linux_dirent64: d_ino, d_off, then d_reclen, d_type and the name.
const (
	reclenAt = 16
	typeAt   = 18
	nameAt   = 19
)

// Entry is one entry of a directory.
type Entry struct {
	// Name lies in the buffer Each read into, a NUL behind it, and is
	// valid only during the visit.
	Name []byte
	Ino  uint64
	// Type is a unix.DT_ value; DT_UNKNOWN only for an entry gone before
	// a filesystem telling no types could be asked for its.
	Type uint8
}

// Open opens dir for Each.
func Open(dir string) (fd int, err error) {
	for {
		fd, err = unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err == nil {
			return fd, nil
		}
		if !errors.Is(err, unix.EINTR) {
			return -1, &fs.PathError{Op: "open", Path: dir, Err: err}
		}
	}
}

// Each hands visit every entry of the directory open at fd but . and ..,
// read into buf, until visit returns false. It reports the getdents64
// calls made.
func Each(fd int, buf []byte, visit func(Entry) bool) (calls int, err error) {
	for {
		n, err := unix.Getdents(fd, buf)
		calls++
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return calls, fmt.Errorf("getdents: %w", err)
		}
		if n == 0 {
			return calls, nil
		}
		more, err := parse(fd, buf[:n], visit)
		if err != nil || !more {
			return calls, err
		}
	}
}

// parse hands visit the entries of one read, false once visit has seen
// enough.
func parse(fd int, buf []byte, visit func(Entry) bool) (more bool, err error) {
	for len(buf) > 0 {
		if len(buf) < nameAt {
			return false, fmt.Errorf("a directory record of %d bytes", len(buf))
		}
		reclen := int(binary.NativeEndian.Uint16(buf[reclenAt:]))
		if reclen < nameAt || reclen > len(buf) {
			return false, fmt.Errorf("a directory record of %d bytes in %d", reclen, len(buf))
		}
		e := Entry{Name: cut(buf[nameAt:reclen]), Ino: binary.NativeEndian.Uint64(buf), Type: buf[typeAt]}
		buf = buf[reclen:]
		if string(e.Name) == "." || string(e.Name) == ".." {
			continue
		}
		if e.Type == unix.DT_UNKNOWN {
			e.Type = typeOf(fd, string(e.Name))
		}
		if !visit(e) {
			return false, nil
		}
	}
	return true, nil
}

// cut is name up to its NUL.
func cut(name []byte) []byte {
	for i, c := range name {
		if c == 0 {
			return name[:i]
		}
	}
	return name
}

// typeOf is the DT_ value of name in the directory open at fd, not
// following a link: the type bits of its mode, shifted down. DT_UNKNOWN
// when it cannot be stated.
func typeOf(fd int, name string) uint8 {
	var st unix.Stat_t
	if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return unix.DT_UNKNOWN
	}
	return uint8(st.Mode & unix.S_IFMT >> 12)
}
