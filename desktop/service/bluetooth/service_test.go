package bluetooth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/bluetooth/bluetoothtest"
	"github.com/stubbedev/lys/desktop/service/bluetooth/internal/bluez"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const quietWindow = 100 * time.Millisecond

// startService runs a Service on f, on a connection of its own.
func startService(t *testing.T, f *bluetoothtest.BlueZ) *Service {
	t.Helper()
	s, err := New(t.Context(), f.Bus.Conn(t), DefaultAgent)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// populated is a fake with an unpowered hci0, a powered hci1, one
// connected headset with a battery, and one unpaired speaker.
func populated(t *testing.T) *bluetoothtest.BlueZ {
	t.Helper()
	f := bluetoothtest.Start(t)
	f.Add(bluetoothtest.HCI0, bluez.Adapter, bluetoothtest.AdapterProps("00:00:00:00:00:00", false), false)
	f.Add(bluetoothtest.HCI1, bluez.Adapter, bluetoothtest.AdapterProps("00:00:00:00:00:01", true), false)
	headset := bluetoothtest.DeviceProps("AA:BB:CC:DD:EE:01", "Headset", bluetoothtest.HCI0)
	headset["Connected"] = dbus.MakeVariant(true)
	headset["Paired"] = dbus.MakeVariant(true)
	f.Add(bluetoothtest.Dev1, bluez.Device, headset, false)
	f.Add(bluetoothtest.Dev1, bluez.Battery, map[string]dbus.Variant{"Percentage": dbus.MakeVariant(uint8(80))}, false)
	f.Add(bluetoothtest.Dev2, bluez.Device, bluetoothtest.DeviceProps("AA:BB:CC:DD:EE:02", "Speaker", bluetoothtest.HCI0), false)
	return f
}

func TestNewRegistersTheAgent(t *testing.T) {
	f := bluetoothtest.Start(t)
	startService(t, f)
	at, capability, isDefault := f.Registration()
	if at != agentPath {
		t.Errorf("agent path = %q, want %q", at, agentPath)
	}
	if capability != "DisplayYesNo" {
		t.Errorf("capability = %q, want DisplayYesNo", capability)
	}
	if !isDefault {
		t.Error("the agent did not request default-agent status")
	}
}

func TestAnOwnAgentLeavesTheDefaultAndAnswersItsOwnPairing(t *testing.T) {
	f := populated(t)
	s, err := New(t.Context(), f.Bus.Conn(t), OwnAgent)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	at, capability, isDefault := f.Registration()
	if at != agentPath || capability != "DisplayYesNo" {
		t.Errorf("registered at %q with %q, want %q with DisplayYesNo", at, capability, agentPath)
	}
	if isDefault {
		t.Error("an own agent asked to be BlueZ's default agent")
	}
	f.SetPairMode(bluetoothtest.Dev2, "confirm")
	paired := make(chan error, 1)
	go func() { paired <- s.Device(bluetoothtest.Dev2).Pair(context.Background()) }()
	if _, ok := waitPairing(t, s).(RequestConfirmation); !ok {
		t.Fatalf("pairing = %#v, want a confirmation", s.State().Pairing)
	}
	if err := s.ProvideConfirmation(true); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, paired, "the pairing to finish"); err != nil {
		t.Fatalf("Pair: %v", err)
	}
}

func TestWithoutAnAgentTheDefaultOneAnswersThePairing(t *testing.T) {
	f := populated(t)
	desktop := startService(t, f)
	s, err := New(t.Context(), f.Bus.Conn(t), NoAgent)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	f.SetPairMode(bluetoothtest.Dev2, "confirm")
	paired := make(chan error, 1)
	go func() { paired <- s.Device(bluetoothtest.Dev2).Pair(context.Background()) }()
	waitPairing(t, desktop)
	if asked := s.State().Pairing; asked != nil {
		t.Errorf("the service without an agent was asked %#v", asked)
	}
	if err := desktop.ProvideConfirmation(true); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, paired, "the pairing to finish"); err != nil {
		t.Fatalf("Pair: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, _, isDefault := f.Registration(); !isDefault {
		t.Error("closing it took the default agent away")
	}
}

func TestNewFailsWhenRegistrationIsRefused(t *testing.T) {
	f := bluetoothtest.Start(t)
	f.RejectRegister()
	if s, err := New(t.Context(), f.Bus.Conn(t), DefaultAgent); err == nil {
		_ = s.Close()
		t.Fatal("refused RegisterAgent: want an error, got a service")
	}
}

