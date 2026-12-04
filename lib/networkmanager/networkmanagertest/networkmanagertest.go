// Package networkmanagertest serves a fake org.freedesktop.NetworkManager
// manager on a test's own bus: its sleep and its networking switch, which
// decide its State as NetworkManager's do, and the Sleep calls it heard,
// so what wakes it is tested without the machine's NetworkManager.
package networkmanagertest

import (
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Fake is one NetworkManager on a test's bus, awake with networking
// enabled until the test says otherwise.
type Fake struct {
	mu       sync.Mutex
	sleeping bool
	disabled bool
	refusal  *dbus.Error
	calls    []bool
}

// Serve owns org.freedesktop.NetworkManager on conn.
func Serve(t testing.TB, conn *dbus.Conn) *Fake {
	t.Helper()
	f := &Fake{}
	export, err := dbusx.Export(conn, networkmanager.Path, dbusx.Interface{
		Name:    networkmanager.Interface,
		Methods: manager{f: f},
		Properties: dbusx.Getters{
			"State":             func() any { return uint32(f.state()) },
			"NetworkingEnabled": func() any { return f.networkingEnabled() },
		},
	})
	if err != nil {
		t.Fatalf("serve %s: %v", networkmanager.BusName, err)
	}
	release, err := dbusx.Own(conn, networkmanager.BusName)
	if err != nil {
		export()
		t.Fatalf("own %s: %v", networkmanager.BusName, err)
	}
	t.Cleanup(func() {
		release()
		export()
	})
	return f
}

// manager answers NetworkManager's manager interface.
type manager struct{ f *Fake }

// Sleep sleeps or wakes the fake, refused as Refuse says, and answers
// ErrAlreadyAsleepOrAwake when it already is as asked, whatever its
// networking switch says.
func (m manager) Sleep(sleep bool) *dbus.Error {
	f := m.f
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, sleep)
	if f.refusal != nil {
		return f.refusal
	}
	if f.sleeping == sleep {
		return dbus.NewError(networkmanager.ErrAlreadyAsleepOrAwake, []any{"already asleep or awake"})
	}
	f.sleeping = sleep
	return nil
}

// SetSleeping puts the fake to sleep or wakes it, as logind's
// PrepareForSleep has NetworkManager do.
func (f *Fake) SetSleeping(sleeping bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sleeping = sleeping
}

// SetNetworkingEnabled turns networking on or off, as
// `nmcli networking` does.
func (f *Fake) SetNetworkingEnabled(enabled bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disabled = !enabled
}

// Refuse has every later Sleep answer err.
func (f *Fake) Refuse(err *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refusal = err
}

// Sleeping reports whether the fake sleeps.
func (f *Fake) Sleeping() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sleeping
}

// SleepCalls are the arguments of every Sleep the fake heard, in order.
func (f *Fake) SleepCalls() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *Fake) state() networkmanager.State {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sleeping || f.disabled {
		return networkmanager.StateAsleep
	}
	return networkmanager.StateConnectedGlobal
}

func (f *Fake) networkingEnabled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.disabled
}
