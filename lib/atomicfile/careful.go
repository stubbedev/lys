package atomicfile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// RenameNew renames from to to, and fails with fs.ErrExist where something
// is there already.
func RenameNew(from, to string) error {
	return renameWith(from, to, unix.RENAME_NOREPLACE)
}

// Exchange puts what is at each of two paths at the other, at once.
func Exchange(a, b string) error { return renameWith(a, b, unix.RENAME_EXCHANGE) }

func renameWith(from, to string, flags uint) error {
	if err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, flags); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// unsupported reports a file system that knows no flags of a rename, as
// network ones do not.
func unsupported(err error) bool {
	return errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP)
}

type rename func(from, to string) error

// CreateFile is WriteFileDurable for a path nothing is at yet: it fails with
// fs.ErrExist where something is, and leaves that.
func CreateFile(path string, data []byte, perm os.FileMode) error {
	return createFile(path, data, perm, RenameNew)
}

func createFile(path string, data []byte, perm os.FileMode, renameNew rename) error {
	tmp, err := writeTemp(path, permOnly(perm), writeData(data))
	if err != nil {
		return err
	}
	err = renameNew(tmp, path)
	if unsupported(err) {
		err = claim(tmp, path)
	}
	if err != nil {
		_ = unix.Unlink(tmp)
		return fmt.Errorf("atomicfile: create %s: %w", path, err)
	}
	return synced(path)
}

// claim renames tmp to path once it has made path itself.
func claim(tmp, path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the path the caller asked for
	if err != nil {
		return err
	}
	if err := errors.Join(f.Close(), os.Rename(tmp, path)); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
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
	return replaceFile(path, was, data, Exchange)
}

func replaceFile(path string, was, data []byte, exchange rename) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("atomicfile: replace %s: %w", path, err)
	}
	if same, err := holds(path, was); err != nil || !same {
		return false, err
	}
	tmp, err := writeTemp(path, permOnly(info.Mode()), writeData(data))
	if err != nil {
		return false, err
	}
	replaced, err := swap(tmp, path, was, data, exchange)
	if err != nil {
		return false, fmt.Errorf("atomicfile: replace %s: %w", path, err)
	}
	return replaced, synced(path)
}

// swap exchanges tmp, which holds data, with path. What comes out and is not
// what was expected was written meanwhile: it goes back, and what that brings
// out is held to the same. Where the file is gone by then, it is there again.
func swap(tmp, path string, was, data []byte, exchange rename) (bool, error) {
	put, expected := data, was
	for replaced := true; ; replaced = false {
		err := exchange(tmp, path)
		if replaced && unsupported(err) {
			return replaceHeld(tmp, path, was)
		}
		switch {
		case err != nil && replaced:
			_ = unix.Unlink(tmp)
			return false, err
		case errors.Is(err, fs.ErrNotExist):
			return false, RenameNew(tmp, path)
		case err != nil:
			return false, err
		}
		out, err := os.ReadFile(tmp) //nolint:gosec // the temporary beside the path the caller asked for
		if err != nil {
			return false, err
		}
		if bytes.Equal(out, expected) {
			return replaced, os.Remove(tmp)
		}
		put, expected = out, put
	}
}

// replaceHeld renames tmp over path if that still holds was, on a file system
// that cannot exchange the two.
func replaceHeld(tmp, path string, was []byte) (bool, error) {
	same, err := holds(path, was)
	if err == nil && same {
		if err = os.Rename(tmp, path); err == nil {
			return true, nil
		}
	}
	return false, errors.Join(err, os.Remove(tmp))
}

func holds(path string, data []byte) (bool, error) {
	there, err := os.ReadFile(path) //nolint:gosec // the path the caller asked for
	if errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("atomicfile: %s: %w", path, err)
	}
	return bytes.Equal(there, data), err
}
