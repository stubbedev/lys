package bar

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/shellipc"
	"github.com/stubbedev/lys/ui/app"
)

// announcedConnectors waits for Shell1 to announce Connectors as want,
// failing with every announcement it saw instead.
func announcedConnectors(t *testing.T, signals <-chan *dbus.Signal, want []string) {
	t.Helper()
	var seen [][]string
	for {
		sig := waittest.For(t, signals, fmt.Sprintf("Shell1 to announce Connectors %q after it announced %q", want, seen))
		if len(sig.Body) < 2 || sig.Body[0] != shellipc.Interface {
			continue
		}
		changed, _ := sig.Body[1].(map[string]dbus.Variant)
		v, ok := changed["Connectors"]
		if !ok {
			continue
		}
		got, _ := v.Value().([]string)
		if slices.Equal(got, want) {
			return
		}
		seen = append(seen, got)
	}
}

// An output plugged after startup, and one unplugged, reach Shell1's
// Connectors and are announced with PropertiesChanged, on a real sway
// hotplugging headless outputs.
func TestShell1ConnectorsFollowHotplug(t *testing.T) {
	a := apptest.Run(t)
	bus := dbustest.Start(t)
	server, client := bus.Conn(t), bus.Conn(t)
	state := shellipc.NewState(nil)
	shellbustest.Serve(t, server, func(conn *dbus.Conn) (func(), error) { return shellipc.Serve(conn, state, shellipc.Hooks{}) })
	signals, _ := dbusxtest.Signals(t, client, 16, dbus.WithMatchObjectPath(shellipc.Address.Path), dbus.WithMatchInterface("org.freedesktop.DBus.Properties"), dbus.WithMatchMember("PropertiesChanged"))

	o := &fakeOpener{}
	set := newSurfaceSet(o.open, noWallpaper)
	first := apptest.On(a, func() string {
		t.Cleanup(set.followOutputs(a.Session(), showClock, func(*app.Output) {}))
		set.publishTo(state.SetConnectors)
		return a.Session().Outputs()[0].Name
	})
	announcedConnectors(t, signals, []string{first})

	swaytest.Msg(t, "create_output")
	announcedConnectors(t, signals, []string{first, "HEADLESS-2"})
	get := func() []string {
		v, err := client.Object(shellipc.Address.Name, shellipc.Address.Path).GetProperty(shellipc.Interface + ".Connectors")
		if err != nil {
			t.Fatal(err)
		}
		return v.Value().([]string)
	}
	if got := get(); !slices.Equal(got, []string{first, "HEADLESS-2"}) {
		t.Fatalf("Connectors = %q after the plug", got)
	}

	swaytest.Msg(t, "output", "HEADLESS-2", "unplug")
	announcedConnectors(t, signals, []string{first})
	if got := get(); !slices.Equal(got, []string{first}) {
		t.Fatalf("Connectors = %q after the unplug", got)
	}
	select {
	case sig := <-signals:
		t.Errorf("an announcement past the unplug: %v", sig.Body)
	case <-time.After(quietWindow):
	}
}
