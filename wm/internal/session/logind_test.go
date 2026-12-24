package session

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/udevmonitor"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/loop"
)

const own logind.SessionID = "1"

var null = Device{Major: 1, Minor: 3}

type events struct {
	mu  sync.Mutex
	log []string
}

func (e *events) add(s string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.log = append(e.log, s)
	return nil
}

func (e *events) seen() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.log)
}

func (e *events) DevicePaused(d Device) error { return e.add("paused") }

func (e *events) DeviceResumed(d Device, fd int) error {
	if fd < 0 {
		return errors.New("resumed without an fd")
	}
	return errors.Join(unix.Close(fd), e.add("resumed"))
}

func (e *events) PrepareForSleep(sleeping bool) error {
	if sleeping {
		return e.add("sleep")
	}
	return e.add("wake")
}

func (e *events) ActiveChanged(active bool) error {
	if active {
		return e.add("active")
	}
	return e.add("inactive")
}

func openLogind(t *testing.T, env map[string]string) (*logindtest.Logind, *loop.Loop, *Logind, *events) {
	t.Helper()
	fake := logindtest.Start(t, logindtest.Config{Own: own})
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	ev := &events{}
	lg, err := Open(l, fake.Bus.Address, func(k string) string { return env[k] }, ev)
	if err != nil {
		t.Fatal(err)
	}
	return fake, l, lg, ev
}

func run(t *testing.T, l *loop.Loop) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- l.Run() }()
	t.Cleanup(func() {
		if err := l.Post(func() error {
			l.Stop()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}

func TestLogindSession(t *testing.T) {
	fake, l, lg, ev := openLogind(t, map[string]string{logind.SessionIDEnv: string(own)})
	run(t, l)
	if !lg.Active() || lg.Seat() != string(logindtest.Seat) {
		t.Fatalf("active %v on seat %q", lg.Active(), lg.Seat())
	}
	taken, err := lg.TakeDevice(os.DevNull)
	if err != nil || taken.FD < 0 || taken.Device != null || taken.Inactive {
		t.Fatalf("TakeDevice in an active session: %+v %v", taken, err)
	}
	if err := errors.Join(unix.Close(taken.FD), lg.ReleaseDevice(taken.Device)); err != nil {
		t.Fatal(err)
	}
	fake.SetActive(t, own, false)
	paused, err := lg.TakeDevice(os.DevNull)
	if err != nil || !paused.Inactive {
		t.Fatalf("TakeDevice in an inactive session: %+v %v, want it marked inactive", paused, err)
	}
	fake.SetActive(t, own, true)
	if err := errors.Join(unix.Close(paused.FD), lg.ReleaseDevice(paused.Device), lg.SwitchTo(2)); err != nil {
		t.Fatal(err)
	}
	inhibitor, err := lg.InhibitLidSwitch()
	if err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return fake.Inhibitors.Load() == 1 }, "the inhibitor held")
	if err := inhibitor.Close(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return fake.Inhibitors.Load() == 0 }, "the inhibitor released")
	if err := lg.SwitchTo(0); err == nil {
		t.Fatal("a refused VT switch succeeded")
	}
	if _, err := lg.TakeDevice("/"); err == nil {
		t.Fatal("a directory was taken as a device")
	}
	forger := fake.Bus.Conn(t)
	path := logind.SessionPath(own)
	if err := errors.Join(
		forger.Emit(path, logind.SessionInterface+".PauseDevice", uint32(1), uint32(3), "pause"),
		forger.Emit(path, dbusx.PropertiesChanged.Name(), logind.SessionInterface, map[string]dbus.Variant{"Active": dbus.MakeVariant(false)}, []string{}),
		forger.Emit(logind.ManagerPath, logind.ManagerInterface+".PrepareForSleep", true),
	); err != nil {
		t.Fatal(err)
	}
	fake.PauseDevice(t, own, null, logind.PausePause)
	fake.PauseDevice(t, own, null, logind.PauseGone)
	fake.ResumeDevice(t, own, null)
	fake.SetActive(t, own, false)
	fake.PrepareForSleep(t, true)
	fake.PrepareForSleep(t, false)
	waittest.Until(t, func() bool { return len(ev.seen()) == 8 }, "the signals")
	if got := ev.seen(); !slices.Equal(got, []string{"inactive", "active", "paused", "paused", "resumed", "inactive", "sleep", "wake"}) {
		t.Fatalf("events %v", got)
	}
	waittest.Until(t, func() bool { return len(fake.CallsTo("Session.PauseDeviceComplete")) == 1 }, "the pause acknowledged")
	if err := lg.Close(); err != nil {
		t.Fatal(err)
	}
	want := []string{"Manager.GetSession", "Session.TakeControl", "Session.TakeDevice", "Session.ReleaseDevice", "Session.TakeDevice", "Session.ReleaseDevice", "Seat.SwitchTo", "Manager.Inhibit", "Seat.SwitchTo", "Session.PauseDeviceComplete", "Session.ReleaseControl"}
	if got := fake.Methods(); !slices.Equal(got, want) {
		t.Fatalf("logind saw %v, want %v", got, want)
	}
	if got := fake.CallsTo("Manager.GetSession")[0].Args; !slices.Equal(got, []any{string(own)}) {
		t.Errorf("GetSession%v, want XDG_SESSION_ID", got)
	}
	if got := fake.CallsTo("Manager.Inhibit")[0].Args; got[0] != "handle-lid-switch" || got[3] != "block" {
		t.Errorf("Inhibit%v, want a handle-lid-switch block", got)
	}
}

