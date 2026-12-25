// Package livedb keeps the locks of the SQLite databases this process
// has open. Closing any descriptor of a file drops every POSIX record
// lock the process holds on it, whichever descriptor took it, and SQLite
// holds one on a database's -shm for as long as a WAL connection is open:
// once it is gone, another process may reset the log under the
// connection. A store holds its database here, and code that reads files
// the user names opens them with Open.
package livedb

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// ErrLive is that a file is a database this process has open, its log or
// its shared memory.
var ErrLive = errors.New("a database this process has open")

// lockedSuffixes end the files of a database SQLite locks or maps.
var lockedSuffixes = [...]string{"", "-wal", "-shm"}

// database is one hold of the database at path.
type database struct {
	path string
	// real is path without symlinks, which SQLite names the log and the
	// shared memory after; empty until the database exists.
	real string
}

// has reports whether info is one of the database's files.
func (d *database) has(info fs.FileInfo) (bool, error) {
	if d.real == "" {
		resolved, err := filepath.EvalSymlinks(d.path)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		d.real = resolved
	}
	for _, suffix := range lockedSuffixes {
		own, err := os.Stat(d.real + suffix)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if os.SameFile(own, info) {
			return true, nil
		}
	}
	return false, nil
}

// live is what this process holds: its record locks are the process's,
// so there is one set of them.
var live struct {
	mu        sync.Mutex
	databases []*database
	// parked are the files closed while a database they belong to was
	// held.
	parked []*os.File
}

// isLive reports whether info is a file of a held database. live.mu is
// held.
func isLive(info fs.FileInfo) (bool, error) {
	for _, d := range live.databases {
		if is, err := d.has(info); is || err != nil {
			return is, err
		}
	}
	return false, nil
}

// Hold marks the database at path as open in this process until release.
// Call it before opening the database, and release after closing it.
func Hold(path string) (release func()) {
	d := &database{path: path}
	live.mu.Lock()
	defer live.mu.Unlock()
	live.databases = append(live.databases, d)
	return d.release
}

// release ends the hold and closes the files that waited for it.
func (d *database) release() {
	live.mu.Lock()
	defer live.mu.Unlock()
	live.databases = slices.DeleteFunc(live.databases, func(o *database) bool { return o == d })
	parked := live.parked
	live.parked = nil
	for _, f := range parked {
		_ = closeUnlessLive(f)
	}
}

// closeUnlessLive closes f, or parks it when it belongs to a held
// database or that cannot be told. live.mu is held, so no database is
// opened between the two.
func closeUnlessLive(f *os.File) error {
	if len(live.databases) > 0 {
		info, err := f.Stat()
		is := false
		if err == nil {
			is, err = isLive(info)
		}
		if is || err != nil {
			live.parked = append(live.parked, f)
			return err
		}
	}
	return f.Close()
}

// File is a file open for reading.
type File struct{ f *os.File }

// Open opens the file at path for reading, or fails with ErrLive, opening
// nothing, when it belongs to a database this process has open.
func Open(path string) (*File, error) {
	if err := refuse(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path) //nolint:gosec // the caller's file
	if err != nil {
		return nil, err
	}
	return &File{f: f}, nil
}

func refuse(path string) error {
	live.mu.Lock()
	defer live.mu.Unlock()
	if len(live.databases) == 0 {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	is, err := isLive(info)
	switch {
	case err != nil:
		return fmt.Errorf("open %s: look for it among the open databases: %w", path, err)
	case is:
		return fmt.Errorf("open %s: %w", path, ErrLive)
	}
	return nil
}

// Read reads the next bytes of the file.
func (f *File) Read(p []byte) (int, error) { return f.f.Read(p) }

// Close closes the file. The descriptor of one whose database was opened
// meanwhile stays open until the database is released.
func (f *File) Close() error {
	live.mu.Lock()
	defer live.mu.Unlock()
	return closeUnlessLive(f.f)
}
