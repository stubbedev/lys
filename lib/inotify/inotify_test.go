package inotify

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func open(t *testing.T) *Watch {
	t.Helper()
	w, err := New()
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

func add(t *testing.T, w *Watch, path string, mask uint32) Descriptor {
	t.Helper()
	wd, err := w.Add(path, mask)
	if err != nil {
		t.Fatal(err)
	}
	return wd
}

type happened struct {
	watch Descriptor
	mask  uint32
	name  string
}

func read(t *testing.T, w *Watch) []happened {
	t.Helper()
	events, err := w.Read()
	if err != nil {
		t.Fatal(err)
	}
	var got []happened
	for e := range events {
		got = append(got, happened{e.Watch, e.Mask, string(e.Name)})
	}
	return got
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAWatchSaysWhatHappenedToWhichEntryOfWhichDirectory(t *testing.T) {
	w := open(t)
	one, two := t.TempDir(), t.TempDir()
	first, second := add(t, w, one, unix.IN_CREATE|unix.IN_ATTRIB), add(t, w, two, unix.IN_DELETE_SELF)
	write(t, filepath.Join(one, "a"))
	write(t, filepath.Join(two, "unwatched"))
	if err := os.Chmod(filepath.Join(one, "a"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(two); err != nil {
		t.Fatal(err)
	}
	got := read(t, w)
	want := []happened{
		{first, unix.IN_CREATE, "a"},
		{first, unix.IN_ATTRIB, "a"},
		{second, unix.IN_DELETE_SELF, ""},
		{second, unix.IN_IGNORED, ""},
	}
	if len(got) != len(want) {
		t.Fatalf("events %+v, want %+v", got, want)
	}
	for i, e := range got {
		if e != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, e, want[i])
		}
	}
}

func TestAPathAddedTwiceIsFollowedForBothMasks(t *testing.T) {
	w := open(t)
	dir := t.TempDir()
	if first, again := add(t, w, dir, unix.IN_CREATE), add(t, w, dir, unix.IN_DELETE); first != again {
		t.Errorf("one directory has the descriptors %d and %d", first, again)
	}
	path := filepath.Join(dir, "a")
	write(t, path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := read(t, w); len(got) != 2 || got[0].mask != unix.IN_CREATE || got[1].mask != unix.IN_DELETE {
		t.Errorf("events %+v, want the create and the delete", got)
	}
}

func TestAPathSetAgainIsFollowedForTheNewMaskAlone(t *testing.T) {
	w := open(t)
	dir := t.TempDir()
	first := add(t, w, dir, unix.IN_CREATE)
	again, err := w.Set(dir, unix.IN_DELETE)
	if err != nil {
		t.Fatal(err)
	}
	if first != again {
		t.Errorf("one directory has the descriptors %d and %d", first, again)
	}
	path := filepath.Join(dir, "a")
	write(t, path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := read(t, w); len(got) != 1 || got[0].mask != unix.IN_DELETE {
		t.Errorf("events %+v, want the delete alone", got)
	}
}

func TestAPathThatIsNotThereIsNotWatched(t *testing.T) {
	if _, err := open(t).Add(filepath.Join(t.TempDir(), "none"), unix.IN_CREATE); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("watching a missing path = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestClosingAWatchEndsAReadWaitingOnIt(t *testing.T) {
	w := open(t)
	add(t, w, t.TempDir(), unix.IN_CREATE)
	ended := make(chan error, 1)
	go func() {
		_, err := w.Read()
		ended <- err
	}()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, ended, "the read to end"); !errors.Is(err, os.ErrClosed) {
		t.Errorf("a read of a closed watch = %v, want %v", err, os.ErrClosed)
	}
	if _, err := w.Add(t.TempDir(), unix.IN_CREATE); err == nil {
		t.Error("a closed watch took another path")
	}
}

func TestTheQueueOverflowingIsAnEventOfNoWatch(t *testing.T) {
	record := make([]byte, unix.SizeofInotifyEvent)
	for i := range 4 {
		record[i] = 0xff
	}
	record[5] = unix.IN_Q_OVERFLOW >> 8
	for e := range Parse(record) {
		if e.Watch != NoDescriptor || !e.Lost() {
			t.Errorf("event %+v, want one that says events were lost", e)
		}
	}
}
