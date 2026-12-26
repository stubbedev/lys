package backgroundapps

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// Monitor is a fake org.freedesktop.background.Monitor.
type Monitor struct {
	conn *dbus.Conn
	mu   sync.Mutex
	apps []map[string]dbus.Variant
}

type noMethods struct{}

// ServeMonitor serves a fake monitor listing apps on conn.
func serveMonitor(t *testing.T, conn *dbus.Conn, apps ...map[string]dbus.Variant) *Monitor {
	t.Helper()
	m := &Monitor{conn: conn, apps: apps}
	release, err := dbusx.Serve(conn, dbusx.Service{
		Name: BusName, Path: Path, Interface: Interface, Methods: noMethods{},
		Properties: dbusx.Getters{Property: func() any {
			m.mu.Lock()
			defer m.mu.Unlock()
			return slices.Clone(m.apps)
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return m
}

func (m *Monitor) set(t *testing.T, apps ...map[string]dbus.Variant) {
	t.Helper()
	m.mu.Lock()
	m.apps = apps
	m.mu.Unlock()
	if err := m.conn.Emit(Path, dbusx.PropertiesChanged.Name(), Interface, map[string]dbus.Variant{Property: dbus.MakeVariant(apps)}, []string{}); err != nil {
		t.Fatal(err)
	}
}

func entry(id, instance, message string) map[string]dbus.Variant {
	e := map[string]dbus.Variant{"app_id": dbus.MakeVariant(id), "instance": dbus.MakeVariant(instance)}
	if message != "" {
		e["message"] = dbus.MakeVariant(message)
	}
	return e
}

func describe(appID string) (string, string) {
	if appID == "org.gnome.Fractal" {
		return "Fractal", "org.gnome.Fractal"
	}
	return appID, ""
}

func waitFor(t *testing.T, a *Apps, what string, ok func([]App) bool) {
	t.Helper()
	waittest.Until(t, func() bool { return ok(a.List()) }, what)
}

func TestAppsFollowTheMonitor(t *testing.T) {
	bus := dbustest.Start(t)
	m := serveMonitor(t, bus.Conn(t),
		entry("org.gnome.Fractal", "1234", "Syncing messages"),
		entry("com.example.NoEntry", "99", ""))
	apps, err := Follow(bus.Conn(t), describe)
	if err != nil {
		t.Fatal(err)
	}
	defer apps.Close()
	want := []App{
		{ID: "org.gnome.Fractal", Instance: instanceID(t, "1234"), Message: "Syncing messages", Name: "Fractal", Icon: "org.gnome.Fractal"},
		{ID: "com.example.NoEntry", Instance: instanceID(t, "99"), Name: "com.example.NoEntry"},
	}
	if got := apps.List(); !slices.Equal(got, want) {
		t.Fatalf("apps = %+v, want %+v", got, want)
	}
	ticks, stop := apps.Subscribe()
	defer stop()
	m.set(t, entry("com.example.NoEntry", "99", ""))
	waitFor(t, apps, "the removed app's row", func(l []App) bool { return slices.Equal(l, want[1:]) })
	waittest.For(t, ticks, "the removal to tick the subscriber")

	sleeper := startInstance(t, "99")
	apps.proc = sleeper.proc
	if err := apps.Stop(t.Context(), instanceID(t, "99")); err != nil {
		t.Fatal(err)
	}
	sleeper.killed(t)
	if err := apps.Stop(t.Context(), instanceID(t, "1234")); err == nil || !strings.Contains(err.Error(), "1234") {
		t.Errorf("stopping an instance with no directory = %v, want an error naming it", err)
	}
}

func TestAppsSkipEntriesNothingCouldStop(t *testing.T) {
	bus := dbustest.Start(t)
	serveMonitor(t, bus.Conn(t),
		entry("org.gnome.Fractal", "--help", ""),
		entry("org.gnome.Fractal", "../7", ""),
		entry("org.gnome.Fractal", "7/8", ""),
		entry("", "12", ""),
		entry("org.gnome.Fractal", "", ""),
		entry("org.gnome.Fractal", "7", ""))
	apps, err := Follow(bus.Conn(t), describe)
	if err != nil {
		t.Fatal(err)
	}
	defer apps.Close()
	if got := apps.List(); len(got) != 1 || got[0].Instance.String() != "7" {
		t.Errorf("apps = %+v, want only instance 7", got)
	}
}

func TestAMistypedMessageIsReportedAndTheAppListed(t *testing.T) {
	logged := logtest.Capture(t)
	odd := entry("com.example.App", "99", "")
	odd["message"] = dbus.MakeVariant(int32(3))
	apps := (&Apps{describe: describe}).parse([]map[string]dbus.Variant{odd, entry("org.gnome.Fractal", "1234", "Syncing")})
	if len(apps) != 2 || apps[0].ID != "com.example.App" || apps[0].Message != "" || apps[1].Message != "Syncing" {
		t.Errorf("apps = %+v, want both, the first without a message", apps)
	}
	if got := logged.String(); strings.Count(got, "message:") != 1 {
		t.Errorf("logged %q, want the one mistyped message", got)
	}
}

func TestNoMonitorListsNothingAndLogsOnce(t *testing.T) {
	logged := logtest.Capture(t)
	bus := dbustest.Start(t)
	apps, err := Follow(bus.Conn(t), describe)
	if err != nil {
		t.Fatal(err)
	}
	defer apps.Close()
	if got := apps.List(); len(got) != 0 {
		t.Fatalf("apps with no monitor: %+v", got)
	}
	apps.refresh(t.Context())
	apps.refresh(t.Context())
	if n := strings.Count(logged.String(), "\n"); n != 1 || !strings.Contains(logged.String(), BusName) {
		t.Errorf("log with no monitor = %q, want one line naming it", logged.String())
	}

	m := serveMonitor(t, bus.Conn(t))
	m.set(t, entry("org.gnome.Fractal", "5", ""))
	waitFor(t, apps, "the monitor appearing", func(l []App) bool { return len(l) == 1 })
}

// The apps read the monitor's signals off a channel of their own and
// keep none of the descriptors one carries: each is closed once the
// signal is handled.
func TestAppsCloseTheDescriptorsOfTheSignalsTheyRead(t *testing.T) {
	bus := dbustest.Start(t)
	m := serveMonitor(t, bus.Conn(t))
	apps, err := Follow(bus.Conn(t), describe)
	if err != nil {
		t.Fatal(err)
	}
	defer apps.Close()
	pipe := dbustest.NewPipe(t)
	if err := m.conn.Emit(Path, dbusx.PropertiesChanged.Name(), Interface, map[string]dbus.Variant{"Handed": dbus.MakeVariant(pipe.Write)}, []string{}); err != nil {
		t.Fatal(err)
	}
	pipe.RequireEveryCopyClosed(t)
}

// The apps follow the monitor's name from one connection to the next:
// a monitor that went away lists nothing, and the connection that takes
// the name over is heard.
func TestAppsFollowTheMonitorToItsNextOwner(t *testing.T) {
	bus := dbustest.Start(t)
	first := bus.Conn(t)
	serveMonitor(t, first, entry("org.gnome.Fractal", "1", ""))
	apps, err := Follow(bus.Conn(t), describe)
	if err != nil {
		t.Fatal(err)
	}
	defer apps.Close()
	waitFor(t, apps, "the first monitor's app", func(l []App) bool { return len(l) == 1 })
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, apps, "the monitor going away", func(l []App) bool { return len(l) == 0 })
	next := serveMonitor(t, bus.Conn(t))
	next.set(t, entry("com.example.Next", "2", ""))
	waitFor(t, apps, "the next monitor's app", func(l []App) bool { return len(l) == 1 && l[0].ID == "com.example.Next" })
}
