package xkb

import (
	"io/fs"
	"os"
)

// Files is the filesystem a Context finds its include paths, keymap and
// rules sources and Compose files in, by the paths the system names them
// with.
type Files interface {
	Stat(path string) (fs.FileInfo, error)
	ReadDir(path string) ([]fs.DirEntry, error)
	ReadFile(path string) ([]byte, error)
}

// OSFiles is the system's filesystem.
type OSFiles struct{}

// Stat is os.Stat.
func (OSFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }

// ReadDir is os.ReadDir.
func (OSFiles) ReadDir(path string) ([]fs.DirEntry, error) { return os.ReadDir(path) }

// ReadFile is os.ReadFile.
func (OSFiles) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:gosec // an include path, a keymap or rules source or a Compose file, as libxkbcommon follows them
}
