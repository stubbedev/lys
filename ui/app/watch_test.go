package app

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/inotify"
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

func TestWatchFDRunsOnTheLoopOncePerReadiness(t *testing.T) {
	a := loopApp(t)
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fds[0]); _ = unix.Close(fds[1]) }()
	var calls atomic.Int32
	stop, err := a.WatchFD(fds[0], unix.POLLIN, func(revents int16) {
		if revents&unix.POLLIN == 0 {
			t.Errorf("revents = %#x, want POLLIN", revents)
		}
		buf := make([]byte, 64)
		_, _ = unix.Read(fds[0], buf)
		calls.Add(1)
	})
	if err != nil {
		t.Fatal(err)
	}
	quiet(t, "an idle fd called back", func() bool { return calls.Load() != 0 })
	_, _ = unix.Write(fds[1], []byte("x"))
	waittest.Until(t, func() bool { return calls.Load() == 1 }, "the first readiness")
	quiet(t, "a drained fd called back again", func() bool { return calls.Load() != 1 })
	_, _ = unix.Write(fds[1], []byte("y"))
	waittest.Until(t, func() bool { return calls.Load() == 2 }, "the second readiness")

	stop()
	stop() // twice is harmless
	_, _ = unix.Write(fds[1], []byte("z"))
	quiet(t, "a stopped watch called back", func() bool { return calls.Load() != 2 })
}

func TestWatchFDEndsWithTheLoop(t *testing.T) {
	a := loopApp(t)
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fds[0]); _ = unix.Close(fds[1]) }()
	var calls atomic.Int32
	if _, err := a.WatchFD(fds[0], unix.POLLIN, func(int16) { calls.Add(1) }); err != nil {
		t.Fatal(err)
	}
	a.queues.shutdown()
	a.watchers.shutdown()
	a.endLoop()
	_, _ = unix.Write(fds[1], []byte("x"))
	quiet(t, "a watch outlived its loop", func() bool { return calls.Load() != 0 })
	if _, err := a.WatchFD(fds[0], unix.POLLIN, func(int16) {}); !errors.Is(err, ErrLoopEnded) {
		t.Errorf("a watch after the loop = %v, want ErrLoopEnded", err)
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

// A readiness already queued for the loop when the watch stops is
// dropped: after stop, fn never runs.
func TestWatchFDStopDropsAQueuedCallback(t *testing.T) {
	a := testApp(nil)
	t.Cleanup(func() { a.queues.shutdown(); a.watchers.shutdown(); a.endLoop() })
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fds[0]); _ = unix.Close(fds[1]) }()
	var calls atomic.Int32
	stop, err := a.WatchFD(fds[0], unix.POLLIN, func(int16) { calls.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	_, _ = unix.Write(fds[1], []byte("x"))
	waittest.Until(t, func() bool { return a.queues.pending() == 1 }, "the queued callback")
	stop()
	a.pump(time.Now())
	if calls.Load() != 0 {
		t.Error("a callback queued before stop ran after it")
	}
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
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(dir, "a", "file"))
	for depth, want := range map[watchDepth]int{watchEntries: 1, watchTree: 3} {
		w, err := newFileWatch([]string{dir, filepath.Join(dir, "missing")}, depth)
		if err != nil {
			t.Fatal(err)
		}
		if len(w.dirs) != want {
			t.Errorf("depth %d watches %d paths, want %d", depth, len(w.dirs), want)
		}
		if err := w.events.Close(); err != nil {
			t.Error(err)
		}
	}
}

// Events the kernel dropped may have been anything: a change, and a
// directory made meanwhile.
func TestLostEventsAreAChangeAndWatchTheTreeAgain(t *testing.T) {
	dir := t.TempDir()
	w, err := newFileWatch([]string{dir}, watchTree)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.events.Close() })
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := w.events.Drain(func(inotify.Event) {}); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(sub, "unseen"))
	if w.drain() {
		t.Fatal("a directory whose creation was dropped is watched")
	}
	w.event(inotify.Event{Watch: inotify.NoDescriptor, Mask: unix.IN_Q_OVERFLOW})
	if !w.changed {
		t.Error("lost events are no change")
	}
	touch(t, filepath.Join(sub, "seen"))
	if !w.drain() {
		t.Error("the tree was not watched again after events were lost")
	}
}