func TestNewFailsWithoutBlueZ(t *testing.T) {
	f := bluetoothtest.Start(t)
	// A bus with no org.bluez owner: registration cannot happen.
	_ = f.Conn.Close()
	if s, err := New(t.Context(), f.Bus.Conn(t), DefaultAgent); err == nil {
		_ = s.Close()
		t.Fatal("no BlueZ: want an error, got a service")
	}
}

func TestDiscoveryReadsTheTree(t *testing.T) {
	f := populated(t)
	st := startService(t, f).State()
	if len(st.Adapters) != 2 || len(st.Devices) != 2 {
		t.Fatalf("adapters %d devices %d, want 2 and 2", len(st.Adapters), len(st.Devices))
	}
	// The powered adapter wins over the first.
	if st.Primary == nil || st.Primary.Path != bluetoothtest.HCI1 {
		t.Fatalf("primary = %+v, want hci1", st.Primary)
	}
	if !st.Available || !st.Enabled {
		t.Errorf("available %v enabled %v, want both", st.Available, st.Enabled)
	}
	if len(st.Connected) != 1 || st.Connected[0] != "AA:BB:CC:DD:EE:01" {
		t.Errorf("connected = %v, want the headset's address", st.Connected)
	}
	a := st.Adapters[0]
	if a.PowerState != PowerOff || a.DiscoverableTimeout != 180 || a.Modalias == nil ||
		len(a.Roles) != 2 || a.Roles[1] != RolePeripheral || a.Version != 12 {
		t.Errorf("adapter decode = %+v", a)
	}
	d, ok := st.Device(bluetoothtest.Dev1)
	if !ok {
		t.Fatal("headset missing")
	}
	if d.BatteryPercentage == nil || *d.BatteryPercentage != 80 {
		t.Errorf("battery = %v, want 80", d.BatteryPercentage)
	}
	if d.RSSI == nil || *d.RSSI != -60 || d.Icon == nil || *d.Icon != "audio-headphones" ||
		d.Adapter != bluetoothtest.HCI0 || string(d.ManufacturerData[76]) != "\x01\x02" {
		t.Errorf("device decode = %+v", d)
	}
	if other, _ := st.Device(bluetoothtest.Dev2); other.BatteryPercentage != nil {
		t.Errorf("speaker battery = %v, want none", *other.BatteryPercentage)
	}
	snap := st.Snapshot()
	if !snap.Available || !snap.Enabled || len(snap.Connected) != 1 || snap.Connected[0] != "Headset" {
		t.Errorf("snapshot = %+v", snap)
	}
}

func TestNoAdapterIsUnavailable(t *testing.T) {
	f := bluetoothtest.Start(t)
	s := startService(t, f)
	st := s.State()
	if st.Available || st.Enabled || st.Primary != nil {
		t.Fatalf("empty tree state = %+v", st)
	}
	var noPrimary *NoPrimaryAdapterError
	if err := s.Enable(context.Background()); !errors.As(err, &noPrimary) || noPrimary.Operation != "enable bluetooth" {
		t.Errorf("Enable = %v, want NoPrimaryAdapterError", err)
	}
	if err := s.StartTimedDiscovery(context.Background(), time.Second); !errors.As(err, &noPrimary) {
		t.Errorf("StartTimedDiscovery = %v, want NoPrimaryAdapterError", err)
	}
}

