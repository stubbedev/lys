package settings

import (
	"io"
	"io/fs"
	"os"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// hostFiles is the filesystem the pages read and write: the system's
// at the composition root, a fake in tests. WriteFile replaces a file
// whole or not at all.
type hostFiles interface {
	ReadFile(path string) ([]byte, error)
	ReadDir(path string) ([]fs.DirEntry, error)
	Stat(path string) (fs.FileInfo, error)
	Lstat(path string) (fs.FileInfo, error)
	Readlink(path string) (string, error)
	OpenFile(path string, flag int) (io.Closer, error)
	MkdirAll(path string, perm fs.FileMode) error
	WriteFile(path string, data []byte, perm fs.FileMode) error
	Remove(path string) error
	MkdirTemp(pattern string) (string, error)
	RemoveAll(path string) error
}

type osFiles struct{}

func (osFiles) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) } //nolint:gosec // a path a page names

func (osFiles) ReadDir(path string) ([]fs.DirEntry, error) { return os.ReadDir(path) }

func (osFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }

func (osFiles) Lstat(path string) (fs.FileInfo, error) { return os.Lstat(path) }

func (osFiles) Readlink(path string) (string, error) { return os.Readlink(path) }

func (osFiles) OpenFile(path string, flag int) (io.Closer, error) {
	return os.OpenFile(path, flag, 0) //nolint:gosec // a device or file a page probes
}

func (osFiles) MkdirAll(path string, perm fs.FileMode) error { return os.MkdirAll(path, perm) }

func (osFiles) WriteFile(path string, data []byte, perm fs.FileMode) error {
	return atomicfile.WriteFile(path, data, perm)
}

func (osFiles) Remove(path string) error { return os.Remove(path) }

func (osFiles) MkdirTemp(pattern string) (string, error) { return os.MkdirTemp("", pattern) }

func (osFiles) RemoveAll(path string) error { return os.RemoveAll(path) }
