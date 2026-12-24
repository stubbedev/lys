// Package upower reads the machine's batteries and line power from the
// UPower daemon on the system bus. Its poller is the one reader of the
// ACPI embedded controller's power_supply attributes, so every consumer
// reads the same sample instead of waking the controller again, and a
// change reaches them as a PropertiesChanged instead of another read.
package upower

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	// ServiceName is UPower's name on the bus.
	ServiceName = "org.freedesktop.UPower"
	// ServicePath is the manager object's path.
	ServicePath = dbus.ObjectPath("/org/freedesktop/UPower")
	// Interface is the manager interface, where EnumerateDevices and
	// OnBattery are.
	Interface = ServiceName
	// DeviceInterface is the interface of every power source it lists.
	DeviceInterface = "org.freedesktop.UPower.Device"
	// DisplayPath is UPower's composite of the machine's batteries, which
	// EnumerateDevices lists beside the devices it is made of.
	DisplayPath = dbus.ObjectPath("/org/freedesktop/UPower/devices/DisplayDevice")
)

// OnBattery is the manager's property that says whether the machine runs
// on its battery.
const OnBattery = dbusx.Plain[bool]("OnBattery")

// ErrUnavailable is UPower not being on the bus, or no bus at all.
var ErrUnavailable = errors.New("upower: not on the bus")

// Kind is what a power source is, as UPower's Type property numbers it.
type Kind uint32

// Kinds, as UPower numbers them.
const (
	KindUnknown Kind = iota
	KindLinePower
	KindBattery
	KindUps
	KindMonitor
	KindMouse
	KindKeyboard
	KindPda
	KindPhone
	KindMediaPlayer
	KindTablet
	KindComputer
	KindGamingInput
	KindPen
	KindTouchpad
)

// Peripheral reports whether a kind is a device with a battery of its
// own rather than one powering the machine.
func (k Kind) Peripheral() bool {
	switch k {
	case KindMouse, KindKeyboard, KindGamingInput, KindPen, KindTouchpad:
		return true
	}
	return false
}

// State is what a battery is doing, as UPower's State property numbers
// it.
type State uint32

// States, as UPower numbers them.
const (
	StateUnknown State = iota
	StateCharging
	StateDischarging
	StateEmpty
	StateFullyCharged
	StatePendingCharge
	StatePendingDischarge
)

// Level is a coarse battery level, as UPower's BatteryLevel property
// numbers it: for a device that reports no percentage.
type Level uint32

// Coarse levels, as UPower numbers them.
const (
	LevelUnknown Level = iota
	LevelNone
	_
	LevelLow
	LevelCritical
	_
	LevelNormal
	LevelHigh
	LevelFull
)

// WarningLevel is how close a battery is to empty, as UPower's
// WarningLevel property numbers it.
type WarningLevel uint32

// Warning levels, as UPower numbers them.
const (
	WarningUnknown WarningLevel = iota
	WarningNone
	WarningDischarging
	WarningLow
	WarningCritical
	WarningAction
)

// Device is one power source as UPower last read it.
type Device struct {
	Path dbus.ObjectPath
	// NativePath is the device's name where it lives outside UPower: the
	// power_supply supply's name on Linux.
	NativePath string
	Vendor     string
	Model      string
	Serial     string
	Type       Kind
	// PowerSupply is a source that powers the machine, true for a laptop
	// battery and false for a mouse's.
	PowerSupply bool
	// Online is line power being provided through this source.
	Online bool
	// Energy, EnergyEmpty, EnergyFull and EnergyFullDesign are watt-hours,
	// EnergyRate is watts, charging when negative, and Voltage is volts.
	Energy, EnergyEmpty, EnergyFull, EnergyFullDesign float64
	EnergyRate                                        float64
	Voltage                                           float64
	// Percentage is 0 to 100; Capacity is the same against the battery's
	// design; ChargeCycles is 0 when UPower does not know it.
	Percentage   float64
	Capacity     float64
	ChargeCycles uint32
	// Level is the coarse level of a device that reports no percentage,
	// LevelNone when it reports one.
	Level        Level
	IsPresent    bool
	State        State
	WarningLevel WarningLevel
	TimeToEmpty  time.Duration
	TimeToFull   time.Duration
	UpdateTime   time.Time
}

