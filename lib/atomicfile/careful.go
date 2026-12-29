package atomicfile

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Dir renames what is in one directory.
type Dir struct {
	fd     int
	rename func(fd int, from, to string, flags uint) error
}

// InDir is the open directory dir, for as long as it is open.
func InDir(dir *os.File) Dir { return Dir{fd: int(dir.Fd()), rename: renameIn} }

// anywhere takes paths for the names in it.
func anywhere() Dir { return Dir{fd: unix.AT_FDCWD, rename: renameIn} }

func renameIn(fd int, from, to string, flags uint) error {
	if err := unix.Renameat2(fd, from, fd, to, flags); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

func (d Dir) remove(name string) error {
	if err := unix.Unlinkat(d.fd, name, 0); err != nil {
		return &os.PathError{Op: "remove", Path: name, Err: err}
	}
	return nil
}

// RenameNew renames from to to, and fails with fs.ErrExist where something
// is there already.
func RenameNew(from, to string) error {
	return anywhere().rename(unix.AT_FDCWD, from, to, unix.RENAME_NOREPLACE)
}

// Exchange puts what is at each of two paths at the other, at once.
func Exchange(a, b string) error { return anywhere().rename(unix.AT_FDCWD, a, b, unix.RENAME_EXCHANGE) }

// unsupported reports a file system that knows no flags of a rename, as
// network ones do not.
func unsupported(err error) bool {
	return errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP)
}

// PutNew renames tmp to name, and fails with fs.ErrExist where something is
// there already. When it fails, tmp stays.
func (d Dir) PutNew(tmp, name string) error {
	err := d.rename(d.fd, tmp, name, unix.RENAME_NOREPLACE)
	if !unsupported(err) {
		return err
	}
	return d.claim(tmp, name)
}

// claim renames tmp to name once it has made name itself.
func (d Dir) claim(tmp, name string) error {
	fd, err := unix.Openat(d.fd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return &os.PathError{Op: "open", Path: name, Err: err}
	}
	if err := errors.Join(unix.Close(fd), d.rename(d.fd, tmp, name, 0)); err != nil {
		return errors.Join(err, d.remove(name))
	}
	return nil
}

// Swap puts tmp, which holds ours, in place of name if that holds was, and
// deletes that. Whatever else it holds, up to the very moment it is replaced,
// stays, and false is returned. Either way there is no tmp any more. Read
// tells what a name holds.
func Swap[C comparable](d Dir, tmp, name string, was, ours C, read func(name string) (C, error)) (bool, error) {
	put, expected := ours, was
	for swapped := true; ; swapped = false {
		err := d.rename(d.fd, tmp, name, unix.RENAME_EXCHANGE)
		if swapped && unsupported(err) {
			return replaceHeld(d, tmp, name, was, read)
		}
		switch {
		case errors.Is(err, fs.ErrNotExist) && !swapped:
			return false, d.rename(d.fd, tmp, name, unix.RENAME_NOREPLACE)
		case err != nil && swapped:
			return false, errors.Join(err, d.remove(tmp))
		case err != nil:
			return false, err
		}
		// What comes out and is not what was expected was written meanwhile:
		// it goes back, and what that brings out is held to the same.
		out, err := read(tmp)
		if err != nil {
			return false, err
		}
		if out == expected {
			return swapped, d.remove(tmp)
		}
		put, expected = out, put
	}
}

// replaceHeld renames tmp over name if that still holds was, on a file system
// that cannot exchange the two.
func replaceHeld[C comparable](d Dir, tmp, name string, was C, read func(name string) (C, error)) (bool, error) {
	there, err := read(name)
	if err == nil && there == was {
		if err = d.rename(d.fd, tmp, name, 0); err == nil {
			return true, nil
		}
	}
	return false, errors.Join(err, d.remove(tmp))
}

// Withdraw deletes name if it holds was. It is at tmp, which nothing is at
// yet, while that is looked at, and goes back if it holds anything else, for
// which false is returned. Where something new is at name by then, both stay,
// which is an error.
func Withdraw[C comparable](d Dir, name, tmp string, was C, read func(name string) (C, error)) (bool, error) {
	if err := d.rename(d.fd, name, tmp, 0); err != nil {
		return false, err
	}
	out, err := read(tmp)
	if err == nil && out == was {
		return true, d.remove(tmp)
	}
	if back := d.PutNew(tmp, name); back != nil {
		return false, errors.Join(err, fmt.Errorf("put back %s, which is at %s now: %w", name, tmp, back))
	}
	return false, err
}

// CreateFile is WriteFileDurable for a path nothing is at yet: it fails with
// fs.ErrExist where something is, and leaves that.
func CreateFile(path string, data []byte, perm os.FileMode) error {
	return anywhere().createFile(path, data, perm)
}

func (d Dir) createFile(path string, data []byte, perm os.FileMode) error {
	tmp, err := writeTemp(path, permOnly(perm), writeData(data))
	if err != nil {
		return err
	}
	if err := d.PutNew(tmp, path); err != nil {
		_ = unix.Unlink(tmp)
		return fmt.Errorf("atomicfile: create %s: %w", path, err)
	}
	return synced(path)
}

func synced(path string) error {
	if err := syncDir(filepath.Dir(path)); err != nil {
		return fmt.Errorf("atomicfile: sync the directory of %s: %w", path, err)
	}
	return nil
}

// ReplaceFile is WriteFileDurable for a file that holds was, with the
// permissions it has. One that holds anything else, up to the very moment it
// is replaced, stays, and false is returned.
func ReplaceFile(path string, was, data []byte) (replaced bool, err error) {
	return anywhere().replaceFile(path, was, data)
}

func (d Dir) replaceFile(path string, was, data []byte) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("atomicfile: replace %s: %w", path, err)
	}
	if there, err := held(path); err != nil || there != string(was) {
		return false, err
	}
	tmp, err := writeTemp(path, permOnly(info.Mode()), writeData(data))
	if err != nil {
		return false, err
	}
	replaced, err := Swap(d, tmp, path, string(was), string(data), held)
	if err != nil {
		return false, fmt.Errorf("atomicfile: replace %s: %w", path, err)
	}
	return replaced, synced(path)
}

func held(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the path the caller asked for
	return string(data), err
}

// RemoveFile removes a file that holds what sum is the SHA-256 of. One that
// holds anything else, up to the very moment it is removed, stays, and false is
// returned, with an error where Withdraw has one.
func RemoveFile(path string, sum [sha256.Size]byte) (removed bool, err error) {
	return anywhere().removeFile(path, sum)
}

func (d Dir) removeFile(path string, sum [sha256.Size]byte) (bool, error) {
	if there, err := sumOf(path); err != nil || there != sum {
		return false, err
	}
	f, tmp, err := createTemp(path)
	if err == nil {
		err = errors.Join(unix.Close(f.fd), d.remove(tmp))
	}
	if err != nil {
		return false, fmt.Errorf("atomicfile: remove %s: %w", path, err)
	}
	removed, err := Withdraw(d, path, tmp, sum, sumOf)
	if err != nil {
		return false, fmt.Errorf("atomicfile: remove %s: %w", path, err)
	}
	return removed, synced(path)
}

func sumOf(path string) (sum [sha256.Size]byte, err error) {
	f, err := os.Open(path) //nolint:gosec // the path the caller asked for
	if err != nil {
		return sum, fmt.Errorf("atomicfile: %w", err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, fmt.Errorf("atomicfile: read %s: %w", path, err)
	}
	h.Sum(sum[:0])
	return sum, nil
}
