package search

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// BluetoothDevice is a paired Bluetooth device as its row shows it, in
// the Bluetooth menu's words.
type BluetoothDevice struct {
	// Key names the device to the service.
	Key  string
	Name string
	// Kind says what it is; Battery its charge, "" when unknown.
	Kind, Battery, Icon string
	Connected, Trusted  bool
}

// BluetoothDevices is the paired Bluetooth devices. A device no longer
// paired is ErrBluetoothGone.
type BluetoothDevices interface {
	Devices() []BluetoothDevice
	Connect(ctx context.Context, key string) error
	Disconnect(ctx context.Context, key string) error
	Forget(ctx context.Context, key string) error
	SetTrusted(ctx context.Context, key string, trusted bool) error
}

// ErrBluetoothGone is a device no longer paired, or no longer there.
var ErrBluetoothGone = errors.New("the Bluetooth device is no longer paired")

// Bluetooth offers the paired devices from two typed letters: Enter
// connects or disconnects; Trust and Forget.
type Bluetooth struct{ devices BluetoothDevices }

// NewBluetooth offers devices.
func NewBluetooth(devices BluetoothDevices) *Bluetooth { return &Bluetooth{devices: devices} }

// Spec implements Provider.
func (*Bluetooth) Spec() Spec { return Spec{Section: SectionBluetooth, MinQuery: 2} }

// Load implements Loader.
func (b *Bluetooth) Load(_ context.Context, publish func([]Entry)) {
	devices := b.devices.Devices()
	entries := make([]Entry, len(devices))
	for i, d := range devices {
		key := "bluetooth:" + d.Key
		subtitle := d.Kind
		if d.Battery != "" {
			subtitle = shelllocale.T("launcher-bluetooth-subtitle", i18n.Str("kind", d.Kind), i18n.Str("battery", d.Battery))
		}
		e := Entry{
			ID: key, Learn: key, Title: d.Name, Subtitle: subtitle, Keywords: "bluetooth device pair headset " + strings.ToLower(d.Kind),
			Icon: launcher.IconName(d.Icon), Data: d,
		}
		if d.Connected {
			e.Hint = shelllocale.T("launcher-bluetooth-connected")
		}
		entries[i] = e
	}
	publish(entries)
}

// Actions implements Provider: Connect or Disconnect, Trust or Stop
// Trusting, and Forget, each while the device is still paired.
func (b *Bluetooth) Actions(e Entry) []Action {
	d, ok := e.Data.(BluetoothDevice)
	if !ok {
		return nil
	}
	act := func(titleKey, icon string, do func(ctx context.Context) error) Action {
		return Action{Title: shelllocale.T(titleKey), Icon: icon, Run: func(ctx context.Context) Outcome {
			err := do(ctx)
			switch {
			case err == nil:
				return Close{}
			case errors.Is(err, ErrBluetoothGone):
				return Failed{Summary: shelllocale.T("launcher-bluetooth-gone", i18n.Str("name", d.Name)), Err: err}
			}
			return failed(d.Name, err)
		}}
	}
	link := act("launcher-action-connect", symbolic.Bluetooth, func(ctx context.Context) error { return b.devices.Connect(ctx, d.Key) })
	if d.Connected {
		link = act("launcher-action-disconnect", symbolic.BluetoothOff, func(ctx context.Context) error { return b.devices.Disconnect(ctx, d.Key) })
	}
	trustKey := "launcher-action-trust"
	if d.Trusted {
		trustKey = "launcher-action-untrust"
	}
	trust := act(trustKey, symbolic.ShieldCheck, func(ctx context.Context) error { return b.devices.SetTrusted(ctx, d.Key, !d.Trusted) })
	forget := confirmed(act("launcher-action-forget", symbolic.Delete, func(ctx context.Context) error { return b.devices.Forget(ctx, d.Key) }))
	return []Action{link, trust, forget}
}
