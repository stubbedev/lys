package dirent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func opened(t *testing.T, dir string) int {
	t.Helper()
	fd, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(fd) })
	return fd
}

func TestEachHandsOnEveryEntryWithItsInodeAndType(t *testing.T) {
	dir := t.TempDir()
	want := map[string]Entry{}
	made := func(name string, typ uint8, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var st unix.Stat_t
		if err := unix.Lstat(filepath.Join(dir, name), &st); err != nil {
			t.Fatal(err)
		}
		want[name] = Entry{Ino: st.Ino, Type: typ}
	}
	made("sub", unix.DT_DIR, os.Mkdir(filepath.Join(dir, "sub"), 0o700))
	made("link", unix.DT_LNK, os.Symlink("nowhere", filepath.Join(dir, "link")))
	made("pipe", unix.DT_FIFO, unix.Mkfifo(filepath.Join(dir, "pipe"), 0o600))
	for i := range 1000 {
		name := fmt.Sprintf("many-%04d-with-a-long-name-to-fill-a-read.svg", i)
		made(name, unix.DT_REG, os.WriteFile(filepath.Join(dir, name), nil, 0o600))
	}
	seen := 0
	calls, err := Each(opened(t, dir), make([]byte, BufSize), func(e Entry) bool {
		seen++
		if w, ok := want[string(e.Name)]; !ok || e.Ino != w.Ino || e.Type != w.Type {
			t.Errorf("entry %q is inode %d of type %d, want %d of type %d", e.Name, e.Ino, e.Type, w.Ino, w.Type)
		}
		return true
	})
	if err != nil || seen != len(want) || calls < 3 {
		t.Errorf("%d entries in %d calls, %v; want %d in several", seen, calls, err, len(want))
	}
	seen = 0
	if _, err := Each(opened(t, dir), make([]byte, BufSize), func(Entry) bool { seen++; return false }); err != nil || seen != 1 {
		t.Errorf("a visit that saw enough was handed %d entries, %v", seen, err)
	}
}

func TestOpenRefusesWhatIsNoDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]error{filepath.Join(dir, "missing"): fs.ErrNotExist, file: syscall.ENOTDIR} {
		if _, err := Open(path); !errors.Is(err, want) {
			t.Errorf("opening %s: %v, want %v", path, err, want)
		}
	}
	if _, err := Each(-1, make([]byte, BufSize), func(Entry) bool { return true }); !errors.Is(err, unix.EBADF) {
		t.Errorf("listing no directory: %v", err)
	}
}

// record is a directory record naming name, of no type.
func record(name string, reclen byte) []byte {
	rec := make([]byte, 32)
	rec[reclenAt] = reclen
	copy(rec[nameAt:], name)
	return rec
}

func TestAnEntryOfUnknownTypeIsStated(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("nowhere", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	fd := opened(t, dir)
	for name, want := range map[string]uint8{"link": unix.DT_LNK, "gone": unix.DT_UNKNOWN} {
		if _, err := parse(fd, record(name, 32), func(e Entry) bool {
			if string(e.Name) != name || e.Type != want {
				t.Errorf("entry %q of type %d, want %q of type %d", e.Name, e.Type, name, want)
			}
			return true
		}); err != nil {
			t.Error(err)
		}
	}
}

func TestATruncatedRecordIsAnError(t *testing.T) {
	for what, rec := range map[string][]byte{"a short record": make([]byte, 8), "a record longer than the read": record("name", 200), "a record shorter than its header": record("name", 4)} {
		if _, err := parse(-1, rec, func(Entry) bool { return true }); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
}
