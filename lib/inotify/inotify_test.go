package inotify

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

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

func drain(t *testing.T, w *Watch) []string {
	t.Helper()
	var names []string
	if err := w.Drain(func(e Event) { names = append(names, string(e.Name)) }); err != nil {
		t.Fatal(err)
	}
	return names
}

func TestWhatHappensUntilADrainIsOneBatch(t *testing.T) {
	w := open(t)
	dir := t.TempDir()
	add(t, w, dir, unix.IN_CREATE)
	if got := drain(t, w); len(got) != 0 {
		t.Errorf("nothing happened, and %q was drained", got)
	}
	waited := make(chan error, 1)
	go func() { waited <- w.Wait() }()
	write(t, filepath.Join(dir, "first"))
	if err := waittest.For(t, waited, "the first event"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "second"))
	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := drain(t, w); !slices.Equal(got, []string{"first", "second"}) {
		t.Errorf("drained %q, want both in order", got)
	}
	if got := drain(t, w); len(got) != 0 {
		t.Errorf("%q was drained twice", got)
	}
}

func TestADrainTakesMoreThanItsBufferHolds(t *testing.T) {
	w := open(t)
	dir := t.TempDir()
	add(t, w, dir, unix.IN_CREATE)
	const files = 200
	var want []string
	for i := range files {
		want = append(want, fmt.Sprintf("%0*d", unix.NAME_MAX, i))
		write(t, filepath.Join(dir, want[i]))
	}
	if got := drain(t, w); !slices.Equal(got, want) {
		t.Errorf("drained %d events, want the %d in order", len(got), files)
	}
}

func TestClosingAWatchEndsAWaitAndADrain(t *testing.T) {
	w := open(t)
	add(t, w, t.TempDir(), unix.IN_CREATE)
	ended := make(chan error, 1)
	go func() { ended <- w.Wait() }()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, ended, "the wait to end"); !errors.Is(err, os.ErrClosed) {
		t.Errorf("a wait on a closed watch = %v, want %v", err, os.ErrClosed)
	}
	if err := w.Drain(func(e Event) { t.Errorf("a closed watch handed out %+v", e) }); !errors.Is(err, os.ErrClosed) {
		t.Errorf("a drain of a closed watch = %v, want %v", err, os.ErrClosed)
	}
}

func TestAReadEndsAtItsDeadline(t *testing.T) {
	w := open(t)
	dir := t.TempDir()
	add(t, w, dir, unix.IN_CREATE)
	if err := w.SetReadDeadline(time.Now().Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Read(); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a read past its deadline = %v, want %v", err, os.ErrDeadlineExceeded)
	}
	if err := w.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "a"))
	if got := read(t, w); len(got) != 1 || got[0].name != "a" {
		t.Errorf("without a deadline again: %+v, want the create", got)
	}
}

func TestWaitingAndDrainingAllocateNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	w := open(t)
	path := filepath.Join(t.TempDir(), "a")
	write(t, path)
	add(t, w, path, unix.IN_ATTRIB)
	events := 0
	count := func(Event) { events++ }
	change := func() {
		if err := unix.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const runs = 100
	perChange := testing.AllocsPerRun(runs, func() {
		change()
		_ = w.Drain(count)
	})
	events = 0
	allocs := testing.AllocsPerRun(runs, func() {
		change()
		if err := w.Wait(); err != nil {
			t.Fatal(err)
		}
		if err := w.Drain(count); err != nil {
			t.Fatal(err)
		}
	})
	alone := testing.AllocsPerRun(runs, change)
	if allocs > alone || perChange > alone {
		t.Errorf("a wait and a drain allocate %v times, a drain %v, want none", allocs-alone, perChange-alone)
	}
	if events != runs+1 {
		t.Errorf("%d events, want %d", events, runs+1)
	}
}

func TestTheQueueOverflowingIsAnEventOfNoWatch(t *testing.T) {
	record := make([]byte, unix.SizeofInotifyEvent)
	for i := range 4 {
		record[i] = 0xff
	}
	record[5] = unix.IN_Q_OVERFLOW >> 8
	for e := range parse(record) {
		if e.Watch != NoDescriptor || !e.Lost() {
			t.Errorf("event %+v, want one that says events were lost", e)
		}
	}
}