func TestWithoutXDGSessionIDTheSessionIsThisProcesss(t *testing.T) {
	fake, _, lg, _ := openLogind(t, nil)
	if err := lg.Close(); err != nil {
		t.Fatal(err)
	}
	calls := fake.CallsTo("Manager.GetSessionByPID")
	if len(calls) != 1 || !slices.Equal(calls[0].Args, []any{uint32(os.Getpid())}) {
		t.Fatalf("GetSessionByPID calls %v, want one for pid %d", calls, os.Getpid())
	}
	if got := fake.CallsTo("Manager.GetSession"); len(got) != 0 {
		t.Errorf("GetSession calls %v without XDG_SESSION_ID", got)
	}
}

var acUnplug = [][]byte{
	udevmonitor.Frame("ACTION=change", "SUBSYSTEM=power_supply", "DEVPATH=/devices/LNXSYSTM:00/ACPI0003:00/power_supply/AC", "POWER_SUPPLY_ONLINE=0"),
	udevmonitor.Frame("ACTION=change", "SUBSYSTEM=power_supply", "DEVPATH=/devices/LNXSYSTM:00/PNP0C0A:00/power_supply/BAT0", "POWER_SUPPLY_STATUS=Discharging"),
}

func suspendOnPowerChanges(t *testing.T) (*logindtest.Logind, *events, func(msgs ...[]byte)) {
	t.Helper()
	f, l, lg, ev := openLogind(t, map[string]string{logind.SessionIDEnv: string(own)})
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(fds[1]) })
	m, err := watch(l, fds[0], &Monitor{filter: UdevFilter{Seat: uaccess.DefaultSeat, Subsystems: []Subsystem{PowerSupply}}, sysRoot: kernfs.Sys, trusted: trustSelf, handle: func(UdevEvent) error {
		if err := lg.Sleep(logind.Suspend); err != nil {
			return ev.add(err.Error())
		}
		return ev.add("power")
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	})
	run(t, l)
	t.Cleanup(func() {
		if err := lg.Close(); err != nil {
			t.Error(err)
		}
	})
	return f, ev, func(msgs ...[]byte) { sendUevents(t, fds[1], msgs...) }
}

func suspends(f *logindtest.Logind) int {
	n := 0
	for _, c := range f.CallsTo("Manager.Suspend") {
		if slices.Equal(c.Args, []any{false}) {
			n++
		}
	}
	return n
}

func tally(log []string) map[string]int {
	n := map[string]int{}
	for _, s := range log {
		n[s]++
	}
	return n
}

