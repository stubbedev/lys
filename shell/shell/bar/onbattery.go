package bar

import (
	"context"
	"errors"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
)

// onBattery is whether the machine runs on its battery, as UPower
// publishes it on the system bus: the idle policy's timeouts, App Nap
// and the OLED dim all ask it, so none of them reads the power supply
// class of the kernel.
type onBattery struct {
	client *upower.Client
}

// newOnBattery reads UPower over conn, which stays the caller's; a nil
// conn is a machine whose power source is unknown.
func newOnBattery(conn *dbus.Conn) *onBattery { return &onBattery{client: upower.New(conn)} }

// read is UPower's OnBattery. False when UPower is not on the bus: a
// machine whose power source cannot be read runs on no battery it knows
// of, rather than on the one it last reported.
func (o *onBattery) read(ctx context.Context) (bool, error) {
	manager, err := o.client.Manager(ctx)
	if errors.Is(err, upower.ErrUnavailable) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return manager.OnBattery, nil
}

// subscribe ticks at every change of what read reports.
func (o *onBattery) subscribe(ctx context.Context) (<-chan struct{}, func() error, error) {
	return o.client.Subscribe(ctx)
}
