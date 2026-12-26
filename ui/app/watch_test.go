package app

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/waittest"
)

// loopApp is a testApp with a fake loop goroutine pumping each wake,
// as the parked loop would; stop ends it the way Run's exit does.
func loopApp(t *testing.T) *Application {
	t.Helper()
	kick := make(chan struct{}, 64)
	a := testApp(kick)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-kick:
				a.pump(time.Now())
			case <-done:
				return
			}
		}
	}()
	t.Cleanup(func() {
		a.queues.shutdown()
		a.watchers.shutdown()
		a.endLoop()
		close(done)
	})
	return a
}

// quiet asserts cond stays false for a while.
func quiet(t *testing.T, what string, cond func() bool) {
	t.Helper()
	time.Sleep(QuietWindow)
	if cond() {
		t.Fatal(what)
	}
}

func TestWatchFilesCoalescesAndRecurses(t *testing.T) {
	a := loopApp(t)
	dir := t.TempDir()
	var flat, deep atomic.Int32
	stopFlat, err := a.WatchFiles([]string{dir, filepath.Join(dir, "missing")}, func() { flat.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	defer stopFlat()
	stopDeep, err := a.WatchTrees([]string{dir}, func() { deep.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	defer stopDeep()

	if err := os.WriteFile(filepath.Join(dir, "a.scss"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return flat.Load() >= 1 && deep.Load() >= 1 }, "a top-level change")
	time.Sleep(QuietWindow)
	flatBefore := flat.Load()

	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return flat.Load() > flatBefore }, "the new directory")
	time.Sleep(QuietWindow)
	flatBefore, deepBefore := flat.Load(), deep.Load()
	if err := os.WriteFile(filepath.Join(sub, "b.scss"), []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return deep.Load() > deepBefore }, "a change in a directory created later")
	quiet(t, "a flat watch saw a nested change", func() bool { return flat.Load() != flatBefore })
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// What changes until the loop runs is one call, and what changes after the
// watch stopped is none.
func TestWatchFilesCallsOncePerTurnOfTheLoop(t *testing.T) {
	a := testApp(nil)
	t.Cleanup(func() { a.queues.shutdown(); a.watchers.shutdown(); a.endLoop() })
	dir := t.TempDir()
	calls := 0
	stop, err := a.WatchFiles([]string{dir}, func() { calls++ })
	if err != nil {
		t.Fatal(err)
	}
	queued := func(what string) {
		t.Helper()
		waittest.Until(t, func() bool { return a.queues.pending() == 1 }, what)
	}
	touch(t, filepath.Join(dir, "a"))
	queued("the first change")
	for _, name := range []string{"b", "c", "d"} {
		touch(t, filepath.Join(dir, name))
	}
	a.pump(time.Now())
	if calls != 1 {
		t.Errorf("%d calls for the changes of one turn, want 1", calls)
	}
	quiet(t, "changes that were drained queued another call", func() bool { return a.queues.pending() != 0 })
	if err := os.Chmod(filepath.Join(dir, "a"), 0o700); err != nil {
		t.Fatal(err)
	}
	queued("a change of the metadata")
	stop()
	stop()
	a.pump(time.Now())
	if calls != 1 {
		t.Error("a call queued before the stop ran after it")
	}
}

func openFiles(t *testing.T) map[string]int {
	t.Helper()
	const own = kernfs.SelfDescriptors
	fds, err := os.ReadDir(own)
	if err != nil {
		t.Fatal(err)
	}
	open := map[string]int{}
	for _, fd := range fds {
		if to, err := os.Readlink(filepath.Join(own, fd.Name())); err == nil {
			open[to]++
		}
	}
	return open
}

func TestAFileWatchHoldsOneDescriptorUntilItEnds(t *testing.T) {
	const events, wakes = "anon_inode:inotify", "anon_inode:[eventfd]"
	dir := t.TempDir()
	for name, end := range map[string]func(a *Application, stop func()){
		"stopped":        func(_ *Application, stop func()) { stop() },
		"the loop ended": func(a *Application, _ func()) { a.queues.shutdown(); a.watchers.shutdown(); a.endLoop() },
	} {
		a := loopApp(t)
		before := openFiles(t)
		stop, err := a.WatchTrees([]string{dir}, func() {})
		if err != nil {
			t.Fatal(err)
		}
		if now := openFiles(t); now[events] != before[events]+1 || now[wakes] != before[wakes] {
			t.Errorf("a watch opened %d inotify descriptors and %d eventfds, want one and none", now[events]-before[events], now[wakes]-before[wakes])
		}
		end(a, stop)
		waittest.Until(t, func() bool { return openFiles(t)[events] == before[events] }, name+": the descriptor to close")
	}
}

func TestWatchFilesAfterTheLoopIsRefused(t *testing.T) {
	a := loopApp(t)
	a.queues.shutdown()
	a.watchers.shutdown()
	a.endLoop()
	if _, err := a.WatchFiles([]string{t.TempDir()}, func() {}); !errors.Is(err, ErrLoopEnded) {
		t.Errorf("a watch after the loop = %v, want ErrLoopEnded", err)
	}
}

func TestAWatchReachesAsDeepAsItWasAsked(t *testing.T) {
	const deep, file, missing, fresh = "a/b", "file", "missing", "new"
	for _, tc := range []struct {
		name  string
		depth watchDepth
		watch string
		touch string
		seen  bool
	}{
		{"an entry of a directory", watchEntries, "", fresh, true},
		{"a nested entry beyond the entries", watchEntries, "", deep + "/" + fresh, false},
		{"a watched file", watchEntries, file, file, true},
		{"a neighbour of a watched file", watchEntries, file, fresh, false},
		{"a path that did not exist", watchEntries, missing, missing, false},
		{"a nested entry of a tree", watchTree, "", deep + "/" + fresh, true},
		{"a tree that did not exist yet", watchTree, missing, missing, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, deep), 0o700); err != nil {
				t.Fatal(err)
			}
			touch(t, filepath.Join(dir, file))
			w, err := newFileWatch([]string{filepath.Join(dir, tc.watch)}, tc.depth)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = w.events.Close() })
			touch(t, filepath.Join(dir, tc.touch))
			if got := w.drain(); got != tc.seen {
				t.Errorf("a change at %s seen = %t, want %t", tc.touch, got, tc.seen)
			}
		})
	}
}

func TestAWatchOfAnUnreadableDirectoryFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root looks up paths in any directory")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if _, err := newFileWatch([]string{filepath.Join(dir, "x")}, watchEntries); err == nil {
		t.Error("a path that cannot be looked up is watched")
	}
}

// Events dropped may have been anything: a change. Any other error is none,
// and is logged.
func TestLostEventsAreAChange(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	for err, want := range map[error]bool{
		fsd.ErrOverflow:                            true,
		&fsd.DroppedErrorsError{Count: 2}:          false,
		errors.Join(errors.New("x"), os.ErrClosed): false,
	} {
		logged.Reset()
		if got := lost(err); got != want {
			t.Errorf("lost(%v) = %t, want %t", err, got, want)
		}
		if said := strings.Contains(logged.String(), err.Error()); said == want {
			t.Errorf("lost(%v) logged %q", err, logged.String())
		}
	}
}