func TestMonitoringFollowsDevices(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	ticks, stop := s.Subscribe()
	defer stop()

	f.Add("/org/bluez/hci0/dev_AA_BB_CC_DD_EE_03", bluez.Device, bluetoothtest.DeviceProps("AA:BB:CC:DD:EE:03", "Mouse", bluetoothtest.HCI0), true)
	waittest.Until(t, func() bool { return len(s.State().Devices) == 3 }, "the added device")
	waittest.For(t, ticks, "the added device to tick subscribers")

	f.Update(bluetoothtest.Dev2, bluez.Device, map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)})
	waittest.Until(t, func() bool { return len(s.State().Connected) == 2 }, "the connection")

	// RSSI invalidated: the device left range.
	f.Update(bluetoothtest.Dev2, bluez.Device, map[string]dbus.Variant{}, "RSSI")
	waittest.Until(t, func() bool {
		d, _ := s.State().Device(bluetoothtest.Dev2)
		return d.RSSI == nil
	}, "the invalidated RSSI")

	f.Update(bluetoothtest.Dev1, bluez.Battery, map[string]dbus.Variant{"Percentage": dbus.MakeVariant(uint8(42))})
	waittest.Until(t, func() bool {
		d, _ := s.State().Device(bluetoothtest.Dev1)
		return d.BatteryPercentage != nil && *d.BatteryPercentage == 42
	}, "the battery change")
	f.Remove(bluetoothtest.Dev1, bluez.Battery)
	waittest.Until(t, func() bool {
		d, ok := s.State().Device(bluetoothtest.Dev1)
		return ok && d.BatteryPercentage == nil
	}, "the battery removal")
	f.Add(bluetoothtest.Dev1, bluez.Battery, map[string]dbus.Variant{"Percentage": dbus.MakeVariant(uint8(7))}, true)
	waittest.Until(t, func() bool {
		d, _ := s.State().Device(bluetoothtest.Dev1)
		return d.BatteryPercentage != nil && *d.BatteryPercentage == 7
	}, "the battery re-add")

	f.Remove(bluetoothtest.Dev1, bluez.Device, bluez.Battery)
	waittest.Until(t, func() bool {
		_, ok := s.State().Device(bluetoothtest.Dev1)
		return !ok
	}, "the removed device")
	if got := s.State().Connected; len(got) != 1 || got[0] != "AA:BB:CC:DD:EE:02" {
		t.Errorf("connected after removal = %v, want only the speaker", got)
	}
}

// Only BlueZ, and only about its own tree, changes the model: another
// connection's word in BlueZ's name is ignored even on a connection
// whose other rules let it in, as is an object BlueZ announces outside
// /org/bluez.
func TestMonitoringIgnoresForeignSignals(t *testing.T) {
	f := populated(t)
	conn := f.Bus.Conn(t)
	for _, iface := range []string{dbusx.ObjectManagerInterface, dbusx.PropertiesInterface, bluez.Device} {
		if err := conn.AddMatchSignal(dbus.WithMatchInterface(iface)); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(t.Context(), conn, DefaultAgent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	events, stop := s.Disconnected(bluetoothtest.Dev2)
	defer stop()
	impostor := f.Bus.Conn(t)
	for _, emit := range []func() error{
		func() error {
			return impostor.Emit(bluez.ObjectManager, dbusx.ObjectManagerInterface+".InterfacesAdded", dbus.ObjectPath("/org/bluez/hci0/dev_FAKE"),
				map[string]map[string]dbus.Variant{bluez.Device: bluetoothtest.DeviceProps("FF:FF:FF:FF:FF:FF", "Fake", bluetoothtest.HCI0)})
		},
		func() error {
			return impostor.Emit(bluetoothtest.Dev2, dbusx.PropertiesChanged.Name(), bluez.Device, map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)}, []string{})
		},
		func() error {
			return impostor.Emit(bluez.ObjectManager, dbusx.ObjectManagerInterface+".InterfacesRemoved", bluetoothtest.Dev1, []string{bluez.Device})
		},
		func() error {
			return impostor.Emit(bluetoothtest.Dev2, bluez.Device+".Disconnected", "org.bluez.Reason.Remote", "gone")
		},
		func() error { return impostor.BusObject().Call("org.freedesktop.DBus.GetId", 0).Err },
	} {
		if err := emit(); err != nil {
			t.Fatal(err)
		}
	}
	f.Emit(bluez.ObjectManager, dbusx.ObjectManagerInterface+".InterfacesAdded", dbus.ObjectPath("/org/freedesktop/UDisks2/drives/a"),
		map[string]map[string]dbus.Variant{bluez.Device: bluetoothtest.DeviceProps("FF:FF:FF:FF:FF:FE", "Elsewhere", bluetoothtest.HCI0)})
	f.Update(bluetoothtest.Dev2, bluez.Device, map[string]dbus.Variant{"Alias": dbus.MakeVariant("Renamed")})
	waittest.Until(t, func() bool {
		d, _ := s.State().Device(bluetoothtest.Dev2)
		return d.Alias == "Renamed"
	}, "the real change")
	st := s.State()
	if len(st.Devices) != 2 {
		t.Errorf("devices = %+v, want the headset and the speaker alone", st.Devices)
	}
	if d, _ := st.Device(bluetoothtest.Dev2); d.Connected {
		t.Error("the impostor's property change was applied")
	}
	select {
	case ev := <-events:
		t.Errorf("the impostor's Disconnected was streamed: %+v", ev)
	default:
	}
	f.Update("/org/bluez/hci0/dev_UNKNOWN", bluez.Device, map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)})
	f.Update(bluetoothtest.Dev2, bluez.Device, map[string]dbus.Variant{"Alias": dbus.MakeVariant("Again")})
	waittest.Until(t, func() bool {
		d, _ := s.State().Device(bluetoothtest.Dev2)
		return d.Alias == "Again"
	}, "the second change")
	if len(s.State().Devices) != 2 {
		t.Error("an unknown path's change created a device")
	}
}

