package network

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestReadSnapshotWifiAndWired(t *testing.T) {
	f := startFakeNM(t)
	sys := &System{conn: f.client()}
	snap, err := sys.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// A disconnected wifi card is present and disconnected, not
	// connecting, and with no primary connection there is none.
	if want := (Snapshot{WifiEnabled: true, HasWifi: true, Connectivity: ConnectivityFull}); snap != want {
		t.Fatalf("idle snapshot = %+v\nwant            %+v", snap, want)
	}

	ap := f.wifi.addAP(fakeAP{ssid: "home", strength: 71})
	f.wifi.associate(ap, "192.168.1.20")
	f.exportWired(1000, "10.0.0.5")
	f.setPrimary(TypeWifi)
	snap, err = sys.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := Snapshot{
		WifiEnabled: true, Primary: ConnectionWifi, Connectivity: ConnectivityFull,
		HasWifi: true, Wifi: StatusConnected, WifiSSID: "home", WifiStrength: 71,
		WifiFrequency: 2412, WifiIP4: "192.168.1.20",
		HasWired: true, Wired: StatusConnected, WiredSpeed: 1000, WiredIP4: "10.0.0.5",
	}
	if snap != want {
		t.Errorf("snapshot = %+v\nwant       %+v", snap, want)
	}
}

// Device states map to statuses: only
// prepare through secondaries is connecting.
func TestStatusOf(t *testing.T) {
	for state, want := range map[DeviceState]Status{
		DeviceUnknown: StatusDisconnected, DeviceUnmanaged: StatusDisconnected,
		DeviceUnavailable: StatusDisconnected, DeviceDisconnected: StatusDisconnected,
		DevicePrepare: StatusConnecting, DeviceConfig: StatusConnecting, DeviceNeedAuth: StatusConnecting,
		DeviceIPConfig: StatusConnecting, DeviceIPCheck: StatusConnecting, DeviceSecondaries: StatusConnecting,
		DeviceActivated: StatusConnected, DeviceDeactivating: StatusDisconnected, DeviceFailed: StatusDisconnected,
	} {
		if got := statusOf(state); got != want {
			t.Errorf("statusOf(%d) = %d, want %d", state, got, want)
		}
	}
}

