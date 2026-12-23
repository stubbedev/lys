package meter

import (
	"errors"
	"io/fs"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dirent"
	"github.com/stubbedev/lys/lib/kernfile"
)

// files reads the kernel's files and lists its directories, one after the
// other, through a buffer for each.
type files struct {
	kernfile.Reader
	entries []byte
}

func newFiles() files { return files{entries: make([]byte, dirent.BufSize)} }

// list is the sorted names of the entries keep takes of the directory at
// path.
func (f *files) list(path string, keep func(dirent.Entry) bool) ([]string, error) {
	dir, err := f.OpenDirAt(unix.AT_FDCWD, []byte(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dir) }()
	return f.names(dir, keep)
}

// names is list of the directory open at dir.
func (f *files) names(dir int, keep func(dirent.Entry) bool) ([]string, error) {
	var names []string
	_, err := dirent.Each(dir, f.entries, func(e dirent.Entry) bool {
		if keep(e) {
			names = append(names, string(e.Name))
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

// Gone reports the error of a process, a thread or a cgroup that went away
// while it was read: a name no longer there, a process no longer there
// behind its open file, or a cgroup no longer there behind its.
func Gone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ESRCH) || errors.Is(err, unix.ENODEV)
}
