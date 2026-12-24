package bluetooth

import (
	"context"
	"errors"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// State is the adapter and every device it knows of.
type State struct {
	Status
	Devices []Device
}

func (s State) status() Status { return s.Status }

// radio is what the operations need of Bluetooth. A device goes by its
// address.
type radio interface {
	State(context.Context) (State, error)
	// Follow is the state now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[State, error]
	SetPowered(context.Context, bool) error
	SetDiscoverable(context.Context, bool) error
	SetName(context.Context, string) error
	// Scan is the devices once the adapter has listened for as long.
	Scan(context.Context, time.Duration) ([]Device, error)
	// Connect pairs a device first when it is new, and trusts it.
	Connect(ctx context.Context, address string) error
	Disconnect(ctx context.Context, address string) error
	SetTrusted(ctx context.Context, address string, trusted bool) error
	Rename(ctx context.Context, address, name string) error
	Forget(ctx context.Context, address string) error
}

func onBlueZ(c *dial.Connections) op.Service[radio] {
	return dial.System(c, dial.Identity{Name: locale.Verbatim("Bluetooth"), Provider: "bluetoothd"},
		func(conn *dbus.Conn) radio { return service{conn} })
}

// service is BlueZ, followed anew by each call: BlueZ announces what a
// call changed, and a scan is over with the connection that started it.
type service struct{ conn *dbus.Conn }

// using runs do on BlueZ, which it does not start.
func (s service) using(ctx context.Context, do func(*bluetooth.Service, bluetooth.Adapter) error) error {
	if _, err := dbusx.NameOwner(ctx, s.conn, bluetooth.BusName); err != nil {
		return err
	}
	live, err := bluetooth.New(ctx, s.conn, bluetooth.NoAgent)
	if err != nil {
		return err
	}
	adapter := live.State().Primary
	if adapter == nil {
		return both(locale.Fail("bluetooth-error-no-adapter"), live.Close())
	}
	return both(do(live, *adapter), live.Close())
}

// both is err and closing, which keeps the words of err when closing went
// well.
func both(err, closing error) error {
	if closing == nil {
		return err
	}
	return errors.Join(err, closing)
}

func (s service) State(ctx context.Context) (State, error) {
	var state State
	err := s.using(ctx, func(live *bluetooth.Service, _ bluetooth.Adapter) error {
		state = stateOf(live.State())
		return nil
	})
	return state, err
}

func (s service) Follow(ctx context.Context) iter.Seq2[State, error] {
	return func(yield func(State, error) bool) {
		if err := s.using(ctx, func(live *bluetooth.Service, _ bluetooth.Adapter) error {
			ticks, stop := live.Subscribe()
			defer stop()
			for yield(stateOf(live.State()), nil) {
				select {
				case <-ctx.Done():
					return nil
				case <-ticks:
				}
			}
			return nil
		}); err != nil {
			yield(State{}, err)
		}
	}
}

func (s service) SetPowered(ctx context.Context, powered bool) error {
	return s.using(ctx, func(live *bluetooth.Service, a bluetooth.Adapter) error {
		return live.Adapter(a.Path).SetPowered(ctx, powered)
	})
}

func (s service) SetDiscoverable(ctx context.Context, discoverable bool) error {
	return s.using(ctx, func(live *bluetooth.Service, a bluetooth.Adapter) error {
		return live.Adapter(a.Path).SetDiscoverable(ctx, discoverable)
	})
}

func (s service) SetName(ctx context.Context, name string) error {
	return s.using(ctx, func(live *bluetooth.Service, a bluetooth.Adapter) error {
		return live.Adapter(a.Path).SetAlias(ctx, name)
	})
}

func (s service) Scan(ctx context.Context, d time.Duration) ([]Device, error) {
	var heard []Device
	err := s.using(ctx, func(live *bluetooth.Service, a bluetooth.Adapter) error {
		if err := ready(a); err != nil {
			return err
		}
		adapter := live.Adapter(a.Path)
		if err := adapter.StartDiscovery(ctx); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
		heard = stateOf(live.State()).Devices
		return errors.Join(ctx.Err(), adapter.StopDiscovery(context.WithoutCancel(ctx)))
	})
	return heard, err
}

func ready(a bluetooth.Adapter) error {
	if !a.Powered {
		return locale.Fail("bluetooth-error-off")
	}
	return nil
}

func (s service) onDevice(ctx context.Context, address string, do func(*bluetooth.Service, bluetooth.Device) error) error {
	return s.using(ctx, func(live *bluetooth.Service, _ bluetooth.Adapter) error {
		devices := live.State().Devices
		i := slices.IndexFunc(devices, func(d bluetooth.Device) bool { return d.Address == address })
		if i < 0 {
			return locale.Fail("bluetooth-error-gone", locale.Str("address", address))
		}
		return do(live, devices[i])
	})
}

func (s service) Connect(ctx context.Context, address string) error {
	return s.onDevice(ctx, address, func(live *bluetooth.Service, d bluetooth.Device) error {
		if err := ready(*live.State().Primary); err != nil {
			return err
		}
		if d.Paired {
			return live.Connect(ctx, d.Path)
		}
		if err := live.Device(d.Path).Pair(ctx); err != nil {
			return err
		}
		if err := live.TrustPaired(ctx, d.Path); err != nil {
			return err
		}
		return live.Connect(ctx, d.Path)
	})
}

func (s service) Disconnect(ctx context.Context, address string) error {
	return s.onDevice(ctx, address, func(live *bluetooth.Service, d bluetooth.Device) error {
		return live.Disconnect(ctx, d.Path)
	})
}

func (s service) SetTrusted(ctx context.Context, address string, trusted bool) error {
	return s.onDevice(ctx, address, func(live *bluetooth.Service, d bluetooth.Device) error {
		return live.SetTrusted(ctx, d.Path, trusted)
	})
}

func (s service) Rename(ctx context.Context, address, name string) error {
	return s.onDevice(ctx, address, func(live *bluetooth.Service, d bluetooth.Device) error {
		return live.Device(d.Path).SetAlias(ctx, name)
	})
}

func (s service) Forget(ctx context.Context, address string) error {
	return s.onDevice(ctx, address, func(live *bluetooth.Service, d bluetooth.Device) error {
		return live.Forget(ctx, d.Path)
	})
}

func stateOf(live bluetooth.State) State {
	state := State{Devices: make([]Device, len(live.Devices))}
	for i, d := range live.Devices {
		state.Devices[i] = deviceOf(d)
		if d.Connected {
			state.Connected = append(state.Connected, state.Devices[i])
		}
	}
	if a := live.Primary; a != nil {
		state.Name, state.Address = a.Alias, a.Address
		state.Powered, state.Discoverable, state.Scanning = a.Powered, a.Discoverable, a.Discovering
	}
	return state
}

func deviceOf(d bluetooth.Device) Device {
	device := Device{
		Name: d.DisplayName(), Address: d.Address,
		Connected: d.Connected, Paired: d.Paired, Trusted: d.Trusted,
		Battery: number(d.BatteryPercentage), Signal: number(d.RSSI),
	}
	if d.Icon != nil {
		device.Kind = *d.Icon
	}
	if d.Name != nil {
		device.itself = *d.Name
	}
	return device
}

func number[T uint8 | int16](n *T) *int {
	if n == nil {
		return nil
	}
	whole := int(*n)
	return &whole
}
