package accountsfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/waittest"
)

func watch(t *testing.T, s Store) *Watcher {
	t.Helper()
	w, err := s.Watch(time.Millisecond, func(err error) { t.Error(err) })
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
	for _, dir := range []string{"absent", "ab*sent[1]{a,b}?"} {
		t.Run(dir, func(t *testing.T) { testWatchTicks(t, storeIn(t, filepath.Join(t.TempDir(), dir))) })
	}
}

func testWatchTicks(t *testing.T, s Store) {
	w := watch(t, s)
	if info, err := os.Stat(filepath.Dir(s.File)); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the accounts directory was not made private: %v %v", info, err)
	}
	if err := s.Save(Config{Accounts: []accountsapi.Account{parseOne(t, "imap: {host: h}, smtp: {host: h}")}}); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, w.Changed(), "a tick for the saved file")
	if err := os.Remove(s.File); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, w.Changed(), "a tick for the removed file")
}

func TestWatchConcernsOnlyTheAccountsFile(t *testing.T) {
	s := storeIn(t, t.TempDir())
	path := s.File
	w := watch(t, s)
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

func TestWatchTicksAfterLostEvents(t *testing.T) {
	errs := make(chan error)
	events := make(chan fsd.Event)
	reported := make(chan error, 1)
	w := &Watcher{targets: []string{"/accounts.yaml"}, report: func(err error) { reported <- err }, changed: make(chan struct{}, 1), done: make(chan struct{})}
	go w.run(events, errs, time.Millisecond)
	t.Cleanup(func() {
		close(events)
		<-w.done
	})

	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	waittest.For(t, w.Changed(), "a tick after lost events")
	if len(reported) != 0 {
		t.Errorf("lost events were reported as a failure: %v", <-reported)
	}

	broke := errors.New("watch broke")
	errs <- broke
	if got := waittest.For(t, reported, "the watch error reported"); !errors.Is(got, broke) {
		t.Errorf("reported %v, want %v", got, broke)
	}
}

func TestWatchTicksForTheFormerFileWhileItIsInUse(t *testing.T) {
	s := storeIn(t, t.TempDir())
	write(t, s.Former, full)
	w := watch(t, s)
	write(t, s.Former, "accounts: []\n")
	waittest.For(t, w.Changed(), "a tick for the former file")
	write(t, s.File, "accounts: []\n")
	waittest.For(t, w.Changed(), "a tick for the file in its place")
}

func TestWatchRefusesWhatItCannotWatch(t *testing.T) {
	if _, err := storeIn(t, t.TempDir()).Watch(0, func(error) {}); err == nil {
		t.Error("a watch without a quiet period started")
	}
	file := filepath.Join(t.TempDir(), "file")
	write(t, file, "")
	if _, err := storeIn(t, file).Watch(time.Millisecond, func(error) {}); err == nil {
		t.Error("a watch under a regular file started")
	}
}
