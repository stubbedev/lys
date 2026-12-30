// Package atspitest runs real at-spi2-core for a test and reads the
// accessible tree the way an assistive technology does: the bus
// launcher brings up the accessibility bus on a private session bus,
// the registry daemon serves the desktop, and the test walks the
// applications under it over the accessibility bus.
package atspitest

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/internal/atspi/proto"
)

// LibexecEnv names the environment variable that points at
// at-spi2-core's libexec directory, where at-spi-bus-launcher and
// at-spi2-registryd live off PATH.
const LibexecEnv = "ATSPI_LIBEXEC"

// SchemaDirEnv names the environment variable that points at the
// compiled GSettings schemas holding org.gnome.desktop.interface: the
// bus launcher keeps the accessibility switch in its
// toolkit-accessibility key, and without the schema IsEnabled reads
// false whatever was set.
const SchemaDirEnv = "ATSPI_GSETTINGS_SCHEMA_DIR"

// Core is real at-spi2-core serving one test.
type Core struct {
	// Session is the private session bus the test now runs on:
	// DBUS_SESSION_BUS_ADDRESS names it, so an application started
	// after Start discovers the accessibility bus through it.
	Session *dbustest.Bus
	// AT is the assistive technology's connection to the
	// accessibility bus.
	AT *dbus.Conn
}

// Start brings up at-spi-bus-launcher on a private session bus and
// at-spi2-registryd on the accessibility bus it starts, and waits until
// the registry owns its name; everything stops at cleanup, and a daemon
// left behind fails the test. Without LibexecEnv the test skips.
func Start(t *testing.T) *Core {
	t.Helper()
	if os.Getenv(LibexecEnv) == "" {
		t.Skipf("%s unset; the dev shell points it at at-spi2-core's libexec", LibexecEnv)
	}
	return StartOn(t, dbustest.Session(t))
}

// StartOn is Start on bus, which must be the test's session bus already.
// Without LibexecEnv the test fails.
func StartOn(t *testing.T, bus *dbustest.Bus) *Core {
	t.Helper()
	libexec := os.Getenv(LibexecEnv)
	if libexec == "" {
		t.Fatalf("atspitest: %s unset; the dev shell points it at at-spi2-core's libexec", LibexecEnv)
	}
	schemas := os.Getenv(SchemaDirEnv)
	if schemas == "" {
		t.Fatalf("atspitest: %s is set but %s is not; the dev shell points it at gsettings-desktop-schemas", LibexecEnv, SchemaDirEnv)
	}
	runtime := t.TempDir()
	// dbus-daemon, not dbus-broker: under a systemd user session the
	// launcher prefers the broker, which only runs with systemd's
	// socket activation and so dies on this private bus. The switch
	// lives in memory, never in the desktop's own settings.
	launcher := exec.Command(filepath.Join(libexec, "at-spi-bus-launcher"), "--launch-immediately")
	launcher.Env = append(os.Environ(), xdg.RuntimeDirEnv+"="+runtime, "ATSPI_DBUS_IMPLEMENTATION=dbus-daemon", "GSETTINGS_BACKEND=memory", "GSETTINGS_SCHEMA_DIR="+schemas)
	// The accessibility bus's dbus-daemon outlives a killed launcher:
	// the launcher leads a process group, and the whole group goes.
	launcher.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := launcher.Start(); err != nil {
		t.Fatalf("atspitest: start at-spi-bus-launcher: %v", err)
	}
	t.Cleanup(func() { killGroup(t, launcher, runtime) })

	sess := bus.Conn(t)
	var address string
	eventually(t, proto.BusName, func() error {
		return sess.Object(proto.BusName, proto.BusPath).Call(proto.BusName+".GetAddress", 0).Store(&address)
	})
	// The registry starts directly: on a host with a systemd user
	// manager the accessibility bus would activate the desktop
	// session's unit instead of one on this private bus.
	registryd := exec.Command(filepath.Join(libexec, "at-spi2-registryd"))
	registryd.Env = append(os.Environ(), xdg.RuntimeDirEnv+"="+runtime, dbusx.SessionBusEnv+"="+bus.Address)
	if err := registryd.Start(); err != nil {
		t.Fatalf("atspitest: start at-spi2-registryd: %v", err)
	}
	t.Cleanup(func() {
		_ = registryd.Process.Kill()
		_ = registryd.Wait()
	})
	at, err := dbus.Connect(address)
	if err != nil {
		t.Fatalf("atspitest: connect to the accessibility bus %s: %v", address, err)
	}
	t.Cleanup(func() { _ = at.Close() })
	eventually(t, "the registry on the accessibility bus", func() error {
		has, err := dbusx.HasOwner(t.Context(), at, proto.RegistryName)
		if err != nil {
			return err
		}
		if !has {
			return errors.New(proto.RegistryName + " has no owner")
		}
		return nil
	})
	return &Core{Session: bus, AT: at}
}

