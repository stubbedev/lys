package userunits

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// fakeManager is a user manager: the units it lists and the jobs it was
// asked for.
type fakeManager struct {
	mu       sync.Mutex
	units    []systemd1.ListedUnit
	patterns [][]string
	jobs     []string
}

func (f *fakeManager) ListUnitsByPatterns(states, patterns []string) ([]systemd1.ListedUnit, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.patterns = append(f.patterns, patterns)
	return f.units, nil
}

func (f *fakeManager) job(method, name, mode string) (dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.units, func(u systemd1.ListedUnit) bool { return u.Name == name }) {
		return "", dbus.NewError(systemd1.ErrNoSuchUnit, []any{"Unit " + name + " not found."})
	}
	f.jobs = append(f.jobs, method+" "+name+" "+mode)
	return "/org/freedesktop/systemd1/job/1", nil
}

func (f *fakeManager) StartUnit(name, mode string) (dbus.ObjectPath, *dbus.Error) {
	return f.job("start", name, mode)
}

func (f *fakeManager) StopUnit(name, mode string) (dbus.ObjectPath, *dbus.Error) {
	return f.job("stop", name, mode)
}

func (f *fakeManager) RestartUnit(name, mode string) (dbus.ObjectPath, *dbus.Error) {
	return f.job("restart", name, mode)
}

// asked is the patterns listed and the jobs queued so far.
func (f *fakeManager) asked() (patterns [][]string, jobs []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.patterns), slices.Clone(f.jobs)
}

func listed(name, load, active, sub string) systemd1.ListedUnit {
	return systemd1.ListedUnit{Name: name, Description: "the " + name, Load: load, Active: active, Sub: sub, Path: "/", JobPath: "/"}
}

func startManager(t *testing.T) (*fakeManager, *Client) {
	t.Helper()
	bus := dbustest.Start(t)
	service := bus.Conn(t)
	f := &fakeManager{units: []systemd1.ListedUnit{
		listed("syncthing.service", "loaded", "active", "running"),
		listed("backup.service", "loaded", "failed", "failed"),
		listed("gone.service", "not-found", "inactive", "dead"),
		listed("atuin.service", "loaded", "inactive", "dead"),
	}}
	if err := service.Export(f, systemd1.Path, systemd1.ManagerInterface); err != nil {
		t.Fatal(err)
	}
	if reply, err := service.RequestName(systemd1.BusName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", systemd1.BusName, reply, err)
	}
	return f, New(bus.Conn(t))
}

func TestTheUserServicesAreTheLoadedOnesFailedFirst(t *testing.T) {
	f, c := startManager(t)
	units, err := c.Units(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, u := range units {
		names = append(names, u.Name)
	}
	if want := []string{"backup.service", "atuin.service", "syncthing.service"}; !slices.Equal(names, want) {
		t.Errorf("units %q, want %q", names, want)
	}
	if !units[0].Failed() || units[0].Running() || units[1].Running() || !units[2].Running() || units[2].Failed() {
		t.Errorf("states %+v", units)
	}
	if patterns, _ := f.asked(); !slices.EqualFunc(patterns, [][]string{{servicePattern}}, slices.Equal) {
		t.Errorf("asked for %q, want services only", patterns)
	}
}

func TestStartStopAndRestartQueueTheirJobs(t *testing.T) {
	f, c := startManager(t)
	ctx := t.Context()
	for _, err := range []error{c.Start(ctx, "atuin.service"), c.Stop(ctx, "syncthing.service"), c.Restart(ctx, "backup.service")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, jobs := f.asked(); !slices.Equal(jobs, []string{"start atuin.service replace", "stop syncthing.service replace", "restart backup.service replace"}) {
		t.Errorf("jobs %q", jobs)
	}
}

func TestAJobOnAUnitTheManagerDoesNotKnowIsGone(t *testing.T) {
	_, c := startManager(t)
	err := c.Restart(t.Context(), "removed.service")
	if !errors.Is(err, ErrUnitGone) {
		t.Errorf("err %v, want ErrUnitGone", err)
	}
}

func TestNoManagerIsAnError(t *testing.T) {
	bus := dbustest.Start(t)
	c := New(bus.Conn(t))
	if _, err := c.Units(t.Context()); err == nil {
		t.Error("listing without a manager succeeded")
	}
	if err := c.Start(t.Context(), "a.service"); err == nil || errors.Is(err, ErrUnitGone) {
		t.Errorf("starting without a manager: %v", err)
	}
}
