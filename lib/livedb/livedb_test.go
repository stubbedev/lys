package livedb

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func write(t *testing.T, path string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func hold(t *testing.T, path string) (release func()) {
	t.Helper()
	release = Hold(path)
	t.Cleanup(release)
	return release
}

func TestOnlyTheFilesOfAHeldDatabaseAreRefused(t *testing.T) {
	dir := t.TempDir()
	db := write(t, filepath.Join(dir, "real.db"))
	write(t, db+"-wal")
	write(t, db+"-shm")
	other := write(t, filepath.Join(dir, "other.db"))
	named := filepath.Join(dir, "named.db")
	if err := os.Symlink(db, named); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Link(db+"-shm", alias); err != nil {
		t.Fatal(err)
	}
	for _, heldAs := range []string{db, named} {
		release := hold(t, heldAs)
		for path, live := range map[string]bool{
			db: true, db + "-wal": true, db + "-shm": true, named: true, alias: true, other: false,
		} {
			f, err := Open(path)
			if got := errors.Is(err, ErrLive); got != live || (!live && err != nil) {
				t.Errorf("held as %s, opening %s: %v, want it refused %v", heldAs, path, err, live)
			}
			if err == nil {
				_ = f.Close()
			}
		}
		release()
		f, err := Open(db)
		if err != nil {
			t.Fatalf("a released database is refused: %v", err)
		}
		if b, err := io.ReadAll(f); err != nil || string(b) != "contents" {
			t.Errorf("read %q, %v", b, err)
		}
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}
}

// A database is held before it exists, so its files are found when they
// appear.
func TestAHeldDatabaseIsRefusedOnceItExists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.db")
	hold(t, path)
	if _, err := Open(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("opening a database before it exists: %v", err)
	}
	for _, suffix := range lockedSuffixes {
		write(t, path+suffix)
		if _, err := Open(path + suffix); !errors.Is(err, ErrLive) {
			t.Errorf("opening %s: %v, want it refused", path+suffix, err)
		}
	}
}

func TestEveryHoldOfADatabaseIsReleasedByItself(t *testing.T) {
	path := write(t, filepath.Join(t.TempDir(), "twice.db"))
	first, second := hold(t, path), hold(t, path)
	first()
	first()
	if _, err := Open(path); !errors.Is(err, ErrLive) {
		t.Errorf("a database held once more opens: %v", err)
	}
	second()
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

// recordLock locks the file at path as SQLite does, through a descriptor
// that stays open until the test ends.
func recordLock(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if err := unix.FcntlFlock(f.Fd(), unix.F_SETLK, &unix.Flock_t{Type: unix.F_WRLCK}); err != nil {
		t.Fatal(err)
	}
}

// locked reports whether the process holds a record lock on probe's file,
// asked as an open file description, whose locks conflict with those of
// its own process.
func locked(t *testing.T, probe *os.File) bool {
	t.Helper()
	asked := unix.Flock_t{Type: unix.F_WRLCK}
	if err := unix.FcntlFlock(probe.Fd(), unix.F_OFD_GETLK, &asked); err != nil {
		t.Fatal(err)
	}
	return asked.Type != unix.F_UNLCK
}

// A file being read as its database opens keeps its descriptor until the
// database closed: closing it earlier would drop the lock.
func TestAFileReadAsItsDatabaseOpensLeavesTheLock(t *testing.T) {
	path := write(t, filepath.Join(t.TempDir(), "racing.db"))
	probe, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = probe.Close() }()
	reading, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	release := hold(t, path)
	recordLock(t, path)
	if err := reading.Close(); err != nil {
		t.Fatal(err)
	}
	if !locked(t, probe) {
		t.Fatal("closing a file read since before its database opened dropped the database's lock")
	}
	release()
	if locked(t, probe) {
		t.Error("the file read is still open once its database is released")
	}
}