// Enable turns the desktop's accessibility switch on (org.a11y.Status
// IsEnabled), as the desktop's accessibility setting does: toolkits
// that follow the switch start serving.
func (c *Core) Enable(t *testing.T) {
	t.Helper()
	const enabled = "IsEnabled"
	status := c.Session.Conn(t).Object(proto.BusName, proto.BusPath)
	if err := status.SetProperty(proto.IfaceStatus+"."+enabled, dbus.MakeVariant(true)); err != nil {
		t.Fatalf("atspitest: turn %s.%s on: %v", proto.IfaceStatus, enabled, err)
	}
	on, err := dbusx.Get[bool](t.Context(), status, proto.IfaceStatus, enabled)
	if err != nil {
		t.Fatalf("atspitest: %v", err)
	}
	if !on {
		t.Fatalf("atspitest: %s.%s is off after turning it on", proto.IfaceStatus, enabled)
	}
}

// Desktop is the registry's desktop, the root every application embeds
// under.
func (c *Core) Desktop() Accessible {
	return Accessible{conn: c.AT, Bus: proto.RegistryName, Path: proto.RootPath}
}

// Application waits until exactly one application whose toolkit is
// toolkit sits under the desktop and returns its root.
func (c *Core) Application(t *testing.T, toolkit string) Accessible {
	t.Helper()
	var found []Accessible
	eventually(t, "a "+toolkit+" application under the registry's desktop", func() error {
		var err error
		if found, err = c.applications(toolkit); err != nil {
			return err
		}
		if len(found) == 0 {
			return errors.New("none listed yet")
		}
		return nil
	})
	if len(found) != 1 {
		t.Fatalf("atspitest: %d %s applications under the desktop, want one", len(found), toolkit)
	}
	return found[0]
}

// ApplicationOf is the application under the registry's desktop that the
// process pid serves; false before it has registered.
func (c *Core) ApplicationOf(ctx context.Context, pid int) (Accessible, bool, error) {
	apps, err := c.Desktop().Children()
	if err != nil {
		return Accessible{}, false, err
	}
	for _, a := range apps {
		served, err := dbusx.ProcessID(ctx, c.AT, a.Bus)
		switch {
		case dbusx.Gone(err):
			continue
		case err != nil:
			return Accessible{}, false, fmt.Errorf("atspitest: %w", err)
		case served == pid:
			return a, true, nil
		}
	}
	return Accessible{}, false, nil
}

func (c *Core) applications(toolkit string) ([]Accessible, error) {
	apps, err := c.Desktop().Children()
	if err != nil {
		return nil, err
	}
	var out []Accessible
	for _, a := range apps {
		name, err := dbusx.Get[string](a.conn.Context(), a.Object(), proto.IfaceApplication, "ToolkitName")
		if err != nil {
			return nil, fmt.Errorf("atspitest: %w", err)
		}
		if name == toolkit {
			out = append(out, a)
		}
	}
	return out, nil
}

// Accessible is one object on the accessibility bus.
type Accessible struct {
	conn *dbus.Conn
	Bus  string
	Path dbus.ObjectPath
}

// Object is the accessible's D-Bus object, for the interfaces this
// package does not read.
func (a Accessible) Object() dbus.BusObject { return a.conn.Object(a.Bus, a.Path) }

// Name is the accessible's name, as a screen reader speaks it.
func (a Accessible) Name() (string, error) {
	name, err := dbusx.Get[string](a.conn.Context(), a.Object(), proto.IfaceAccessible, "Name")
	if err != nil {
		return "", fmt.Errorf("atspitest: %w", err)
	}
	return name, nil
}

// Role is the accessible's role, as at-spi2-core names it.
func (a Accessible) Role() (string, error) {
	var role string
	if err := a.Object().Call(proto.IfaceAccessible+".GetRoleName", 0).Store(&role); err != nil {
		return "", fmt.Errorf("atspitest: the role of %s %s: %w", a.Bus, a.Path, err)
	}
	return role, nil
}

