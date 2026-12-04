package networkmanager_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/networkmanager"
	"github.com/stubbedev/lys/lib/networkmanager/networkmanagertest"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheManagerReadsItsStateAndNetworkingSwitch(t *testing.T) {
	bus := dbustest.Start(t)
	fake := networkmanagertest.Serve(t, bus.Conn(t))
	m := networkmanager.NewManager(bus.Conn(t))
	for _, c := range []struct {
		name              string
		sleeping, enabled bool
		state             networkmanager.State
	}{
		{"awake", false, true, networkmanager.StateConnectedGlobal},
		{"asleep", true, true, networkmanager.StateAsleep},
		{"networking off", false, false, networkmanager.StateAsleep},
	} {
		fake.SetSleeping(c.sleeping)
		fake.SetNetworkingEnabled(c.enabled)
		if got, err := m.State(t.Context()); err != nil || got != c.state {
			t.Errorf("%s: State = %d, %v; want %d", c.name, got, err, c.state)
		}
		if got, err := m.NetworkingEnabled(t.Context()); err != nil || got != c.enabled {
			t.Errorf("%s: NetworkingEnabled = %t, %v; want %t", c.name, got, err, c.enabled)
		}
	}
}

func TestSleepWakesAndAnAwakeManagerSaysSo(t *testing.T) {
	bus := dbustest.Start(t)
	fake := networkmanagertest.Serve(t, bus.Conn(t))
	fake.SetSleeping(true)
	m := networkmanager.NewManager(bus.Conn(t))
	if err := m.Sleep(t.Context(), false); err != nil {
		t.Fatalf("Sleep(false) of an asleep manager: %v", err)
	}
	if fake.Sleeping() {
		t.Error("Sleep(false) left the manager asleep")
	}
	err := m.Sleep(t.Context(), false)
	if de, ok := errors.AsType[dbus.Error](err); !ok || de.Name != networkmanager.ErrAlreadyAsleepOrAwake {
		t.Errorf("Sleep(false) of an awake manager = %v, want %s", err, networkmanager.ErrAlreadyAsleepOrAwake)
	}
	if got := fake.SleepCalls(); !slices.Equal(got, []bool{false, false}) {
		t.Errorf("Sleep calls %v, want [false false]", got)
	}
}

func TestAManagerNotOnTheBusIsUnavailable(t *testing.T) {
	m := networkmanager.NewManager(dbustest.Start(t).Conn(t))
	if _, err := m.State(t.Context()); !errors.Is(err, networkmanager.ErrUnavailable) {
		t.Errorf("State without NetworkManager = %v, want ErrUnavailable", err)
	}
	if _, err := m.NetworkingEnabled(t.Context()); !errors.Is(err, networkmanager.ErrUnavailable) {
		t.Errorf("NetworkingEnabled without NetworkManager = %v, want ErrUnavailable", err)
	}
	err := m.Sleep(t.Context(), false)
	if !errors.Is(err, networkmanager.ErrUnavailable) || !strings.Contains(err.Error(), "Sleep(false)") {
		t.Errorf("Sleep without NetworkManager = %v, want ErrUnavailable naming the call", err)
	}
}
