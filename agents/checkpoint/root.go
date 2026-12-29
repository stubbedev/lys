package checkpoint

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// root is the open directory of a project whose files are put back.
type root struct{ *os.File }

func openRoot(at string) (root, error) {
	dir, err := os.OpenFile(at, os.O_RDONLY|unix.O_DIRECTORY, 0)
	return root{dir}, err
}

// folder is a directory of a project, open, so that no link that is put in
// its path leads elsewhere.
type folder struct {
	*os.File
	atomicfile.Dir
}

// folder opens the directory at path, which is below the root by no link.
func (r root) folder(path string) (folder, error) {
	fd, err := unix.Openat2(int(r.Fd()), path, &unix.OpenHow{
		Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return folder{}, &os.PathError{Op: "open", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(fd), path)
	return folder{file, atomicfile.InDir(file)}, nil
}

// blocked reports a directory that is not there because something else is.
func blocked(err error) bool { return errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) }

// makeFolder is folder of a directory that is made when it is not there.
func (r root) makeFolder(path string) (folder, error) {
	f, err := r.folder(path)
	if path == "." || !errors.Is(err, fs.ErrNotExist) {
		return f, err
	}
	above, err := r.makeFolder(filepath.Dir(path))
	if err != nil {
		return folder{}, err
	}
	defer func() { _ = above.Close() }()
	if err := unix.Mkdirat(int(above.Fd()), filepath.Base(path), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return folder{}, &os.PathError{Op: "mkdir", Path: path, Err: err}
	}
	return r.folder(path)
}

// prune deletes the directory at path and those above it that are empty.
func (r root) prune(path string) {
	for ; path != "."; path = filepath.Dir(path) {
		above, err := r.folder(filepath.Dir(path))
		if err != nil {
			return
		}
		err = errors.Join(unix.Unlinkat(int(above.Fd()), filepath.Base(path), unix.AT_REMOVEDIR), above.Close())
		if err != nil {
			return
		}
	}
}

// held is what there is of a file, but not when it was written.
type held struct {
	mode fs.FileMode
	link string
	hash string
}

func (e entry) held() held {
	if e.Link != "" {
		return held{mode: fs.ModeSymlink, link: e.Link}
	}
	return held{mode: e.Mode, hash: e.Hash}
}

// read is what is at name. Of what is no file and no link, and of a file too
// large to have been kept, it is only the mode.
func (f folder) read(name string) (held, error) {
	fd, err := unix.Openat(int(f.Fd()), name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return held{}, &os.PathError{Op: "open", Path: name, Err: err}
	}
	at := os.NewFile(uintptr(fd), name)
	defer func() { _ = at.Close() }()
	info, err := at.Stat()
	if err != nil {
		return held{}, err
	}
	switch {
	case info.Mode().Type() == fs.ModeSymlink:
		to := make([]byte, unix.PathMax)
		n, err := unix.Readlinkat(fd, "", to)
		if err != nil {
			return held{}, &os.PathError{Op: "readlink", Path: name, Err: err}
		}
		return held{mode: fs.ModeSymlink, link: string(to[:n])}, nil
	case !info.Mode().IsRegular() || info.Size() > maxFile:
		return held{mode: info.Mode()}, nil
	}
	content, err := f.content(name)
	if errors.Is(err, fs.ErrPermission) {
		return held{mode: info.Mode()}, nil
	}
	return held{mode: info.Mode().Perm(), hash: Digest(content)}, err
}

func (f folder) content(name string) ([]byte, error) {
	fd, err := unix.Openat(int(f.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}
	file := os.NewFile(uintptr(fd), name)
	content, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	return content, errors.Join(err, file.Close())
}

// temporary is what the name of a file begins with while it is on its way.
const temporary = ".lys-restored-"

func newTemporary() string { return temporary + rand.Text() }

// withdraw deletes a file and the directories it leaves empty, false when it
// is not as was says.
func (r root) withdraw(was entry) (bool, error) {
	dir, name := filepath.Dir(was.Path), filepath.Base(was.Path)
	f, err := r.folder(dir)
	if errors.Is(err, fs.ErrNotExist) || blocked(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	there, err := f.read(name)
	if errors.Is(err, fs.ErrNotExist) || err == nil && there != was.held() {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	gone, err := f.withdraw(name, was)
	if gone && err == nil {
		r.prune(dir)
	}
	return gone, err
}

func (f folder) withdraw(name string, was entry) (bool, error) {
	gone, err := atomicfile.Withdraw(f.Dir, name, newTemporary(), was.held(), f.read)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return gone, err
}

// write puts e in place of what was says is there, the zero entry for
// nothing. It is false when something else is.
func (s Store) write(r root, e, was entry) (bool, error) {
	dir, name := filepath.Dir(e.Path), filepath.Base(e.Path)
	f, err := r.makeFolder(dir)
	if blocked(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	there, err := f.read(name)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil || there != was.heldOrNothing() {
		r.prune(dir)
		return false, err
	}
	tmp := newTemporary()
	if err := s.writeNew(f, tmp, e); err != nil {
		r.prune(dir)
		return false, err
	}
	return f.put(tmp, name, e, was)
}

// put renames tmp, which holds e, to name while was is what is there.
func (f folder) put(tmp, name string, e, was entry) (bool, error) {
	if was != (entry{}) {
		put, err := atomicfile.Swap(f.Dir, tmp, name, was.held(), e.held(), f.read)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return put, err
	}
	err := f.PutNew(tmp, name)
	if err == nil {
		return true, nil
	}
	removed := unix.Unlinkat(int(f.Fd()), tmp, 0)
	if errors.Is(err, fs.ErrExist) {
		return false, removed
	}
	return false, errors.Join(err, removed)
}

// heldOrNothing is the zero held for the zero entry.
func (e entry) heldOrNothing() held {
	if e == (entry{}) {
		return held{}
	}
	return e.held()
}

// writeNew writes e to name, where nothing is.
func (s Store) writeNew(f folder, name string, e entry) error {
	if e.Link != "" {
		if err := unix.Symlinkat(e.Link, int(f.Fd()), name); err != nil {
			return &os.PathError{Op: "symlink", Path: name, Err: err}
		}
		return nil
	}
	content, err := s.get(e.Hash)
	if err != nil {
		return err
	}
	fd, err := unix.Openat(int(f.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return &os.PathError{Op: "open", Path: name, Err: err}
	}
	file := os.NewFile(uintptr(fd), name)
	_, err = io.Copy(file, bytes.NewReader(content))
	if err = errors.Join(err, file.Chmod(e.Mode), file.Close()); err != nil {
		return errors.Join(err, unix.Unlinkat(int(f.Fd()), name, 0))
	}
	return nil
}
