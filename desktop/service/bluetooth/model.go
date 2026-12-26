package bluetooth

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Adapter is one org.bluez.Adapter1 (core/adapter). Values handed out
// by State are snapshots: treat the slices as read-only, the service
// replaces rather than mutates them.
type Adapter struct {
	Path                 dbus.ObjectPath
	Address              string
	AddressType          AddressType
	Name                 string
	Alias                string
	Class                uint32
	Connectable          bool
	Powered              bool
	PowerState           PowerState
	Discoverable         bool
	DiscoverableTimeout  uint32
	Discovering          bool
	Pairable             bool
	PairableTimeout      uint32
	UUIDs                []string
	Modalias             *string
	Roles                []AdapterRole
	ExperimentalFeatures []string
	Manufacturer         uint16
	Version              uint8
}

// DeviceSet is one Device1.Sets membership.
type DeviceSet struct {
	Path dbus.ObjectPath
	// Rank is the device's rank in the set, nil when BlueZ omits it.
	Rank *uint8
}

// Device is one org.bluez.Device1 plus its Battery1 percentage
// Optional BlueZ properties are nil when absent; a nil map or slice is
// an absent property.
type Device struct {
	Path              dbus.ObjectPath
	Address           string
	AddressType       AddressType
	Name              *string
	Icon              *string
	BatteryPercentage *uint8
	Class             *uint32
	Appearance        *uint16
	UUIDs             []string
	Paired            bool
	Bonded            bool
	Connected         bool
	Trusted           bool
	Blocked           bool
	WakeAllowed       bool
	Alias             string
	Adapter           dbus.ObjectPath
	LegacyPairing     bool
	CablePairing      bool
	Modalias          *string
	RSSI              *int16
	TxPower           *int16
	ManufacturerData  map[uint16][]byte
	ServiceData       map[string][]byte
	ServicesResolved  bool
	AdvertisingFlags  []byte
	AdvertisingData   map[uint8][]byte
	Sets              []DeviceSet
	PreferredBearer   *PreferredBearer
}

// DisplayName is the alias, falling back to the name; empty when BlueZ
// has neither.
func (d Device) DisplayName() string {
	if d.Alias != "" {
		return d.Alias
	}
	if d.Name != nil {
		return *d.Name
	}
	return ""
}

// folding applies one property dictionary to a model. A value of another
// type than BlueZ gives the property leaves what is there alone.
type folding struct {
	props map[string]dbus.Variant
	errs  []error
}

// with hands props[name] to apply when present with type T.
func with[T any](f *folding, name string, apply func(T)) {
	v, present, err := dbusx.Entry[T](f.props, name)
	switch {
	case err != nil:
		f.errs = append(f.errs, err)
	case present:
		apply(v)
	}
}

// setFrom stores props[name] into dst when present with type T.
func setFrom[T any](f *folding, name string, dst *T) { with(f, name, func(v T) { *dst = v }) }

// optFrom stores a fresh pointer to props[name] into dst when present
// with type T.
func optFrom[T any](f *folding, name string, dst **T) { with(f, name, func(v T) { *dst = &v }) }

// bytesFrom stores a dictionary of byte arrays into dst, without its
// values of any other type.
func bytesFrom[K comparable](f *folding, name string, dst *map[K][]byte) {
	with(f, name, func(m map[K]dbus.Variant) {
		out := make(map[K][]byte, len(m))
		for k, v := range m {
			b, err := dbusx.VariantAs[[]byte](v)
			if err != nil {
				f.errs = append(f.errs, fmt.Errorf("%s[%v]: %w", name, k, err))
				continue
			}
			out[k] = b
		}
		*dst = out
	})
}

// failed is what could not be applied to the object at path, nil for
// nothing.
func (f *folding) failed(path dbus.ObjectPath) error {
	if len(f.errs) == 0 {
		return nil
	}
	return fmt.Errorf("the properties of %s: %w", path, errors.Join(f.errs...))
}

// applyAdapter folds one property dictionary (InterfacesAdded or
// PropertiesChanged) into a; invalidated names clear their optional
// fields.
func applyAdapter(a *Adapter, props map[string]dbus.Variant, invalidated []string) error {
	f := &folding{props: props}
	setFrom(f, "Address", &a.Address)
	with(f, "AddressType", func(v string) { a.AddressType = ParseAddressType(v) })
	setFrom(f, "Name", &a.Name)
	setFrom(f, "Alias", &a.Alias)
	setFrom(f, "Class", &a.Class)
	setFrom(f, "Connectable", &a.Connectable)
	setFrom(f, "Powered", &a.Powered)
	with(f, "PowerState", func(v string) { a.PowerState = ParsePowerState(v) })
	setFrom(f, "Discoverable", &a.Discoverable)
	setFrom(f, "DiscoverableTimeout", &a.DiscoverableTimeout)
	setFrom(f, "Discovering", &a.Discovering)
	setFrom(f, "Pairable", &a.Pairable)
	setFrom(f, "PairableTimeout", &a.PairableTimeout)
	setFrom(f, "UUIDs", &a.UUIDs)
	with(f, "Modalias", func(v string) {
		// An empty modalias is no modalias.
		a.Modalias = nil
		if v != "" {
			a.Modalias = &v
		}
	})
	with(f, "Roles", func(names []string) {
		roles := make([]AdapterRole, len(names))
		for i, name := range names {
			roles[i] = ParseAdapterRole(name)
		}
		a.Roles = roles
	})
	setFrom(f, "ExperimentalFeatures", &a.ExperimentalFeatures)
	setFrom(f, "Manufacturer", &a.Manufacturer)
	setFrom(f, "Version", &a.Version)
	for _, name := range invalidated {
		if name == "Modalias" {
			a.Modalias = nil
		}
	}
	return f.failed(a.Path)
}

