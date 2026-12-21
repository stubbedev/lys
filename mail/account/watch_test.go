package account

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/waittest"
)

func watch(t *testing.T, path string) *Watcher {
	t.Helper()
	w, err := Watch(path, time.Millisecond, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	return w
}

func TestWatchTicksWhenTheAccountsFileIsWrittenOrRemoved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent", FileName)
	w := watch(t, path)
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the accounts directory was not made private: %v %v", info, err)
	}
	if err := Save(path, Config{Accounts: []Account{{ID: "work", Identity: Identity{Address: "ada@example.org"}, IMAP: Server{Host: "imap.example.org"}, SMTP: Server{Host: "smtp.example.org"}}}}); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, w.Changed(), "a tick for the saved file")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, w.Changed(), "a tick for the removed file")
}

func TestWatchConcernsOnlyTheAccountsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	w := watch(t, path)
	dir := filepath.Dir(path)
	for name, c := range map[string]struct {
		path string
		want bool
	}{
		"the file":     {path, true},
		"a save file":  {filepath.Join(dir, ".accounts.yaml.tmp"), false},
		"another file": {filepath.Join(dir, "notes.txt"), false},
		"backup file":  {filepath.Join(dir, FileName+"~"), false},
	} {
		if got := w.concerns(fsd.Event{Path: c.path, Kind: fsd.Modify}); got != c.want {
			t.Errorf("%s: concerns %v, want %v", name, got, c.want)
		}
	}
}

func TestWatchRefusesWhatItCannotWatch(t *testing.T) {
	if _, err := Watch(filepath.Join(t.TempDir(), FileName), 0, func(error) {}); err == nil {
		t.Error("a watch without a quiet period started")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Watch(filepath.Join(file, FileName), time.Millisecond, func(error) {}); err == nil {
		t.Error("a watch under a regular file started")
	}
}