func TestPrimaryAdapterFollowsTheAdapterList(t *testing.T) {
	f := bluetoothtest.Start(t)
	f.Add(bluetoothtest.HCI0, bluez.Adapter, bluetoothtest.AdapterProps("00:00:00:00:00:00", false), false)
	s := startService(t, f)
	// One unpowered adapter: it is primary (the first), but disabled.
	st := s.State()
	if st.Primary == nil || st.Primary.Path != bluetoothtest.HCI0 || st.Enabled {
		t.Fatalf("state = %+v", st)
	}
	// A powered adapter appears: the primary selection prefers it.
	f.Add(bluetoothtest.HCI1, bluez.Adapter, bluetoothtest.AdapterProps("00:00:00:00:00:01", true), true)
	waittest.Until(t, func() bool {
		p := s.State().Primary
		return p != nil && p.Path == bluetoothtest.HCI1
	}, "the powered adapter as primary")
	if !s.State().Enabled {
		t.Error("enabled follows the primary's Powered")
	}
	// Powering hci0 does not move the primary (only list changes do).
	f.Update(bluetoothtest.HCI0, bluez.Adapter, map[string]dbus.Variant{"Powered": dbus.MakeVariant(true)})
	f.Update(bluetoothtest.HCI1, bluez.Adapter, map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)})
	waittest.Until(t, func() bool { return !s.State().Enabled }, "hci1 powered off")
	if p := s.State().Primary; p == nil || p.Path != bluetoothtest.HCI1 {
		t.Errorf("primary moved on a power change: %+v", p)
	}
	// The primary goes away: the remaining adapter takes over.
	f.Remove(bluetoothtest.HCI1, bluez.Adapter)
	waittest.Until(t, func() bool {
		p := s.State().Primary
		return p != nil && p.Path == bluetoothtest.HCI0
	}, "hci0 as primary")
	f.Remove(bluetoothtest.HCI0, bluez.Adapter)
	waittest.Until(t, func() bool { return !s.State().Available }, "no adapter")
}