// Manager is UPower's own view of the machine.
type Manager struct {
	// OnBattery is the machine running on its battery.
	OnBattery bool
}

// Client reads UPower over one connection on the system bus. It is what
// knows the service, its property names and its signals.
type Client struct {
	conn *dbus.Conn
}

// New reads UPower over conn, which stays the caller's; a nil conn is a
// client that reports UPower unavailable.
func New(conn *dbus.Conn) *Client { return &Client{conn: conn} }

// Devices lists the machine's power sources: the batteries, the line
// power sources and the peripherals with a battery, without UPower's
// DisplayPath composite.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	paths, err := c.paths(ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(paths))
	for _, path := range paths {
		if path == DisplayPath {
			continue
		}
		device, err := c.device(ctx, path)
		if err != nil {
			return nil, err
		}
		devices = append(devices, device)
	}
	return devices, nil
}

// Manager reads UPower's own view of the machine.
func (c *Client) Manager(ctx context.Context) (Manager, error) {
	if !c.on() {
		return Manager{}, ErrUnavailable
	}
	on, err := dbusx.Get[bool](ctx, c.object(ServicePath), Interface, string(OnBattery))
	if err != nil {
		return Manager{}, unavailable(err)
	}
	return Manager{OnBattery: on}, nil
}

// FollowOnBattery has handle take Manager.OnBattery as it is now, at
// each change and whenever UPower comes back, without asking for it
// again. failed is told ErrUnavailable while UPower is not on the bus,
// and of a value that could not be read. Both run one at a time, on the
// watch's goroutine.
func (c *Client) FollowOnBattery(ctx context.Context, handle func(bool), failed func(error)) (*dbusx.Watch, error) {
	if !c.on() {
		return nil, ErrUnavailable
	}
	manager := dbusx.NewRemote(c.conn, dbusx.Address{Name: ServiceName, Path: ServicePath, Interface: Interface})
	watch, err := dbusx.Follow(ctx, manager, OnBattery, handle, func(err error) { failed(unavailable(err)) })
	if err != nil {
		return nil, fmt.Errorf("upower: %w", err)
	}
	return watch, nil
}

// Subscribe ticks per change of any device or of the manager, and per
// device added or removed; the channel closes at ctx's end or at stop,
// which reports what taking the match off the bus met.
func (c *Client) Subscribe(ctx context.Context) (<-chan struct{}, func() error, error) {
	if !c.on() {
		return nil, nil, ErrUnavailable
	}
	ticks, stop, err := dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(ServiceName), "upower", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.OnUnder(dbusx.PropertiesChanged, ServicePath, func(dbus.ObjectPath, dbusx.ChangedProperties, dbus.Sequence) error {
				tick()
				return nil
			}),
			dbusx.On(DeviceAdded, ServicePath, func(DeviceChange, dbus.Sequence) error {
				tick()
				return nil
			}),
			dbusx.On(DeviceRemoved, ServicePath, func(DeviceChange, dbus.Sequence) error {
				tick()
				return nil
			}),
		}
	})
	if err != nil {
		return nil, nil, fmt.Errorf("upower: %w", err)
	}
	return ticks, stop, nil
}

var (
	// DeviceAdded is the manager's announcement that a power source
	// appeared.
	DeviceAdded = dbusx.NewSignal[DeviceChange](Interface, "DeviceAdded")
	// DeviceRemoved is the manager's announcement that it went away.
	DeviceRemoved = dbusx.NewSignal[DeviceChange](Interface, "DeviceRemoved")
)

// DeviceChange is what DeviceAdded and DeviceRemoved carry.
type DeviceChange struct {
	Device dbus.ObjectPath `dbus:"device"`
}

func (c *Client) on() bool { return c != nil && c.conn != nil }

func (c *Client) object(path dbus.ObjectPath) dbus.BusObject {
	return c.conn.Object(ServiceName, path)
}

func (c *Client) paths(ctx context.Context) ([]dbus.ObjectPath, error) {
	if !c.on() {
		return nil, ErrUnavailable
	}
	var paths []dbus.ObjectPath
	call := c.object(ServicePath).CallWithContext(ctx, Interface+".EnumerateDevices", 0)
	if err := call.Store(&paths); err != nil {
		return nil, unavailable(err)
	}
	return paths, nil
}