func expectLog(t *testing.T, ev *events, want map[string]int) {
	t.Helper()
	total := 0
	for _, n := range want {
		total += n
	}
	waittest.Until(t, func() bool { return len(ev.seen()) >= total }, fmt.Sprintf("%d events", total))
	if got := tally(ev.seen()); !maps.Equal(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
}

func TestAnUnplugSuspendsOnceUntilTheSleepEnds(t *testing.T) {
	f, ev, send := suspendOnPowerChanges(t)

	send(acUnplug...)
	expectLog(t, ev, map[string]int{"power": 2, "sleep": 1})
	if n := suspends(f); n != 1 {
		t.Fatalf("the AC and battery uevents of one unplug called Suspend %d times, want 1", n)
	}

	f.PrepareForSleep(t, false)
	expectLog(t, ev, map[string]int{"power": 2, "sleep": 1, "wake": 1})
	send(acUnplug...)
	expectLog(t, ev, map[string]int{"power": 4, "sleep": 2, "wake": 1})
	if n := suspends(f); n != 2 {
		t.Fatalf("an unplug after waking called Suspend %d times in all, want 2", n)
	}
}

func TestARefusedSuspendLeavesNoSleepPending(t *testing.T) {
	f, ev, send := suspendOnPowerChanges(t)
	f.Refuse("Manager.Suspend", dbus.NewError(logind.ErrOperationInProgress, []any{"There's already a shutdown or sleep operation in progress"}))
	send(acUnplug[0])
	waittest.Until(t, func() bool { return len(ev.seen()) == 1 }, "the refusal")
	if got := ev.seen()[0]; !strings.Contains(got, logind.ErrOperationInProgress) {
		t.Fatalf("a refused Suspend reported %q, want logind's %s", got, logind.ErrOperationInProgress)
	}

	f.Refuse("Manager.Suspend", nil)
	send(acUnplug[0])
	waittest.Until(t, func() bool { return len(ev.seen()) == 3 }, "the suspend after the refusal")
	if got := tally(ev.seen()[1:]); !maps.Equal(got, map[string]int{"power": 1, "sleep": 1}) {
		t.Fatalf("after a refusal: events %v", got)
	}
	if n := suspends(f); n != 2 {
		t.Fatalf("logind saw %d Suspend calls, want 2", n)
	}
}

var sleepMethods = map[string]string{
	"suspend":                "Manager.Suspend",
	"hibernate":              "Manager.Hibernate",
	"hybrid-sleep":           "Manager.HybridSleep",
	"suspend-then-hibernate": "Manager.SuspendThenHibernate",
}

func TestEachLidActionSleepsThroughItsLogindMethod(t *testing.T) {
	for name, method := range sleepMethods {
		t.Run(name, func(t *testing.T) {
			action, ok := lidActionNamed(t, name).Sleep(logind.HybridSleep)
			if !ok || action.String() != name {
				t.Fatalf("lid action %q sleeps through nothing", name)
			}
			fake, _, lg, _ := openLogind(t, map[string]string{logind.SessionIDEnv: string(own)})
			t.Cleanup(func() {
				if err := lg.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := lg.Sleep(action); err != nil {
				t.Fatal(err)
			}
			for _, m := range sleepMethods {
				want := 0
				if m == method {
					want = 1
				}
				if calls := fake.CallsTo(m); len(calls) != want || (want == 1 && !slices.Equal(calls[0].Args, []any{false})) {
					t.Errorf("lid action %q: %s calls %v, want %d, never interactive", name, m, calls, want)
				}
			}
		})
	}
}

func TestTheIgnoreLidActionSleepsThroughNothingAndTheDefaultFollowsTheDesktop(t *testing.T) {
	if action, ok := lidActionNamed(t, "ignore").Sleep(logind.Suspend); ok {
		t.Errorf("ignore sleeps through %s", action)
	}
	if DefaultLidAction != lidActionNamed(t, "desktop") {
		t.Errorf("the default lid action is %s, want desktop", DefaultLidAction)
	}
	for _, desktop := range logind.SleepActions() {
		if action, ok := DefaultLidAction.Sleep(desktop); !ok || action != desktop {
			t.Errorf("the default lid action under a desktop sleeping through %s sleeps through %s %v", desktop, action, ok)
		}
	}
}

func TestAConfiguredSleepIsKeptWhateverTheDesktopSleepsThrough(t *testing.T) {
	for _, a := range LidActions() {
		pinned, ok := a.Sleep(logind.Suspend)
		if !ok || a == DefaultLidAction {
			continue
		}
		if again, _ := a.Sleep(logind.Hibernate); again != pinned || pinned.String() != a.String() {
			t.Errorf("lid action %s sleeps through %s under suspend and %s under hibernate", a, pinned, again)
		}
	}
}

func TestTheLogindLidActionLeavesTheLidToLogindAndSleepsThroughNothing(t *testing.T) {
	a := lidActionNamed(t, "logind")
	if !a.LeftToLogind() {
		t.Error("logind does not leave the lid to logind")
	}
	if action, ok := a.Sleep(logind.Suspend); ok {
		t.Errorf("logind sleeps through %s", action)
	}
	for _, other := range LidActions() {
		if other != a && other.LeftToLogind() {
			t.Errorf("lid action %s leaves the lid to logind", other)
		}
	}
	if DefaultLidAction.LeftToLogind() {
		t.Error("the default lid action leaves the lid to logind")
	}
}

// The lid actions list following the desktop's sleep, ignoring the lid
// and leaving it to logind first, then logind's sleeps in the order the
// idle Sleep choice lists them, so both pickers read alike.
func TestTheLidActionsListIgnoreAndLogindThenLogindsSleeps(t *testing.T) {
	var names []string
	for _, a := range LidActions() {
		names = append(names, a.String())
	}
	if want := []string{"desktop", "ignore", "logind", "auto", "suspend", "hibernate", "hybrid-sleep", "suspend-then-hibernate"}; !slices.Equal(names, want) {
		t.Errorf("lid actions %v, want %v", names, want)
	}
}

func lidActionNamed(t *testing.T, name string) LidAction {
	t.Helper()
	actions := LidActions()
	i := slices.IndexFunc(actions, func(a LidAction) bool { return a.String() == name })
	if i < 0 {
		t.Fatalf("no lid action %q", name)
	}
	return actions[i]
}