// Extents is where the accessible lies in its window.
func (a Accessible) Extents() (image.Rectangle, error) {
	var r struct{ X, Y, W, H int32 }
	if err := a.Object().Call(proto.IfaceComponent+".GetExtents", 0, proto.CoordWindow).Store(&r); err != nil {
		return image.Rectangle{}, fmt.Errorf("atspitest: where %s %s lies: %w", a.Bus, a.Path, err)
	}
	return image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)), nil
}

// Text is what the accessible's text reads.
func (a Accessible) Text() (string, error) {
	var text string
	if err := a.Object().Call(proto.IfaceText+".GetText", 0, int32(0), int32(-1)).Store(&text); err != nil {
		return "", fmt.Errorf("atspitest: the text of %s %s: %w", a.Bus, a.Path, err)
	}
	return text, nil
}

// Attributes are the accessible's attributes, as "posinset" and "setsize" of an
// item of a list.
func (a Accessible) Attributes() (map[string]string, error) {
	var out map[string]string
	if err := a.Object().Call(proto.IfaceAccessible+".GetAttributes", 0).Store(&out); err != nil {
		return nil, fmt.Errorf("atspitest: the attributes of %s %s: %w", a.Bus, a.Path, err)
	}
	return out, nil
}

// Selected reports whether the accessible is of its container's selection.
func (a Accessible) Selected() (bool, error) { return a.is(proto.StateSelected) }

// Active reports whether the accessible is the window with the keyboard.
func (a Accessible) Active() (bool, error) { return a.is(proto.StateActive) }

func (a Accessible) is(state uint32) (bool, error) {
	var states []uint32
	if err := a.Object().Call(proto.IfaceAccessible+".GetState", 0).Store(&states); err != nil {
		return false, fmt.Errorf("atspitest: the states of %s %s: %w", a.Bus, a.Path, err)
	}
	return states[state/32]&(1<<(state%32)) != 0, nil
}

// Children are the accessible's children in order.
func (a Accessible) Children() ([]Accessible, error) {
	var refs []struct {
		Name string
		Path dbus.ObjectPath
	}
	if err := a.Object().Call(proto.IfaceAccessible+".GetChildren", 0).Store(&refs); err != nil {
		return nil, fmt.Errorf("atspitest: the children of %s %s: %w", a.Bus, a.Path, err)
	}
	out := make([]Accessible, len(refs))
	for i, r := range refs {
		out[i] = Accessible{conn: a.conn, Bus: r.Name, Path: r.Path}
	}
	return out, nil
}

// Names walks the tree under a, a first, depth first in child order,
// and lists every name read.
func (a Accessible) Names() ([]string, error) {
	var out []string
	var walk func(Accessible) error
	walk = func(n Accessible) error {
		name, err := n.Name()
		if err != nil {
			return err
		}
		out = append(out, name)
		kids, err := n.Children()
		if err != nil {
			return err
		}
		for _, k := range kids {
			if err := walk(k); err != nil {
				return err
			}
		}
		return nil
	}
	return out, walk(a)
}

func eventually(t *testing.T, what string, cond func() error) {
	t.Helper()
	var last error
	defer func() {
		if last != nil {
			t.Logf("atspitest: the last attempt at %s: %v", what, last)
		}
	}()
	waittest.Until(t, func() bool {
		last = cond()
		return last == nil
	}, what)
}

// killGroup kills the process group cmd leads and fails the test if a
// process still names dir (the bus's runtime directory) once the group
// is reaped.
func killGroup(t *testing.T, cmd *exec.Cmd, dir string) {
	t.Helper()
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	var left []string
	defer func() {
		if len(left) != 0 {
			t.Logf("atspitest: %s left running: %v", cmd.Path, left)
		}
	}()
	waittest.Until(t, func() bool {
		left = processesNaming(t, dir)
		return len(left) == 0
	}, fmt.Sprintf("the processes of %s to end", cmd.Path))
}

func processesNaming(t *testing.T, s string) []string {
	t.Helper()
	cmdlines, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		t.Fatalf("atspitest: list processes: %v", err)
	}
	var out []string
	for _, path := range cmdlines {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if line := strings.ReplaceAll(string(raw), "\x00", " "); strings.Contains(line, s) {
			out = append(out, line)
		}
	}
	return out
}
