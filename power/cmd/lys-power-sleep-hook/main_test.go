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

func TestTheHookKeepsTheSnapshotWhereTheDaemonTakesIt(t *testing.T) {
	paths := config.Paths{SysDir: t.TempDir(), SupplyDir: t.TempDir(), StateDir: t.TempDir()}
	at := time.Date(2026, 11, 29, 16, 28, 47, 0, time.UTC)
	if err := run([]string{"pre", "suspend-then-hibernate"}, "suspend", paths, at); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths.HibernatingPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the suspend phase kept a snapshot: %v", err)
	}
	if err := run([]string{"pre", "suspend-then-hibernate"}, "hibernate", paths, at); err != nil {
		t.Fatal(err)
	}
	got, err := sleepcheck.TakeHibernating(paths.HibernatingPath())
	if err != nil || got == nil || !got.At.Equal(at) {
		t.Errorf("the daemon takes %+v, %v; want the snapshot from %s", got, err, at)
	}
	if err := run([]string{"pre"}, "hibernate", paths, at); err == nil {
		t.Error("a call without the sleep operation succeeded")
	}
}
