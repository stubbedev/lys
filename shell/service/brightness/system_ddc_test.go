package brightness

import (
	"context"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/lib/waittest"
)

func ddcLevel(t *testing.T, sys *System, name string) (Device, bool) {
	t.Helper()
	devices, err := sys.Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devices {
		if d.Name == name {
			return d, true
		}
	}
	return Device{}, false
}

func TestQueuedDDCLevelShowsAndTicksBeforeTheWriteLands(t *testing.T) {
	class := backlighttest.Fake(t, nil)
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 40, max: 100, hold: make(chan struct{})}
	fake.plugOn(t, 2, monitor, "card1-DP-2")
	sys := newTestSystem(t, class, fake, true)
	waittest.Until(t, func() bool { return len(ddcNames(t, sys)) == 1 }, "the initial DDC scan")
	ticks, stop, err := sys.Subscribe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	if err := sys.Set(context.Background(), "ddci2c-2", 70); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, ticks, "a tick for a queued DDC write")
	if err := sys.Set(context.Background(), "ddci2c-2", 80); err != nil {
		t.Fatal(err)
	}
	if d, _ := ddcLevel(t, sys, "ddci2c-2"); d.Brightness != 80 || d.Connector != "DP-2" {
		t.Errorf("while the write is held: %+v, want the queued 80 on DP-2", d)
	}
	if len(monitor.written()) != 0 {
		t.Fatalf("the held write landed: %v", monitor.written())
	}

	close(monitor.hold)
	waittest.Until(t, func() bool {
		w := monitor.written()
		return len(w) > 0 && w[len(w)-1] == 80
	}, "the queued write")
	waittest.Until(t, func() bool {
		sys.mu.Lock()
		defer sys.mu.Unlock()
		_, running := sys.requested["ddci2c-2"]
		return !running
	}, "the writer to settle")
	if d, _ := ddcLevel(t, sys, "ddci2c-2"); d.Brightness != 80 {
		t.Errorf("after the write: %d, want 80", d.Brightness)
	}
}

func TestFailedDDCWriteFallsBackToTheMonitorsLevel(t *testing.T) {
	class := backlighttest.Fake(t, nil)
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 40, max: 100, failWrites: 1 << 20}
	fake.plug(t, 2, monitor)
	sys := newTestSystem(t, class, fake, true)
	sys.rewriteWindow = 0
	waittest.Until(t, func() bool { return len(ddcNames(t, sys)) == 1 }, "the initial DDC scan")
	if err := sys.Set(context.Background(), "ddci2c-2", 90); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		d, _ := ddcLevel(t, sys, "ddci2c-2")
		return d.Brightness == 40
	}, "the failed write to settle")
	if d, _ := ddcLevel(t, sys, "ddci2c-2"); d.Connector != "" {
		t.Errorf("an unwired bus lights %q", d.Connector)
	}
}

func writerSettled(sys *System, name string) bool {
	sys.mu.Lock()
	defer sys.mu.Unlock()
	_, running := sys.requested[name]
	return !running
}

func TestADDCLevelAWakingMonitorDropsIsWrittenAgainUntilItApplies(t *testing.T) {
	class := backlighttest.Fake(t, nil)
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 24, max: 100}
	fake.plug(t, 2, monitor)
	sys := newTestSystem(t, class, fake, true)
	waittest.Until(t, func() bool { return len(ddcNames(t, sys)) == 1 }, "the initial DDC scan")
	monitor.mu.Lock()
	monitor.asleep = true
	monitor.mu.Unlock()

	if err := sys.Set(context.Background(), "ddci2c-2", 80); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return len(monitor.written()) >= 3 }, "the dropped write to be written again")
	if writerSettled(sys, "ddci2c-2") {
		t.Fatal("the writer settled on a level the monitor never applied")
	}
	monitor.wake()
	waittest.Until(t, func() bool { return writerSettled(sys, "ddci2c-2") }, "the writer to settle")
	if got := monitor.level(); got != 80 {
		t.Errorf("monitor level = %d, want the restored 80", got)
	}
	if d, _ := ddcLevel(t, sys, "ddci2c-2"); d.Brightness != 80 {
		t.Errorf("reported level = %d, want 80", d.Brightness)
	}
}

func TestADDCLevelTheMonitorNeverAppliesIsGivenUpOnAtItsReadLevel(t *testing.T) {
	class := backlighttest.Fake(t, nil)
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 24, max: 100, asleep: true}
	fake.plug(t, 2, monitor)
	sys := newTestSystem(t, class, fake, true)
	sys.rewriteWindow = 20 * time.Millisecond
	waittest.Until(t, func() bool { return len(ddcNames(t, sys)) == 1 }, "the initial DDC scan")

	if err := sys.Set(context.Background(), "ddci2c-2", 80); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return writerSettled(sys, "ddci2c-2") }, "the writer to give up")
	if d, _ := ddcLevel(t, sys, "ddci2c-2"); d.Brightness != 24 {
		t.Errorf("reported level = %d, want the 24 the monitor reads", d.Brightness)
	}
	writes := len(monitor.written())
	time.Sleep(quietWindow)
	if more := len(monitor.written()) - writes; more != 0 {
		t.Errorf("%d writes after the writer gave up", more)
	}
}

func TestANewerDDCLevelReplacesOneStillBeingWrittenAgain(t *testing.T) {
	class := backlighttest.Fake(t, nil)
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 24, max: 100, asleep: true}
	fake.plug(t, 2, monitor)
	sys := newTestSystem(t, class, fake, true)
	waittest.Until(t, func() bool { return len(ddcNames(t, sys)) == 1 }, "the initial DDC scan")

	if err := sys.Set(context.Background(), "ddci2c-2", 80); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return len(monitor.written()) >= 2 }, "the dropped write to be written again")
	if err := sys.Set(context.Background(), "ddci2c-2", 50); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { w := monitor.written(); return w[len(w)-1] == 50 }, "the newer level")
	since := len(monitor.written())
	waittest.Until(t, func() bool { return len(monitor.written()) >= since+3 }, "the newer level to be written again")
	for _, v := range monitor.written()[since:] {
		if v != 50 {
			t.Fatalf("writes after the newer level = %v, want only 50", monitor.written()[since:])
		}
	}
	monitor.wake()
	waittest.Until(t, func() bool { return writerSettled(sys, "ddci2c-2") }, "the writer to settle")
	if got := monitor.level(); got != 50 {
		t.Errorf("monitor level = %d, want the newer 50", got)
	}
}