// The snapshot carries NM's Connectivity as it reads it, and a value
// NM does not define reads unknown.
func TestTheSnapshotCarriesConnectivity(t *testing.T) {
	f := startFakeNM(t)
	sys := &System{conn: f.client()}
	for _, c := range []Connectivity{ConnectivityUnknown, ConnectivityNone, ConnectivityPortal, ConnectivityLimited, ConnectivityFull, ConnectivitySite} {
		f.setConnectivity(c)
		snap, err := sys.Read(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if snap.Connectivity != c {
			t.Errorf("NM at connectivity %d: the snapshot says %d", c, snap.Connectivity)
		}
	}
	for _, v := range []uint32{6, 7, 255} {
		if got := connectivityOf(v); got != ConnectivityUnknown {
			t.Errorf("an undefined Connectivity %d = %d, want unknown", v, got)
		}
	}
}

func TestConnectionTypeOf(t *testing.T) {
	for in, want := range map[string]ConnectionType{
		"": ConnectionNone, "802-11-wireless": ConnectionWifi, "802-3-ethernet": ConnectionWired,
		"vpn": ConnectionVPN, "wireguard": ConnectionWireGuard, "bluetooth": ConnectionBluetooth,
		"gsm": ConnectionOther,
	} {
		if got := connectionTypeOf(in); got != want {
			t.Errorf("connectionTypeOf(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestAHeldReadHoldsNoOtherReader(t *testing.T) {
	f := startFakeNM(t)
	sys := &System{conn: f.client()}
	release := make(chan struct{})
	f.mu.Lock()
	f.devicesHeld, f.devicesEntered = release, make(chan struct{}, 4)
	f.mu.Unlock()
	t.Cleanup(func() { close(release) })
	first := make(chan error, 1)
	go func() {
		_, err := sys.Read(context.Background())
		first <- err
	}()
	waittest.For(t, f.devicesEntered, "the first read to reach NetworkManager")
	ctx, cancel := context.WithCancel(context.Background())
	second := make(chan error, 1)
	go func() {
		_, err := sys.Read(ctx)
		second <- err
	}()
	cancel()
	if err := waittest.For(t, second, "the second read to end with its context rather than wait behind the held one"); !errors.Is(err, context.Canceled) {
		t.Errorf("the second read = %v, want its context's end", err)
	}
	select {
	case err := <-first:
		t.Errorf("the held read returned early: %v", err)
	default:
	}
}

func TestALinksDetailsAreItsAddressGatewayAndDNS(t *testing.T) {
	f := startFakeNM(t)
	sys := &System{conn: f.client()}
	if _, ok, err := sys.Details(context.Background(), LinkWired); err != nil || ok {
		t.Fatalf("with no wired device the details read %v, %v", ok, err)
	}
	ap := f.wifi.addAP(fakeAP{ssid: "home", strength: 71})
	f.wifi.associate(ap, "192.168.1.20")
	f.exportWired(1000, "10.0.0.5")
	wired, ok, err := sys.Details(context.Background(), LinkWired)
	want := LinkDetails{HardwareAddress: fakeWiredMAC, Gateway: fakeGateway, DNS: []string{fakeDNS}}
	if err != nil || !ok || wired.HardwareAddress != want.HardwareAddress || wired.Gateway != want.Gateway || len(wired.DNS) != 1 || wired.DNS[0] != fakeDNS || wired.IP6 != "" {
		t.Fatalf("wired details %+v, %v, %v; want %+v", wired, ok, err, want)
	}
	wifi, ok, err := sys.Details(context.Background(), LinkWifi)
	if err != nil || !ok || wifi.HardwareAddress != fakeWifiMAC {
		t.Errorf("wifi details %+v, %v, %v", wifi, ok, err)
	}
}

// A wireless device NetworkManager does not manage, an access point
// hostapd runs, is neither the device the client scans on nor the Wi-Fi
// the snapshot and the details report.
func TestARadioNetworkManagerLeavesAloneIsNotTheWifi(t *testing.T) {
	f := startFakeNM(t)
	f.exportUnmanagedRadio()
	svc, err := startConnections(t.Context(), f.client(), testOwner)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Wifi == nil || svc.Wifi.Device != fakeWifiPath {
		t.Fatalf("the client took %v as its Wi-Fi, want the managed %s", svc.Wifi, fakeWifiPath)
	}
	snap, err := (&System{conn: f.client()}).Read(t.Context())
	if err != nil || !snap.HasWifi || snap.Wifi != StatusDisconnected {
		t.Fatalf("snapshot %+v, %v", snap, err)
	}
}

// refusingObject answers every read of its properties with err.
type refusingObject struct{ err *dbus.Error }

func (r refusingObject) Get(string, string) (dbus.Variant, *dbus.Error) {
	return dbus.Variant{}, r.err
}

func (r refusingObject) GetAll(string) (map[string]dbus.Variant, *dbus.Error) { return nil, r.err }

// connectedNM is a fake NM with a wired link and a Wi-Fi one up, and the
// access point the Wi-Fi is on.
func connectedNM(t *testing.T) (*fakeNM, dbus.ObjectPath) {
	t.Helper()
	f := startFakeNM(t)
	ap := f.wifi.addAP(fakeAP{ssid: "home", strength: 71})
	f.wifi.associate(ap, "192.168.1.20")
	f.exportWired(1000, "10.0.0.5")
	return f, ap
}

func TestAReadNMFailsIsNoStateAtAll(t *testing.T) {
	const wifiConfig = dbus.ObjectPath("/org/freedesktop/NetworkManager/IP4Config/1")
	for name, c := range map[string]struct {
		at      func(ap dbus.ObjectPath) dbus.ObjectPath
		details bool
	}{
		"the manager":      {at: func(dbus.ObjectPath) dbus.ObjectPath { return networkmanager.Path }},
		"a device":         {at: func(dbus.ObjectPath) dbus.ObjectPath { return fakeWiredPath }, details: true},
		"the access point": {at: func(ap dbus.ObjectPath) dbus.ObjectPath { return ap }},
		"an IP config":     {at: func(dbus.ObjectPath) dbus.ObjectPath { return wifiConfig }, details: true},
	} {
		t.Run(name, func(t *testing.T) {
			f, ap := connectedNM(t)
			sys := NewOn(f.client())
			must(t, f.conn.Export(refusingObject{dbusx.Failed("out of memory")}, c.at(ap), dbusx.PropertiesInterface))
			if snap, err := sys.Read(t.Context()); err == nil || !strings.Contains(err.Error(), "out of memory") || snap != (Snapshot{}) {
				t.Errorf("read %+v, %v; want the failure and no snapshot", snap, err)
			}
			_, connected, err := sys.Details(t.Context(), LinkWifi)
			if failed := err != nil; failed != c.details || connected == c.details {
				t.Errorf("the details: connected %v, %v", connected, err)
			}
		})
	}
}

func TestAnObjectNMTookAwayIsAbsentFromTheSnapshot(t *testing.T) {
	f, ap := connectedNM(t)
	sys := NewOn(f.client())
	before, err := sys.Read(t.Context())
	must(t, err)
	for _, name := range []string{dbusx.NameUnknownObject, dbusx.NameUnknownMethod} {
		must(t, f.conn.Export(refusingObject{dbus.NewError(name, []any{"gone"})}, ap, dbusx.PropertiesInterface))
		want := before
		want.WifiSSID, want.WifiStrength, want.WifiFrequency = "", 0, 0
		if snap, err := sys.Read(t.Context()); err != nil || snap != want {
			t.Errorf("%s from the access point: %+v, %v\nwant %+v", name, snap, err, want)
		}
	}
	must(t, f.conn.Export(refusingObject{dbus.NewError(dbusx.NameUnknownObject, []any{"gone"})}, fakeWiredPath, dbusx.PropertiesInterface))
	if snap, err := sys.Read(t.Context()); err != nil || snap.HasWired || !snap.HasWifi {
		t.Errorf("without the wired device: %+v, %v", snap, err)
	}
}

func TestAPropertyNMLeavesOutIsZeroAndAMistypedOneFails(t *testing.T) {
	f, ap := connectedNM(t)
	sys := NewOn(f.client())
	export := func(props map[string]*prop.Prop) {
		t.Helper()
		_, err := prop.Export(f.conn, ap, prop.Map{nmbus.AccessPoint: props})
		must(t, err)
	}
	export(map[string]*prop.Prop{"Ssid": {Value: []byte("home")}, "Strength": {Value: uint8(40)}})
	if snap, err := sys.Read(t.Context()); err != nil || snap.WifiSSID != "home" || snap.WifiStrength != 40 || snap.WifiFrequency != 0 {
		t.Errorf("an access point without a Frequency: %+v, %v", snap, err)
	}
	export(map[string]*prop.Prop{"Ssid": {Value: []byte("home")}, "Strength": {Value: "strong"}})
	if snap, err := sys.Read(t.Context()); err == nil || !strings.Contains(err.Error(), "Strength") {
		t.Errorf("a Strength that is a string: %+v, %v", snap, err)
	}
}

func TestAnOddAccessPointLeavesTheOthersListed(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	f := fx.nm
	f.wifi.addAP(fakeAP{ssid: "home", strength: 71})
	odd := f.wifi.addAP(fakeAP{ssid: "odd"})
	left := f.wifi.addAP(fakeAP{ssid: "left"})
	f.wifi.addAP(fakeAP{ssid: "cafe", strength: 30})
	_, err := prop.Export(f.conn, odd, prop.Map{nmbus.AccessPoint: {"Ssid": {Value: "odd"}}})
	must(t, err)
	must(t, f.conn.Export(refusingObject{dbus.NewError(dbusx.NameUnknownObject, []any{"gone"})}, left, dbusx.PropertiesInterface))
	aps, err := w.AccessPoints(t.Context())
	names := make([]string, 0, len(aps))
	for _, ap := range aps {
		names = append(names, ap.Name())
	}
	if err != nil || !slices.Equal(names, []string{"home", "cafe"}) {
		t.Errorf("listed %q, %v", names, err)
	}
	must(t, f.conn.Export(refusingObject{dbusx.Failed("out of memory")}, left, dbusx.PropertiesInterface))
	if aps, err := w.AccessPoints(t.Context()); err == nil {
		t.Errorf("with an access point that cannot be read: %+v", aps)
	}
}

func TestTheWifiDeviceNMCannotNameIsAFailureNotNone(t *testing.T) {
	f := startFakeNM(t)
	client := NewClient(f.client())
	if _, ok, err := client.Wifi(t.Context()); err != nil || !ok {
		t.Fatalf("the fake's device: %v, %v", ok, err)
	}
	must(t, f.conn.Export(refusingObject{dbusx.Failed("out of memory")}, fakeWifiPath, dbusx.PropertiesInterface))
	if _, ok, err := client.Wifi(t.Context()); err == nil || ok {
		t.Errorf("a device that cannot be read: %v, %v", ok, err)
	}
}

func TestTheNetworkUnderATunnelIsNotLostOnAGuess(t *testing.T) {
	f := startFakeNM(t)
	n := nm{conn: f.client()}
	f.setUnderlay()
	if n.networkUsable(t.Context()) {
		t.Fatal("a network without an address is usable")
	}
	must(t, f.conn.Export(refusingObject{dbusx.Failed("out of memory")}, fakeIP4Path, dbusx.PropertiesInterface))
	if !n.networkUsable(t.Context()) {
		t.Error("a network whose addresses cannot be read counts as lost")
	}
}
