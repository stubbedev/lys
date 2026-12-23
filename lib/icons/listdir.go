package icons

import (
	"fmt"
	"io/fs"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dirent"
)

// dirEntry is a directory entry's name and type, held by value so a
// listing of thousands of icons is one slice, not an allocation each.
type dirEntry struct {
	name string
	typ  fs.FileMode
}

func (e dirEntry) Name() string      { return e.name }
func (e dirEntry) IsDir() bool       { return e.typ.IsDir() }
func (e dirEntry) Type() fs.FileMode { return e.typ }

func listDir(dir string) ([]dirEntry, error) {
	fd, err := dirent.Open(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(fd) }()
	var out []dirEntry
	_, err = dirent.Each(fd, make([]byte, dirent.BufSize), func(e dirent.Entry) bool {
		if typ, ok := direntMode(e.Type); ok {
			out = append(out, dirEntry{name: string(e.Name), typ: typ})
		}
		return true
	})
	if err != nil {
		return out, fmt.Errorf("icons: list %s: %w", dir, err)
	}
	return out, nil
}

func direntMode(kind byte) (fs.FileMode, bool) {
	switch kind {
	case unix.DT_REG:
		return 0, true
	case unix.DT_DIR:
		return fs.ModeDir, true
	case unix.DT_LNK:
		return fs.ModeSymlink, true
	case unix.DT_FIFO:
		return fs.ModeNamedPipe, true
	case unix.DT_SOCK:
		return fs.ModeSocket, true
	case unix.DT_CHR:
		return fs.ModeDevice | fs.ModeCharDevice, true
	case unix.DT_BLK:
		return fs.ModeDevice, true
	}
	return 0, false
}