func TestSelectPrimary(t *testing.T) {
	off := &Adapter{Path: bluetoothtest.HCI0}
	on := &Adapter{Path: bluetoothtest.HCI1, Powered: true}
	cases := []struct {
		name     string
		current  dbus.ObjectPath
		adapters []*Adapter
		want     dbus.ObjectPath
	}{
		{"empty", bluetoothtest.HCI0, nil, ""},
		{"no current picks powered", "", []*Adapter{off, on}, bluetoothtest.HCI1},
		{"no current no powered picks first", "", []*Adapter{off}, bluetoothtest.HCI0},
		{"gone current picks best", "/org/bluez/hci9", []*Adapter{off, on}, bluetoothtest.HCI1},
		{"powered current stays", bluetoothtest.HCI1, []*Adapter{off, on}, bluetoothtest.HCI1},
		{"unpowered current yields to powered", bluetoothtest.HCI0, []*Adapter{off, on}, bluetoothtest.HCI1},
		{"unpowered current stays alone", bluetoothtest.HCI0, []*Adapter{off}, bluetoothtest.HCI0},
	}
	for _, c := range cases {
		if got := selectPrimary(c.current, c.adapters); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAdapterControls(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	ctx := context.Background()

	if err := s.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	waittest.Until(t, func() bool { return !s.State().Enabled }, "powered off")
	if err := s.Enable(ctx); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	waittest.Until(t, func() bool { return s.State().Enabled }, "powered on")

	a := s.Adapter(bluetoothtest.HCI1)
	for name, set := range map[string]func() error{
		"Discoverable":        func() error { return a.SetDiscoverable(ctx, true) },
		"DiscoverableTimeout": func() error { return a.SetDiscoverableTimeout(ctx, 60) },
		"Pairable":            func() error { return a.SetPairable(ctx, false) },
		"PairableTimeout":     func() error { return a.SetPairableTimeout(ctx, 30) },
		"Alias":               func() error { return a.SetAlias(ctx, "desk") },
		"Connectable":         func() error { return a.SetConnectable(ctx, false) },
	} {
		if err := set(); err != nil {
			t.Errorf("set %s: %v", name, err)
		}
	}
	waittest.Until(t, func() bool {
		p := s.State().Primary
		return p.Discoverable && p.DiscoverableTimeout == 60 && !p.Pairable &&
			p.PairableTimeout == 30 && p.Alias == "desk" && !p.Connectable
	}, "the adapter settings")

	rssi := int16(-70)
	transport := TransportLE
	if err := a.SetDiscoveryFilter(ctx, DiscoveryFilterOptions{RSSI: &rssi, Transport: &transport}); err != nil {
		t.Fatalf("SetDiscoveryFilter: %v", err)
	}
	if got := f.LastFilter(); len(got) != 2 || got["RSSI"].Value() != int16(-70) || got["Transport"].Value() != "le" {
		t.Errorf("filter on the wire = %v", got)
	}
	filters, err := a.DiscoveryFilters(ctx)
	if err != nil || len(filters) == 0 {
		t.Errorf("DiscoveryFilters = %v, %v", filters, err)
	}
	path, err := a.ConnectDevice(ctx, map[string]dbus.Variant{"Address": dbus.MakeVariant("AA:BB:CC:DD:EE:01")})
	if err != nil || path != bluetoothtest.Dev1 {
		t.Errorf("ConnectDevice = %q, %v", path, err)
	}
}

func TestAdapterControlErrors(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	ctx := context.Background()
	// Stopping a discovery that never started is BlueZ's error, wrapped.
	err := s.StopDiscovery(ctx)
	var opErr *OperationError
	if !errors.As(err, &opErr) || opErr.Operation != "stop discovery" || bluetoothtest.ErrorName(err) != "org.bluez.Error.Failed" {
		t.Errorf("StopDiscovery = %v, want the wrapped org.bluez.Error.Failed", err)
	}
	// A failing Powered write surfaces instead of passing silently.
	f.FailOn(bluez.Adapter+".Set.Powered "+string(bluetoothtest.HCI1), dbus.NewError("org.bluez.Error.Blocked", []any{"rfkill"}))
	if err := s.Enable(ctx); bluetoothtest.ErrorName(err) != "org.bluez.Error.Blocked" {
		t.Errorf("Enable = %v, want org.bluez.Error.Blocked", err)
	}
	// A read-only property cannot be written.
	if err := s.Adapter(bluetoothtest.HCI1).set(ctx, "set address", "Address", "x"); err == nil {
		t.Error("read-only Address write: want an error")
	}
}

func TestTimedDiscoveryStopsItself(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	if err := s.StartTimedDiscovery(context.Background(), 50*time.Millisecond); err != nil {
		t.Fatalf("StartTimedDiscovery: %v", err)
	}
	waittest.Until(t, func() bool { return s.State().Primary.Discovering }, "discovering")
	if !s.State().Snapshot().Discovering {
		t.Error("snapshot does not report discovery")
	}
	waittest.Until(t, func() bool { return !s.State().Primary.Discovering }, "the timed stop")
	if !f.Called("StopDiscovery " + string(bluetoothtest.HCI1)) {
		t.Error("the timer did not stop the primary adapter's session")
	}
}

// Powering the adapter off ends its scan, so the timer finds nothing
// to stop and asks BlueZ for nothing (which would answer NotReady).
func TestTimedDiscoveryEndedEarlyIsNotStopped(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	scan := 80 * time.Millisecond
	if err := s.StartTimedDiscovery(context.Background(), scan); err != nil {
		t.Fatalf("StartTimedDiscovery: %v", err)
	}
	waittest.Until(t, func() bool { return s.State().Primary.Discovering }, "discovering")
	f.Update(bluetoothtest.HCI1, bluez.Adapter, map[string]dbus.Variant{"Powered": dbus.MakeVariant(false), "Discovering": dbus.MakeVariant(false)})
	waittest.Until(t, func() bool { return !s.State().Primary.Discovering }, "the scan ending")
	time.Sleep(scan + quietWindow)
	if f.Called("StopDiscovery " + string(bluetoothtest.HCI1)) {
		t.Error("the timer stopped a scan that had already ended")
	}
}

func TestStartDiscoveryFailureSkipsTheTimer(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	f.FailOn("StartDiscovery "+string(bluetoothtest.HCI1), dbus.NewError("org.bluez.Error.NotReady", []any{"Resource Not Ready"}))
	scan := 20 * time.Millisecond
	if err := s.StartTimedDiscovery(context.Background(), scan); bluetoothtest.ErrorName(err) != "org.bluez.Error.NotReady" {
		t.Fatalf("StartTimedDiscovery = %v, want NotReady", err)
	}
	time.Sleep(scan + quietWindow)
	if f.Called("StopDiscovery " + string(bluetoothtest.HCI1)) {
		t.Error("a failed start still scheduled a stop")
	}
}

func TestDeviceControls(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	ctx := context.Background()

	if err := s.Connect(ctx, bluetoothtest.Dev2); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waittest.Until(t, func() bool { d, _ := s.State().Device(bluetoothtest.Dev2); return d.Connected }, "connected")

	events, stop := s.Disconnected(bluetoothtest.Dev2)
	defer stop()
	if err := s.Disconnect(ctx, bluetoothtest.Dev2); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if ev := waittest.For(t, events, "the Disconnected event"); ev.Reason != DisconnectLocal || ev.Message == "" {
		t.Errorf("disconnected event = %+v", ev)
	}
	waittest.Until(t, func() bool { d, _ := s.State().Device(bluetoothtest.Dev2); return !d.Connected }, "disconnected")

	if err := s.SetTrusted(ctx, bluetoothtest.Dev2, true); err != nil {
		t.Fatalf("trust: %v", err)
	}
	waittest.Until(t, func() bool { d, _ := s.State().Device(bluetoothtest.Dev2); return d.Trusted }, "trusted")
	if err := s.SetTrusted(ctx, bluetoothtest.Dev2, false); err != nil {
		t.Fatalf("untrust: %v", err)
	}
	waittest.Until(t, func() bool { d, _ := s.State().Device(bluetoothtest.Dev2); return !d.Trusted }, "untrusted")

	d := s.Device(bluetoothtest.Dev2)
	for name, run := range map[string]func() error{
		"blocked":  func() error { return d.SetBlocked(ctx, true) },
		"wake":     func() error { return d.SetWakeAllowed(ctx, true) },
		"alias":    func() error { return d.SetAlias(ctx, "Kitchen") },
		"bearer":   func() error { return d.SetPreferredBearer(ctx, BearerLE) },
		"profile":  func() error { return d.ConnectProfile(ctx, "0000110b-0000-1000-8000-00805f9b34fb") },
		"unprofil": func() error { return d.DisconnectProfile(ctx, "0000110b-0000-1000-8000-00805f9b34fb") },
		"cancel":   func() error { return d.CancelPairing(ctx) },
	} {
		if err := run(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	waittest.Until(t, func() bool {
		d, _ := s.State().Device(bluetoothtest.Dev2)
		return d.Blocked && d.WakeAllowed && d.Alias == "Kitchen" && d.PreferredBearer != nil && *d.PreferredBearer == BearerLE
	}, "the device settings")
	for _, call := range []string{
		"ConnectProfile 0000110b-0000-1000-8000-00805f9b34fb " + string(bluetoothtest.Dev2),
		"DisconnectProfile 0000110b-0000-1000-8000-00805f9b34fb " + string(bluetoothtest.Dev2),
		"CancelPairing " + string(bluetoothtest.Dev2),
	} {
		if !f.Called(call) {
			t.Errorf("BlueZ did not see %q", call)
		}
	}
	if records, err := d.ServiceRecords(ctx); err != nil || len(records) != 1 {
		t.Errorf("ServiceRecords = %v, %v", records, err)
	}

	if err := s.Forget(ctx, bluetoothtest.Dev2); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	if !f.Called("RemoveDevice " + string(bluetoothtest.Dev2)) {
		t.Error("Forget did not go through the device's adapter")
	}
	waittest.Until(t, func() bool { _, ok := s.State().Device(bluetoothtest.Dev2); return !ok }, "forgotten")
}

func TestDeviceControlErrors(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	ctx := context.Background()
	f.FailOn("Connect "+string(bluetoothtest.Dev2), dbus.NewError("org.bluez.Error.Failed", []any{"br-connection-page-timeout"}))
	err := s.Connect(ctx, bluetoothtest.Dev2)
	var opErr *OperationError
	if !errors.As(err, &opErr) || opErr.Operation != "connect" || bluetoothtest.ErrorName(err) != "org.bluez.Error.Failed" {
		t.Errorf("Connect = %v, want the wrapped BlueZ failure", err)
	}
	if d, _ := s.State().Device(bluetoothtest.Dev2); d.Connected {
		t.Error("a failed connect reads as connected")
	}
	// Forgetting a device BlueZ does not know fails at the property read.
	if err := s.Forget(ctx, "/org/bluez/hci0/dev_GONE"); err == nil {
		t.Error("forget of an unknown device: want an error")
	}
	// Disconnected streams only the device asked for.
	events, stop := s.Disconnected(bluetoothtest.Dev1)
	defer stop()
	if err := s.Disconnect(ctx, bluetoothtest.Dev2); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-events:
		t.Errorf("dev1's stream got dev2's event %+v", ev)
	case <-time.After(quietWindow):
	}
}

func TestCloseEndsSubscriptions(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	ticks, _ := s.Subscribe()
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	closed := make(chan struct{})
	go func() {
		for range ticks {
		}
		close(closed)
	}()
	waittest.For(t, closed, "Close to end the subscription")
	if err := s.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
}

// The service keeps none of the descriptors BlueZ's signals carry: an
// object's properties and the properties it is added with are closed
// once applied.
func TestTheServiceClosesTheDescriptorsOfTheSignalsItReads(t *testing.T) {
	f := populated(t)
	s := startService(t, f)
	changed := dbustest.NewPipe(t)
	f.Update(bluetoothtest.Dev1, bluez.Device, map[string]dbus.Variant{"Handed": dbus.MakeVariant(changed.Write)})
	changed.RequireEveryCopyClosed(t)
	added := dbustest.NewPipe(t)
	props := bluetoothtest.DeviceProps("AA:BB:CC:DD:EE:03", "Keyboard", bluetoothtest.HCI0)
	props["Handed"] = dbus.MakeVariant(added.Write)
	f.Add("/org/bluez/hci0/dev_AA_BB_CC_DD_EE_03", bluez.Device, props, true)
	waittest.Until(t, func() bool {
		_, ok := s.State().Device("/org/bluez/hci0/dev_AA_BB_CC_DD_EE_03")
		return ok
	}, "the added keyboard")
	added.RequireEveryCopyClosed(t)
}

// stalledAgentManager is a BlueZ that takes RegisterAgent and never
// answers it, as a bluetoothd still starting does.
type stalledAgentManager struct {
	asked   chan<- struct{}
	release <-chan struct{}
}

func (m stalledAgentManager) RegisterAgent(dbus.ObjectPath, string) *dbus.Error {
	m.asked <- struct{}{}
	<-m.release
	return nil
}

// A start BlueZ never answers ends with the context it was given, with
// that context's error, rather than waiting on BlueZ.
func TestNewEndsWithItsContextWhenBlueZNeverAnswers(t *testing.T) {
	bus := dbustest.Start(t)
	owner := bus.Conn(t)
	if reply, err := owner.RequestName(BusName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own org.bluez: %v %v", reply, err)
	}
	asked, release := make(chan struct{}, 1), make(chan struct{})
	t.Cleanup(func() { close(release) })
	if err := owner.Export(stalledAgentManager{asked, release}, bluez.Root, bluez.AgentManager); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan error, 1)
	go func() {
		s, err := New(ctx, bus.Conn(t), DefaultAgent)
		if err == nil {
			_ = s.Close()
		}
		started <- err
	}()
	waittest.For(t, asked, "BlueZ to be asked to register the agent")
	cancel()
	if err := waittest.For(t, started, "the start to end with its context"); !errors.Is(err, context.Canceled) {
		t.Fatalf("a start BlueZ never answered = %v, want the context's end", err)
	}
}
