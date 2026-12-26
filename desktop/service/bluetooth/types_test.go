package bluetooth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/bluetooth/internal/bluez"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestAddressType(t *testing.T) {
	for _, s := range []string{"random", "Random", "RANDOM"} {
		if ParseAddressType(s) != AddressRandom {
			t.Errorf("%q: want random", s)
		}
	}
	for _, s := range []string{"public", "unknown", ""} {
		if ParseAddressType(s) != AddressPublic {
			t.Errorf("%q: want public", s)
		}
	}
	if AddressRandom.String() != "random" || AddressPublic.String() != "public" {
		t.Error("address type spelling")
	}
}

func TestPowerState(t *testing.T) {
	for s, want := range map[string]PowerState{
		"on": PowerOn, "off": PowerOff, "off-enabling": PowerOffToOn,
		"on-disabling": PowerOnToOff, "off-blocked": PowerOffBlocked,
	} {
		if got := ParsePowerState(s); got != want || got.String() != s {
			t.Errorf("%q: got %v (%q)", s, got, got.String())
		}
	}
	for _, s := range []string{"unknown", ""} {
		if ParsePowerState(s) != PowerOff {
			t.Errorf("%q: want off", s)
		}
	}
}

func TestAdapterRole(t *testing.T) {
	for s, want := range map[string]AdapterRole{
		"central": RoleCentral, "peripheral": RolePeripheral, "central-peripheral": RoleCentralPeripheral,
	} {
		if got := ParseAdapterRole(s); got != want || got.String() != s {
			t.Errorf("%q: got %v", s, got)
		}
	}
	if ParseAdapterRole("unknown") != RoleCentral || ParseAdapterRole("") != RoleCentral {
		t.Error("unknown roles read as central")
	}
}

func TestDiscoveryTransport(t *testing.T) {
	for s, want := range map[string]DiscoveryTransport{
		"auto": TransportAuto, "Auto": TransportAuto, "bredr": TransportBrEdr,
		"BREDR": TransportBrEdr, "le": TransportLE, "LE": TransportLE,
	} {
		if ParseDiscoveryTransport(s) != want {
			t.Errorf("%q: want %v", s, want)
		}
	}
	if ParseDiscoveryTransport("unknown") != TransportAuto || ParseDiscoveryTransport("") != TransportAuto {
		t.Error("unknown transports read as auto")
	}
}

func TestDiscoveryFilter(t *testing.T) {
	if f := (DiscoveryFilterOptions{}).Filter(); len(f) != 0 {
		t.Errorf("empty options = %v, want an empty filter", f)
	}
	rssi := int16(-70)
	if f := (DiscoveryFilterOptions{RSSI: &rssi}).Filter(); len(f) != 1 || f["RSSI"].Value() != int16(-70) {
		t.Errorf("rssi only = %v", f)
	}
	pathloss, le, yes, no, pattern := uint16(10), TransportLE, true, false, "dev"
	all := DiscoveryFilterOptions{
		UUIDs: []string{"0000110a-0000-1000-8000-00805f9b34fb"}, RSSI: &rssi, Pathloss: &pathloss,
		Transport: &le, DuplicateData: &yes, Discoverable: &no, Pattern: &pattern, AutoConnect: &yes,
	}.Filter()
	if len(all) != 8 {
		t.Fatalf("all options = %d keys, want 8", len(all))
	}
	for _, key := range []string{"UUIDs", "RSSI", "Pathloss", "Transport", "DuplicateData", "Discoverable", "Pattern", "AutoConnect"} {
		if _, ok := all[key]; !ok {
			t.Errorf("missing %s", key)
		}
	}
	if all["Transport"].Value() != "le" {
		t.Errorf("transport = %v, want the BlueZ spelling", all["Transport"].Value())
	}
}

func TestPreferredBearer(t *testing.T) {
	for s, want := range map[string]PreferredBearer{
		"last-used": BearerLastUsed, "bredr": BearerBrEdr, "le": BearerLE, "last-seen": BearerLastSeen,
	} {
		if got := ParsePreferredBearer(s); got != want || got.String() != s {
			t.Errorf("%q: got %v", s, got)
		}
	}
	if ParsePreferredBearer("unknown") != BearerLastUsed {
		t.Error("unknown bearer reads as last-used")
	}
}

func TestDisconnectReason(t *testing.T) {
	for s, want := range map[string]DisconnectReason{
		bluez.ReasonTimeout:        DisconnectTimeout,
		bluez.ReasonLocal:          DisconnectLocal,
		bluez.ReasonRemote:         DisconnectRemote,
		bluez.ReasonAuthentication: DisconnectAuthentication,
		bluez.ReasonSuspend:        DisconnectSuspend,
	} {
		if ParseDisconnectReason(s) != want {
			t.Errorf("%q: want %v", s, want)
		}
	}
	if r := ParseDisconnectReason("unknown"); r != DisconnectUnknown || r.String() != "Unknown" {
		t.Errorf("unknown reason = %v", r)
	}
	if DisconnectTimeout.String() != "Connection timeout" {
		t.Error("reason text")
	}
}

func TestAgentCapability(t *testing.T) {
	for _, s := range []string{"DisplayYesNo", "DisplayOnly", "KeyboardOnly", "KeyboardDisplay", "NoInputNoOutput"} {
		if got := ParseAgentCapability(s).String(); got != s {
			t.Errorf("%q round-trips to %q", s, got)
		}
	}
	for _, s := range []string{"", "unknown", "invalid"} {
		if ParseAgentCapability(s) != CapabilityKeyboardDisplay {
			t.Errorf("%q: want KeyboardDisplay", s)
		}
	}
}

