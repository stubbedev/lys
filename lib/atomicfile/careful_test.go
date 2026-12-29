package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func noFlags(string, string) error { return &os.LinkError{Op: "rename", Err: unix.EINVAL} }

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
	for name, renameNew := range map[string]rename{"at once": RenameNew, "where a rename has no flags": noFlags} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a")
			if err := createFile(path, []byte("one"), 0o600, renameNew); err != nil {
				t.Fatal(err)
			}
			holdsAlone(t, path, "one")
			if err := createFile(path, []byte("two"), 0o600, renameNew); !errors.Is(err, fs.ErrExist) {
				t.Errorf("over a file: %v, want fs.ErrExist", err)
			}
			holdsAlone(t, path, "one")
		})
	}
}

func TestReplaceFile(t *testing.T) {
	for name, exchange := range map[string]rename{"at once": Exchange, "where a rename has no flags": noFlags} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a")
			put(t, path, "one")
			if ok, err := replaceFile(path, []byte("one"), []byte("two"), exchange); !ok || err != nil {
				t.Fatalf("replaced %v, %v", ok, err)
			}
			holdsAlone(t, path, "two")
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
				t.Errorf("the mode is %v, %v", info.Mode(), err)
			}
			if ok, err := replaceFile(path, []byte("one"), []byte("three"), exchange); ok || err != nil {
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
			ok, err := replaceFile(path, []byte("one"), []byte("ours"), func(from, to string) error {
				if len(left) > 0 {
					put(t, path, left[0])
					left = left[1:]
				}
				return Exchange(from, to)
			})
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
	ok, err := replaceFile(path, []byte("one"), []byte("ours"), func(from, to string) error {
		if exchanged++; exchanged == 1 {
			put(t, path, "theirs")
		} else if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return Exchange(from, to)
	})
	if ok || err != nil {
		t.Errorf("replaced %v, %v", ok, err)
	}
	holdsAlone(t, path, "theirs")
}

func TestReplaceFileLeavesNothingBesideWhereItFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	put(t, path, "one")
	if ok, err := replaceFile(path, []byte("one"), []byte("two"), func(string, string) error { return unix.EIO }); ok || !errors.Is(err, unix.EIO) {
		t.Errorf("replaced %v, %v", ok, err)
	}
	holdsAlone(t, path, "one")
}
