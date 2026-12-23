package network

import (
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestOnlyTheManagersChangesTick(t *testing.T) {
	const nm, other = ":1.7", ":1.8"
	manager := networkmanager.Path
	noProps, noInvalidated := map[string]dbus.Variant{}, []string{}
	ticked := 0
	routes := managerRoutes(func() { ticked++ })
	for _, c := range []struct {
		sig  dbus.Signal
		want bool
	}{
		{dbus.Signal{Sender: nm, Path: manager, Name: networkmanager.Interface + ".StateChanged", Body: []any{uint32(70)}}, true},
		{dbus.Signal{Sender: nm, Path: manager, Name: dbusx.PropertiesInterface + ".PropertiesChanged", Body: []any{networkmanager.Interface, noProps, noInvalidated}}, true},
		{dbus.Signal{Sender: nm, Path: manager, Name: dbusx.PropertiesInterface + ".PropertiesChanged", Body: []any{"org.freedesktop.NetworkManager.Other", noProps, noInvalidated}}, false},
		{dbus.Signal{Sender: nm, Path: manager, Name: dbusx.PropertiesInterface + ".PropertiesChanged"}, false},
		{dbus.Signal{Sender: nm, Path: manager, Name: networkmanager.Interface + ".DeviceAdded", Body: []any{dbus.ObjectPath("/org/freedesktop/NetworkManager/Devices/1")}}, false},
		{dbus.Signal{Sender: nm, Path: "/org/bluez/hci0", Name: dbusx.PropertiesInterface + ".PropertiesChanged", Body: []any{networkmanager.Interface, noProps, noInvalidated}}, false},
		{dbus.Signal{Sender: nm, Path: "/org/freedesktop/UPower/devices/DisplayDevice", Name: networkmanager.Interface + ".StateChanged", Body: []any{uint32(70)}}, false},
		{dbus.Signal{Sender: other, Path: manager, Name: networkmanager.Interface + ".StateChanged", Body: []any{uint32(70)}}, false},
		{dbus.Signal{Sender: other, Path: manager, Name: dbusx.PropertiesInterface + ".PropertiesChanged", Body: []any{networkmanager.Interface, noProps, noInvalidated}}, false},
	} {
		before := ticked
		err := dbusx.Dispatch(&c.sig, nm, routes)
		if got := ticked > before; got != c.want {
			t.Errorf("%s %s %v from %s ticked %v (%v), want %v", c.sig.Path, c.sig.Name, c.sig.Body, c.sig.Sender, got, err, c.want)
		}
	}
}

// On the bus the feed ticks when NM's Connectivity changes, and the
// read after the tick carries the new value.
func TestAConnectivityChangeTicksAndTheReadFollowsIt(t *testing.T) {
	f := startFakeNM(t)
	sys := NewOn(f.client())
	f.setConnectivity(ConnectivityNone)
	ticks, stop, err := sys.Subscribe(t.Context())
	must(t, err)
	defer stop()
	next := func(what string) {
		t.Helper()
		select {
		case <-ticks:
		case <-time.After(time.Second):
			t.Fatalf("no tick for %s", what)
		}
	}
	for _, c := range []Connectivity{ConnectivityFull, ConnectivityPortal, ConnectivityLimited} {
		f.setConnectivity(c)
		next("NM moving to connectivity " + strconv.Itoa(int(c)))
		snap, err := sys.Read(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if snap.Connectivity != c {
			t.Errorf("after the tick the snapshot says %d, want %d", snap.Connectivity, c)
		}
	}
}

// On the bus the feed ticks for the manager's changes, and stopping it
// closes it and leaves the shared connection without its match rules.
func TestTheManagersFeedTicksAndLeavesTheSharedConnectionAsItWas(t *testing.T) {
	f := startFakeNM(t)
	conn := f.client()
	ticks, stop, err := NewOn(conn).Subscribe(t.Context())
	must(t, err)
	select {
	case <-ticks:
		t.Fatal("a tick before NM changed")
	default:
	}
	f.setState(networkmanager.StateConnecting)
	opened := make(chan bool, 1)
	go func() {
		_, open := <-ticks
		opened <- open
	}()
	if !waittest.For(t, opened, "a tick for the manager's State changing") {
		t.Fatal("the feed closed while it was followed")
	}
	stop()
	for range ticks {
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Fatalf("the stopped feed left the match rules %q", rules)
	}
}

// An active connection moving to another state leaves the manager's own
// properties as they were: only SubscribeActive ticks for it.
func TestTheActiveFeedTicksForAConnectionMovingToAnotherState(t *testing.T) {
	f := startFakeNM(t)
	f.addProfile(wgConnection("tunnel", "Tunnel"))
	path := f.startActive("tunnel", ActiveActivating)
	conn := f.client()
	manager, stopManager, err := NewOn(conn).Subscribe(t.Context())
	must(t, err)
	active, stopActive, err := NewOn(conn).SubscribeActive(t.Context())
	must(t, err)
	f.setActiveState(path, ActiveActivated, ReasonNone)
	waittest.For(t, active, "a tick for the connection coming up")
	select {
	case <-manager:
		t.Error("the manager's feed ticked for a change that is not the manager's")
	default:
	}
	must(t, stopManager())
	must(t, stopActive())
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Errorf("the stopped feeds left the match rules %q", rules)
	}
}

func TestTheVPNProfilesAreThePluginsAndWireGuards(t *testing.T) {
	for kind, want := range map[string]bool{"vpn": true, WireGuard: true, "802-11-wireless": false, "802-3-ethernet": false, "loopback": false, "": false} {
		if got := (Profile{Type: kind}).IsVPN(); got != want {
			t.Errorf("%q: got %v, want %v", kind, got, want)
		}
	}
}