func TestApplyDeviceSkipsWrongTypes(t *testing.T) {
	d := Device{Alias: "kept"}
	// BlueZ never sends these shapes; a malformed value leaves the
	// field alone rather than zeroing it.
	err := applyDevice(&d, map[string]dbus.Variant{
		"Alias":     dbus.MakeVariant(uint32(5)),
		"Connected": dbus.MakeVariant("yes"),
		"RSSI":      dbus.MakeVariant("loud"),
	}, nil)
	if d.Alias != "kept" || d.Connected || d.RSSI != nil {
		t.Errorf("malformed values applied: %+v", d)
	}
	for _, name := range []string{"Alias", "Connected", "RSSI"} {
		if err == nil || !strings.Contains(err.Error(), name+": ") {
			t.Errorf("the error does not name %s: %v", name, err)
		}
	}
	rank := uint8(2)
	err = applyDevice(&d, map[string]dbus.Variant{
		"Sets": dbus.MakeVariant(map[dbus.ObjectPath]map[string]dbus.Variant{
			"/org/bluez/set_3": {},
			"/org/bluez/set_1": {"Rank": dbus.MakeVariant(rank)},
			"/org/bluez/set_4": {},
			"/org/bluez/set_2": {},
		}),
		"AdvertisingData":  dbus.MakeVariant(map[uint8]dbus.Variant{0x16: dbus.MakeVariant([]byte{9})}),
		"ServiceData":      dbus.MakeVariant(map[string]dbus.Variant{"u": dbus.MakeVariant([]byte{1}), "bad": dbus.MakeVariant(3)}),
		"PreferredBearer":  dbus.MakeVariant("le"),
		"AdvertisingFlags": dbus.MakeVariant([]byte{6}),
	}, nil)
	if len(d.Sets) != 4 || d.Sets[0].Rank == nil || *d.Sets[0].Rank != 2 || d.Sets[1].Rank != nil ||
		!slices.IsSortedFunc(d.Sets, func(a, b DeviceSet) int { return strings.Compare(string(a.Path), string(b.Path)) }) {
		t.Errorf("sets = %+v, want the four by path, the first alone ranked", d.Sets)
	}
	if string(d.AdvertisingData[0x16]) != "\x09" || len(d.ServiceData) != 1 || d.PreferredBearer == nil || *d.PreferredBearer != BearerLE {
		t.Errorf("maps = %+v", d)
	}
	if err == nil || !strings.Contains(err.Error(), "ServiceData[bad]") {
		t.Errorf("the error does not name the bad ServiceData: %v", err)
	}
	if err := applyDevice(&d, nil, []string{"PreferredBearer", "ServiceData"}); err != nil {
		t.Error(err)
	}
	if d.PreferredBearer != nil || d.ServiceData != nil {
		t.Error("invalidated properties survived")
	}
}

func TestApplyAdapterEmptyModaliasIsNone(t *testing.T) {
	a := Adapter{}
	if err := applyAdapter(&a, map[string]dbus.Variant{"Modalias": dbus.MakeVariant("usb:x")}, nil); err != nil {
		t.Error(err)
	}
	if a.Modalias == nil {
		t.Fatal("modalias not set")
	}
	if err := applyAdapter(&a, map[string]dbus.Variant{"Modalias": dbus.MakeVariant("")}, nil); err != nil {
		t.Error(err)
	}
	if a.Modalias != nil {
		t.Error("an empty modalias reads as set")
	}
}

func TestDisplayName(t *testing.T) {
	name := "Name"
	if (Device{Alias: "Alias", Name: &name}).DisplayName() != "Alias" {
		t.Error("alias wins")
	}
	if (Device{Name: &name}).DisplayName() != "Name" {
		t.Error("name is the fallback")
	}
	if (Device{}).DisplayName() != "" {
		t.Error("nothing to show is empty")
	}
}

func TestFailureOfReadsBlueZsErrors(t *testing.T) {
	for name, want := range map[string]Failure{
		bluez.ErrAuthenticationRejected:  FailureAuthenticationRejected,
		bluez.ErrAuthenticationCanceled:  FailureAuthenticationCanceled,
		bluez.ErrAuthenticationFailed:    FailureAuthentication,
		bluez.ErrAuthenticationTimeout:   FailureAuthenticationTimeout,
		bluez.ErrConnectionAttemptFailed: FailureUnreachable,
		bluez.ErrInProgress:              FailureBusy,
		bluez.ErrNotReady:                FailureNotReady,
		bluez.ErrAlreadyExists:           FailureExists,
		bluez.ErrDoesNotExist:            FailureGone,
		bluez.ErrFailed:                  FailureOther,
		bluez.ErrRejected:                FailureOther,
	} {
		if got := FailureOf(&OperationError{Operation: "pair", Err: dbus.Error{Name: name}}); got != want {
			t.Errorf("FailureOf(%s) = %d, want %d", name, got, want)
		}
	}
	for _, err := range []error{nil, errors.New(bluez.ErrNotReady)} {
		if got := FailureOf(err); got != FailureOther {
			t.Errorf("FailureOf(%v) = %d, want %d", err, got, FailureOther)
		}
	}
}
