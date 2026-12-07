package files

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// The browse folder's lock file, which making a private folder and
// sweeping hold, so no sweep sees a folder made but not yet locked.
const browseLockName = ".lock"

// browseFolder is a private folder an archive is browsed in, and the
// lock its instance holds on it for as long as it is browsed.
type browseFolder struct {
	dir  string
	lock *os.File
}

// release removes the folder, then lets its lock go.
func (b browseFolder) release() error {
	return errors.Join(removeStage(b.dir), b.lock.Close())
}

// lockRoot takes the browse folder root's lock, blocking until it is
// free, and returns what lets it go.
func lockRoot(root string) (func() error, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(root, browseLockName), os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // the app's own cache
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return nil, errors.Join(&os.PathError{Op: "lock", Path: f.Name(), Err: err}, f.Close())
	}
	return f.Close, nil
}

// lockFolder takes a folder's lock without waiting: false when another
// holds it.
func lockFolder(dir string) (*os.File, bool, error) {
	f, err := os.Open(dir) //nolint:gosec // a private folder of the browse folder
	if err != nil {
		return nil, false, err
	}
	err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	switch {
	case errors.Is(err, unix.EWOULDBLOCK):
		return nil, false, f.Close()
	case err != nil:
		return nil, false, errors.Join(&os.PathError{Op: "lock", Path: dir, Err: err}, f.Close())
	}
	return f, true, nil
}

// newBrowseFolder makes a private folder under root, locked by this
// instance until it is released.
func newBrowseFolder(root string) (_ browseFolder, err error) {
	unlock, err := lockRoot(root)
	if err != nil {
		return browseFolder{}, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	dir, err := os.MkdirTemp(root, "archive-")
	if err != nil {
		return browseFolder{}, err
	}
	lock, ok, err := lockFolder(dir)
	if err == nil && !ok {
		err = fmt.Errorf("lock the browse folder %s: taken", dir)
	}
	if err != nil {
		return browseFolder{}, errors.Join(err, os.Remove(dir))
	}
	return browseFolder{dir: dir, lock: lock}, nil
}

// sweepBrowsed removes the private folders under root that no running
// instance holds: those a crash left behind.
func sweepBrowsed(root string) error {
	unlock, err := lockRoot(root)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	var stale []browseFolder
	for _, e := range entries {
		if e.Name() == browseLockName || !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		lock, ok, lerr := lockFolder(dir)
		switch {
		case errors.Is(lerr, os.ErrNotExist):
		case lerr != nil:
			err = errors.Join(err, lerr)
		case ok:
			stale = append(stale, browseFolder{dir: dir, lock: lock})
		}
	}
	err = errors.Join(err, unlock())
	for _, b := range stale {
		err = errors.Join(err, b.release())
	}
	return err
}
