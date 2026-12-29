package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// noFlags is a directory of a file system whose renames have no flags.
func noFlags() Dir {
	d := anywhere()
	d.rename = func(fd int, from, to string, flags uint) error {
		if flags != 0 {
			return &os.LinkError{Op: "rename", Err: unix.EINVAL}
		}
		return renameIn(fd, from, to, 0)
	}
	return d
}

// meanwhile does something before each rename.
func meanwhile(do func()) Dir {
	d := anywhere()
	d.rename = func(fd int, from, to string, flags uint) error {
		do()
		return renameIn(fd, from, to, flags)
	}
	return d
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
}

// holdsAlone fails unless path holds text and nothing is beside it.
func holdsAlone(t *testing.T, path, text string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != text {
		t.Errorf("%s holds %q, %v, want %q", filepath.Base(path), got, err, text)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Errorf("beside it are %v, %v", entries, err)
	}
}

func TestCreateFile(t *testing.T) {
	for name, d := range map[string]Dir{"at once": anywhere(), "where a rename has no flags": noFlags()} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a")
			if err := d.createFile(path, []byte("one"), 0o600); err != nil {
				t.Fatal(err)
			}
			holdsAlone(t, path, "one")
			if err := d.createFile(path, []byte("two"), 0o600); !errors.Is(err, fs.ErrExist) {
				t.Errorf("over a file: %v, want fs.ErrExist", err)
			}
			holdsAlone(t, path, "one")
		})
	}
}

func TestReplaceFile(t *testing.T) {
	for name, d := range map[string]Dir{"at once": anywhere(), "where a rename has no flags": noFlags()} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a")
			put(t, path, "one")
			if ok, err := d.replaceFile(path, []byte("one"), []byte("two")); !ok || err != nil {
				t.Fatalf("replaced %v, %v", ok, err)
			}
			holdsAlone(t, path, "two")
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
				t.Errorf("the mode is %v, %v", info.Mode(), err)
			}
			if ok, err := d.replaceFile(path, []byte("one"), []byte("three")); ok || err != nil {
				t.Errorf("another text was replaced: %v, %v", ok, err)
			}
			holdsAlone(t, path, "two")
		})
	}
	if _, err := ReplaceFile(filepath.Join(t.TempDir(), "none"), nil, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
}

func TestReplaceFileKeepsWhatIsWrittenMeanwhile(t *testing.T) {
	for name, writes := range map[string][]string{
		"once":                    {"theirs"},
		"again as it is put back": {"theirs", "later"},
		"and again":               {"theirs", "later", "last"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a")
			put(t, path, "one")
			left := writes
			ok, err := meanwhile(func() {
				if len(left) > 0 {
					put(t, path, left[0])
					left = left[1:]
				}
			}).replaceFile(path, []byte("one"), []byte("ours"))
			if ok || err != nil {
				t.Errorf("replaced %v, %v", ok, err)
			}
			holdsAlone(t, path, writes[len(writes)-1])
		})
	}
}

func TestReplaceFileLosesNothingOfAFileThatGoes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	put(t, path, "one")
	exchanged := 0
	ok, err := meanwhile(func() {
		switch exchanged++; exchanged {
		case 1:
			put(t, path, "theirs")
		case 2:
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
	}).replaceFile(path, []byte("one"), []byte("ours"))
	if ok || err != nil {
		t.Errorf("replaced %v, %v", ok, err)
	}
	holdsAlone(t, path, "theirs")
}

func TestReplaceFileLeavesNothingBesideWhereItFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	put(t, path, "one")
	broken := anywhere()
	broken.rename = func(int, string, string, uint) error { return unix.EIO }
	if ok, err := broken.replaceFile(path, []byte("one"), []byte("two")); ok || !errors.Is(err, unix.EIO) {
		t.Errorf("replaced %v, %v", ok, err)
	}
	holdsAlone(t, path, "one")
}

func TestWithdraw(t *testing.T) {
	open := func(t *testing.T, path string) Dir {
		dir, err := os.Open(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = dir.Close() })
		return InDir(dir)
	}
	in := func(path string) func(string) (string, error) {
		return func(name string) (string, error) { return held(filepath.Join(filepath.Dir(path), name)) }
	}
	path := filepath.Join(t.TempDir(), "a")
	put(t, path, "theirs")
	if ok, err := Withdraw(open(t, path), "a", "tmp", "one", in(path)); ok || err != nil {
		t.Errorf("another text was deleted: %v, %v", ok, err)
	}
	holdsAlone(t, path, "theirs")
	if ok, err := Withdraw(open(t, path), "a", "tmp", "theirs", in(path)); !ok || err != nil {
		t.Errorf("deleted %v, %v", ok, err)
	}
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) > 0 {
		t.Errorf("there stays %v, %v", entries, err)
	}
	if ok, err := Withdraw(open(t, path), "a", "tmp", "", in(path)); ok || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("what is not there: %v, %v", ok, err)
	}

	put(t, path, "theirs")
	ok, err := Withdraw(open(t, path), "a", "tmp", "one", func(name string) (string, error) {
		put(t, path, "later")
		return in(path)(name)
	})
	if ok || !errors.Is(err, fs.ErrExist) {
		t.Errorf("with something new in its place: %v, %v", ok, err)
	}
	if later, _ := held(path); later != "later" {
		t.Errorf("the new one holds %q", later)
	}
	if theirs, _ := in(path)("tmp"); theirs != "theirs" {
		t.Errorf("what was there holds %q", theirs)
	}
}