func (c *Client) device(ctx context.Context, path dbus.ObjectPath) (Device, error) {
	properties, err := dbusx.GetAll(ctx, c.object(path), DeviceInterface)
	if err != nil {
		return Device{}, unavailable(err)
	}
	device, err := decode(path, properties)
	if err != nil {
		return Device{}, fmt.Errorf("upower: %w", err)
	}
	return device, nil
}

// unavailable maps the bus saying nobody answers for UPower to
// ErrUnavailable, and keeps every other failure as it was.
func unavailable(err error) error {
	if dbusx.Gone(err) {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return err
}

// decode reads one device's properties. A property that is there with a
// type the interface does not have is an error, never a default.
func decode(path dbus.ObjectPath, properties map[string]dbus.Variant) (Device, error) {
	d := Device{Path: path}
	var (
		kind, state, level, warning uint32
		cycles                      int32
		toEmpty, toFull             int64
	)
	for _, err := range [...]error{
		set(&d.NativePath, properties, "NativePath"),
		set(&d.Vendor, properties, "Vendor"),
		set(&d.Model, properties, "Model"),
		set(&d.Serial, properties, "Serial"),
		set(&kind, properties, "Type"),
		set(&d.PowerSupply, properties, "PowerSupply"),
		set(&d.Online, properties, "Online"),
		set(&d.Energy, properties, "Energy"),
		set(&d.EnergyEmpty, properties, "EnergyEmpty"),
		set(&d.EnergyFull, properties, "EnergyFull"),
		set(&d.EnergyFullDesign, properties, "EnergyFullDesign"),
		set(&d.EnergyRate, properties, "EnergyRate"),
		set(&d.Voltage, properties, "Voltage"),
		set(&cycles, properties, "ChargeCycles"),
		set(&toEmpty, properties, "TimeToEmpty"),
		set(&toFull, properties, "TimeToFull"),
		set(&d.Percentage, properties, "Percentage"),
		set(&d.Capacity, properties, "Capacity"),
		set(&level, properties, "BatteryLevel"),
		set(&d.IsPresent, properties, "IsPresent"),
		set(&state, properties, "State"),
		set(&warning, properties, "WarningLevel"),
	} {
		if err != nil {
			return Device{}, err
		}
	}
	updated, err := updateTime(properties)
	if err != nil {
		return Device{}, err
	}
	d.Type = Kind(kind)
	d.State = State(state)
	d.Level = Level(level)
	d.WarningLevel = WarningLevel(warning)
	d.ChargeCycles = uint32(max(cycles, 0))
	d.TimeToEmpty = seconds(toEmpty)
	d.TimeToFull = seconds(toFull)
	d.UpdateTime = updated
	return d, nil
}

// updateTime reads UpdateTime, which UPower has published both as a signed
// and as an unsigned count of seconds across its releases. Both name the same
// instant, so a device is read whichever one its UPower reports, instead of
// every device on the other version being an error.
func updateTime(properties map[string]dbus.Variant) (time.Time, error) {
	variant, ok := properties["UpdateTime"]
	if !ok {
		return time.Time{}, nil
	}
	var seconds int64
	switch value := variant.Value().(type) {
	case uint64:
		if value > math.MaxInt64 {
			return time.Time{}, fmt.Errorf("UpdateTime is %d seconds, past what a time holds", value)
		}
		seconds = int64(value)
	case int64:
		seconds = value
	default:
		return time.Time{}, fmt.Errorf("UpdateTime is %s, want t or x", variant.Signature())
	}
	if seconds <= 0 {
		return time.Time{}, nil
	}
	return time.Unix(seconds, 0), nil
}

// set reads the property name of properties into dst, leaving it as it
// was when the property is absent.
func set[T any](dst *T, properties map[string]dbus.Variant, name string) error {
	variant, ok := properties[name]
	if !ok {
		return nil
	}
	value, ok := variant.Value().(T)
	if !ok {
		return fmt.Errorf("%s is %s, want %s", name, variant.Signature(), dbus.SignatureOfType(reflect.TypeFor[T]()))
	}
	*dst = value
	return nil
}

func seconds(v int64) time.Duration {
	return time.Duration(max(v, 0)) * time.Second
}