// applyDevice folds one Device1 property dictionary into d;
// invalidated names clear their optional fields.
func applyDevice(d *Device, props map[string]dbus.Variant, invalidated []string) error {
	f := &folding{props: props}
	setFrom(f, "Address", &d.Address)
	with(f, "AddressType", func(v string) { d.AddressType = ParseAddressType(v) })
	optFrom(f, "Name", &d.Name)
	optFrom(f, "Icon", &d.Icon)
	optFrom(f, "Class", &d.Class)
	optFrom(f, "Appearance", &d.Appearance)
	setFrom(f, "UUIDs", &d.UUIDs)
	setFrom(f, "Paired", &d.Paired)
	setFrom(f, "Bonded", &d.Bonded)
	setFrom(f, "Connected", &d.Connected)
	setFrom(f, "Trusted", &d.Trusted)
	setFrom(f, "Blocked", &d.Blocked)
	setFrom(f, "WakeAllowed", &d.WakeAllowed)
	setFrom(f, "Alias", &d.Alias)
	setFrom(f, "Adapter", &d.Adapter)
	setFrom(f, "LegacyPairing", &d.LegacyPairing)
	setFrom(f, "CablePairing", &d.CablePairing)
	optFrom(f, "Modalias", &d.Modalias)
	optFrom(f, "RSSI", &d.RSSI)
	optFrom(f, "TxPower", &d.TxPower)
	bytesFrom(f, "ManufacturerData", &d.ManufacturerData)
	bytesFrom(f, "ServiceData", &d.ServiceData)
	setFrom(f, "ServicesResolved", &d.ServicesResolved)
	setFrom(f, "AdvertisingFlags", &d.AdvertisingFlags)
	bytesFrom(f, "AdvertisingData", &d.AdvertisingData)
	with(f, propSets, func(m map[dbus.ObjectPath]map[string]dbus.Variant) {
		sets, err := deviceSets(m)
		d.Sets = sets
		if err != nil {
			f.errs = append(f.errs, fmt.Errorf("%s: %w", propSets, err))
		}
	})
	with(f, "PreferredBearer", func(v string) {
		bearer := ParsePreferredBearer(v)
		d.PreferredBearer = &bearer
	})
	for _, name := range invalidated {
		clearDeviceProperty(d, name)
	}
	return f.failed(d.Path)
}

// clearDeviceProperty drops an invalidated optional property (RSSI and
// TxPower go when a device leaves range).
func clearDeviceProperty(d *Device, name string) {
	switch name {
	case "Name":
		d.Name = nil
	case "Icon":
		d.Icon = nil
	case "Class":
		d.Class = nil
	case "Appearance":
		d.Appearance = nil
	case "UUIDs":
		d.UUIDs = nil
	case "Modalias":
		d.Modalias = nil
	case "RSSI":
		d.RSSI = nil
	case "TxPower":
		d.TxPower = nil
	case "ManufacturerData":
		d.ManufacturerData = nil
	case "ServiceData":
		d.ServiceData = nil
	case "PreferredBearer":
		d.PreferredBearer = nil
	}
}

// applyBattery folds a Battery1 dictionary into d.
func applyBattery(d *Device, props map[string]dbus.Variant, invalidated []string) error {
	f := &folding{props: props}
	optFrom(f, "Percentage", &d.BatteryPercentage)
	for _, name := range invalidated {
		if name == "Percentage" {
			d.BatteryPercentage = nil
		}
	}
	return f.failed(d.Path)
}

const propSets = "Sets"

// deviceSets reads the a{oa{sv}} Sets property, a set whose rank is none
// among them without it, in the order of their paths.
func deviceSets(m map[dbus.ObjectPath]map[string]dbus.Variant) ([]DeviceSet, error) {
	sets := make([]DeviceSet, 0, len(m))
	var errs []error
	for _, path := range slices.Sorted(maps.Keys(m)) {
		f := &folding{props: m[path]}
		set := DeviceSet{Path: path}
		optFrom(f, "Rank", &set.Rank)
		sets = append(sets, set)
		errs = append(errs, f.failed(path))
	}
	return sets, errors.Join(errs...)
}
