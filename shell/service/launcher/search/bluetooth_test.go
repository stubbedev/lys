package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// fakeBluetooth is the paired devices, recording what was asked.
type fakeBluetooth struct {
	mu      sync.Mutex
	devices []BluetoothDevice
	calls   []string
}

func (f *fakeBluetooth) Devices() []BluetoothDevice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.devices)
}

func (f *fakeBluetooth) do(what, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.devices, func(d BluetoothDevice) bool { return d.Key == key }) {
		return ErrBluetoothGone
	}
	f.calls = append(f.calls, what+" "+key)
	return nil
}

func (f *fakeBluetooth) Connect(_ context.Context, key string) error { return f.do("connect", key) }
func (f *fakeBluetooth) Disconnect(_ context.Context, key string) error {
	return f.do("disconnect", key)
}
func (f *fakeBluetooth) Forget(_ context.Context, key string) error { return f.do("forget", key) }
func (f *fakeBluetooth) SetTrusted(_ context.Context, key string, trusted bool) error {
	if trusted {
		return f.do("trust", key)
	}
	return f.do("untrust", key)
}

var (
	budsDevice     = BluetoothDevice{Key: "/buds", Name: "Buds", Kind: "Headphones", Battery: "Battery 70%", Icon: symbolic.Headphones, Connected: true, Trusted: true}
	keyboardDevice = BluetoothDevice{Key: "/kbd", Name: "Keyboard", Kind: "Keyboard", Icon: symbolic.Keyboard}
)

func TestThePairedDevicesShowTheirBatteryAndConnectOrDisconnect(t *testing.T) {
	f := &fakeBluetooth{devices: []BluetoothDevice{budsDevice, keyboardDevice}}
	b := NewBluetooth(f)
	s := &sink{}
	e := start(t, s, nil, b)
	e.SetQuery("bluetooth", 1)
	untilHas(t, s, "Buds", "Keyboard")
	budsRow, kbdRow := *rowTitled(t, s.last(), "Buds").Entry, *rowTitled(t, s.last(), "Keyboard").Entry
	if want := shelllocale.T("launcher-bluetooth-subtitle", i18n.Str("kind", "Headphones"), i18n.Str("battery", "Battery 70%")); budsRow.Subtitle != want || budsRow.Hint != shelllocale.T("launcher-bluetooth-connected") {
		t.Errorf("the connected device reads %q, %q", budsRow.Subtitle, budsRow.Hint)
	}
	if kbdRow.Subtitle != "Keyboard" || kbdRow.Hint != "" {
		t.Errorf("a device without a battery reads %q, %q", kbdRow.Subtitle, kbdRow.Hint)
	}
	if got, want := actionTitles(b.Actions(budsRow)), []string{shelllocale.T("launcher-action-disconnect"), shelllocale.T("launcher-action-untrust"), shelllocale.T("launcher-action-forget")}; !slices.Equal(got, want) {
		t.Errorf("the connected, trusted device's actions %q, want %q", got, want)
	}
	if got, want := actionTitles(b.Actions(kbdRow)), []string{shelllocale.T("launcher-action-connect"), shelllocale.T("launcher-action-trust"), shelllocale.T("launcher-action-forget")}; !slices.Equal(got, want) {
		t.Errorf("the other device's actions %q, want %q", got, want)
	}
	for _, a := range []Action{b.Actions(budsRow)[0], b.Actions(kbdRow)[0], b.Actions(kbdRow)[1], b.Actions(budsRow)[1]} {
		if o := a.Run(context.Background()); o != (Close{}) {
			t.Fatalf("%s: %#v", a.Title, o)
		}
	}
	if _, ok := b.Actions(kbdRow)[2].Run(context.Background()).(Push); !ok {
		t.Error("Forget does not ask first")
	}
	if want := []string{"disconnect /buds", "connect /kbd", "trust /kbd", "untrust /buds"}; !slices.Equal(f.calls, want) {
		t.Errorf("asked %q, want %q", f.calls, want)
	}
}

func TestADeviceNoLongerPairedSaysSo(t *testing.T) {
	f := &fakeBluetooth{devices: []BluetoothDevice{keyboardDevice}}
	b := NewBluetooth(f)
	s := &sink{}
	e := start(t, s, nil, b)
	e.SetQuery("keyboard", 1)
	untilHas(t, s, "Keyboard")
	row := *rowTitled(t, s.last(), "Keyboard").Entry
	f.devices = nil
	o, ok := b.Actions(row)[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, ErrBluetoothGone) || o.Summary != shelllocale.T("launcher-bluetooth-gone", i18n.Str("name", "Keyboard")) {
		t.Fatalf("outcome %#v", o)
	}
	if len(f.calls) != 0 {
		t.Errorf("asked %q of a gone device", f.calls)
	}
}

func TestNoPairedDevicesOfferNothing(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, NewBluetooth(&fakeBluetooth{}))
	e.SetQuery("bluetooth", 1)
	until(t, s)
}
