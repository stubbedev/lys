package main

import (
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/sleepcheck"
)

func TestTheKernelReadsTimeSuspended(t *testing.T) {
	suspended, err := kernelSuspended()
	if err != nil || suspended < 0 {
		t.Errorf("kernelSuspended = %s, %v; want the time the kernel spent suspended since boot", suspended, err)
	}
}

func TestTheHookKeepsTheSnapshotWhereTheDaemonTakesIt(t *testing.T) {
	paths := config.Paths{SysDir: t.TempDir(), SupplyDir: t.TempDir(), StateDir: t.TempDir()}
	at := time.Date(2026, 11, 29, 16, 28, 47, 0, time.UTC)
	if err := run([]string{"pre", "suspend-then-hibernate"}, "suspend", paths, sleepcheck.Moment{At: at, Suspended: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths.HibernatingPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the suspend phase kept a snapshot: %v", err)
	}
	if err := run([]string{"pre", "suspend-then-hibernate"}, "hibernate", paths, sleepcheck.Moment{At: at, Suspended: time.Minute}); err != nil {
		t.Fatal(err)
	}
	again := at.Add(time.Minute)
	if err := run([]string{"post", "suspend-then-hibernate"}, "hibernate", paths, sleepcheck.Moment{At: again, Suspended: time.Minute + time.Second}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"pre", "suspend-then-hibernate"}, "suspend-after-failed-hibernate", paths, sleepcheck.Moment{At: again, Suspended: time.Minute + time.Second}); err != nil {
		t.Fatal(err)
	}
	got, err := sleepcheck.TakeHibernation(paths.HibernatingPath())
	if err != nil || got == nil || !got.Hibernating.At.Equal(at) || got.Held != time.Second || got.Resuspended == nil || !got.Resuspended.At.Equal(again) {
		t.Errorf("the daemon takes %+v, %v; want the snapshots from %s and %s, a second held", got, err, at, again)
	}
	if err := run([]string{"pre"}, "hibernate", paths, sleepcheck.Moment{At: at, Suspended: time.Minute}); err == nil {
		t.Error("a call without the sleep operation succeeded")
	}
}
