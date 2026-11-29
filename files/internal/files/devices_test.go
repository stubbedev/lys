package files

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

// Until the window's first frame reached the screen the devices list
// empty without reading sysfs, and Watch reports nothing; once it did,
// Watch reports a change, so the Locations list reads them.
func TestDevicesWaitForTheFirstFrame(t *testing.T) {
	shown := make(chan struct{})
	d := usbDevices{shown: shown}
	found, err := d.List(context.Background())
	if err != nil || len(found) != 0 {
		t.Fatalf("before the first frame the devices listed %v, %v; want none and no error", found, err)
	}
	var changes atomic.Int32
	stop := d.Watch(func() { changes.Add(1) })
	defer stop()
	if n := changes.Load(); n != 0 {
		t.Fatalf("Watch reported %d changes before the first frame", n)
	}
	close(shown)
	waittest.Until(t, func() bool { return changes.Load() >= 1 }, "the change the first frame reports")
}

// A Watch stopped before the first frame reports nothing.
func TestDevicesStoppedBeforeTheFirstFrameReportNothing(t *testing.T) {
	shown := make(chan struct{})
	var changes atomic.Int32
	stop := usbDevices{shown: shown}.Watch(func() { changes.Add(1) })
	stop()
	close(shown)
	if n := changes.Load(); n != 0 {
		t.Errorf("a stopped Watch reported %d changes", n)
	}
}
