package network

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const rootPath = dbus.ObjectPath("/")

// Properties NM is both read and followed for.
const (
	propPrimaryConnection = "PrimaryConnection"
	propVPN               = "Vpn"
	propSpecificObject    = "SpecificObject"
	propAddressData       = "AddressData"
	propLastScan          = "LastScan"
)

// ConnectionDict is a connection profile in NM's a{sa{sv}} shape.
type ConnectionDict = map[string]map[string]dbus.Variant

// ActiveState is NMActiveConnectionState.
type ActiveState uint32

// Active connection states.
const (
	ActiveUnknown      ActiveState = 0
	ActiveActivating   ActiveState = 1
	ActiveActivated    ActiveState = 2
	ActiveDeactivating ActiveState = 3
	ActiveDeactivated  ActiveState = 4
)

// ActiveReason is NMActiveConnectionStateReason.
type ActiveReason uint32

// Active connection state reasons.
const (
	ReasonUnknown             ActiveReason = 0
	ReasonNone                ActiveReason = 1
	ReasonUserDisconnected    ActiveReason = 2
	ReasonDeviceDisconnected  ActiveReason = 3
	ReasonServiceStopped      ActiveReason = 4
	ReasonIPConfigInvalid     ActiveReason = 5
	ReasonConnectTimeout      ActiveReason = 6
	ReasonServiceStartTimeout ActiveReason = 7
	ReasonServiceStartFailed  ActiveReason = 8
	ReasonNoSecrets           ActiveReason = 9
	ReasonLoginFailed         ActiveReason = 10
	ReasonConnectionRemoved   ActiveReason = 11
	ReasonDependencyFailed    ActiveReason = 12
	ReasonDeviceRealizeFailed ActiveReason = 13
	ReasonDeviceRemoved       ActiveReason = 14
)

// nm is one bus connection's view of NetworkManager: the calls the
// agent, VPN, settings, and wifi halves share.
type nm struct {
	conn *dbus.Conn
}

func (n nm) manager() dbus.BusObject {
	return n.conn.Object(networkmanager.BusName, networkmanager.Path)
}

func (n nm) object(path dbus.ObjectPath) dbus.BusObject {
	return n.conn.Object(networkmanager.BusName, path)
}

// prop reads one property of an NM object.
func (n nm) prop(ctx context.Context, path dbus.ObjectPath, iface, name string, out any) error {
	return n.object(path).CallWithContext(ctx, dbusx.MethodGet, 0, iface, name).Store(out)
}

// property is one property of an object and where its value is kept.
type property func(map[string]dbus.Variant) error

// into keeps the property key in out, which stays as it is where the
// object has none.
func into[T any](key string, out *T) property {
	return func(props map[string]dbus.Variant) error {
		value, present, err := dbusx.Entry[T](props, key)
		if err != nil {
			return err
		}
		if present {
			*out = value
		}
		return nil
	}
}

// errMistyped is an object holding a property of another type than
// NetworkManager gives it.
var errMistyped = errors.New("a property is of another type than NetworkManager gives it")

// read reads properties of one interface of the object at path at once.
func (n nm) read(ctx context.Context, path dbus.ObjectPath, iface string, properties ...property) error {
	props, err := dbusx.GetAll(ctx, n.object(path), iface)
	if err != nil {
		return err
	}
	return keep(path, iface, props, properties...)
}

// keep keeps the properties among props, those of iface on the object at
// path.
func keep(path dbus.ObjectPath, iface string, props map[string]dbus.Variant, properties ...property) error {
	errs := make([]error, 0, len(properties))
	for _, p := range properties {
		errs = append(errs, p(props))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%s at %s: %w: %w", iface, path, errMistyped, err)
	}
	return nil
}

// absent are the errors a call gets when its object, or an interface of
// it, is not there.
var absent = []string{dbusx.NameUnknownObject, dbusx.NameUnknownInterface, dbusx.NameUnknownMethod}

// gone reports a read NM answered with having no such object: it took the
// object away since it named it.
func gone(err error) bool {
	reply, ok := errors.AsType[dbus.Error](err)
	return ok && slices.Contains(absent, reply.Name)
}

// unlessGone is err, or none where the object it was read from is gone.
func unlessGone(err error) error {
	if gone(err) {
		return nil
	}
	return err
}

// device is one network device as a read found it.
type device struct {
	path            dbus.ObjectPath
	kind            uint32
	state           DeviceState
	hardwareAddress string
	ip4, ip6        dbus.ObjectPath
}

// managedDevices are the devices NetworkManager manages: a radio it
// leaves alone, an access point hostapd runs, is not one it scans or
// connects on.
func (n nm) managedDevices(ctx context.Context) ([]device, error) {
	var paths []dbus.ObjectPath
	if err := n.manager().CallWithContext(ctx, networkmanager.Interface+".GetDevices", 0).Store(&paths); err != nil {
		return nil, fmt.Errorf("GetDevices: %w", err)
	}
	devices := make([]device, 0, len(paths))
	for _, path := range paths {
		d := device{path: path}
		var state uint32
		var managed bool
		err := n.read(ctx, path, nmbus.Device,
			into("DeviceType", &d.kind),
			into("State", &state),
			into("Managed", &managed),
			into("HwAddress", &d.hardwareAddress),
			into("Ip4Config", &d.ip4),
			into("Ip6Config", &d.ip6))
		switch {
		case gone(err):
			continue
		case err != nil:
			return nil, err
		}
		if managed {
			d.state = DeviceState(state)
			devices = append(devices, d)
		}
	}
	return devices, nil
}

// isObject reports whether path names an object: NM says "/" for none.
func isObject(path dbus.ObjectPath) bool { return path != rootPath && path != "" }

// activeConnections lists NM's active-connection objects.
func (n nm) activeConnections(ctx context.Context) ([]dbus.ObjectPath, error) {
	var paths []dbus.ObjectPath
	if err := n.prop(ctx, networkmanager.Path, networkmanager.Interface, "ActiveConnections", &paths); err != nil {
		return nil, fmt.Errorf("read active connections: %w", err)
	}
	return paths, nil
}

// activeByUUID maps every active connection's profile UUID to its
// object. An object that vanished mid-sweep
// is skipped.
func (n nm) activeByUUID(ctx context.Context) (map[string]dbus.ObjectPath, error) {
	paths, err := n.activeConnections(ctx)
	if err != nil {
		return nil, err
	}
	active := make(map[string]dbus.ObjectPath, len(paths))
	for _, path := range paths {
		var uuid string
		if err := n.prop(ctx, path, nmbus.Active, "Uuid", &uuid); err != nil {
			continue
		}
		active[uuid] = path
	}
	return active, nil
}

// profileState is the state of profile uuid's active connection; false
// while it has none, or none can be read.
func (n nm) profileState(ctx context.Context, uuid string) (ActiveState, bool) {
	conns, err := n.activeStates(ctx)
	if err != nil {
		return 0, false
	}
	c, ok := conns[uuid]
	return c.state, ok
}

// activeConn is one active connection as a sweep read it.
type activeConn struct {
	path  dbus.ObjectPath
	state ActiveState
}

// activeStates maps every active connection's profile UUID to its
// object and state. An object whose state cannot be read is left out
// like one that vanished mid-sweep, which is what NM taking it away, or
// going away itself, looks like: no state is made up for it.
func (n nm) activeStates(ctx context.Context) (map[string]activeConn, error) {
	active, err := n.activeByUUID(ctx)
	if err != nil {
		return nil, err
	}
	conns := make(map[string]activeConn, len(active))
	for uuid, path := range active {
		state, err := n.activeState(ctx, path)
		if err != nil {
			continue
		}
		conns[uuid] = activeConn{path: path, state: state}
	}
	return conns, nil
}

// activeState reads one active connection's state.
func (n nm) activeState(ctx context.Context, path dbus.ObjectPath) (ActiveState, error) {
	var state uint32
	if err := n.prop(ctx, path, nmbus.Active, "State", &state); err != nil {
		return ActiveUnknown, fmt.Errorf("read the state of %s: %w", path, err)
	}
	return ActiveState(state), nil
}

// addressing is what an IP config object holds.
type addressing struct {
	addresses   []string
	gateway     string
	nameservers []string
}

// address is the first address, "" when there is none.
func (c addressing) address() string {
	if len(c.addresses) == 0 {
		return ""
	}
	return c.addresses[0]
}

// ipConfig reads the IP config object at path: nothing where path names
// none, or one NM took away since.
func (n nm) ipConfig(ctx context.Context, path dbus.ObjectPath, iface string) (addressing, error) {
	if !isObject(path) {
		return addressing{}, nil
	}
	var c addressing
	err := n.read(ctx, path, iface,
		into("Gateway", &c.gateway),
		intoAddresses(propAddressData, &c.addresses),
		intoAddresses("NameserverData", &c.nameservers))
	return c, unlessGone(err)
}

// intoAddresses keeps the addresses the property key lists in out.
func intoAddresses(key string, out *[]string) property {
	return func(props map[string]dbus.Variant) error {
		var data []map[string]dbus.Variant
		if err := into(key, &data)(props); err != nil {
			return err
		}
		for _, entry := range data {
			var address string
			if err := into("address", &address)(entry); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			if address != "" {
				*out = append(*out, address)
			}
		}
		return nil
	}
}

// managerState reads NMState.
func (n nm) managerState(ctx context.Context) networkmanager.State {
	var state uint32
	if err := n.prop(ctx, networkmanager.Path, networkmanager.Interface, "State", &state); err != nil {
		return networkmanager.StateUnknown
	}
	return networkmanager.State(state)
}

// activate starts a saved profile on device/specific object ("/" lets
// NM pick, which is what `nmcli connection up` does for a VPN).
func (n nm) activate(ctx context.Context, profile, device, specific dbus.ObjectPath) (dbus.ObjectPath, error) {
	var active dbus.ObjectPath
	if err := n.manager().CallWithContext(ctx, networkmanager.Interface+".ActivateConnection", 0, profile, device, specific).Store(&active); err != nil {
		return "", err
	}
	return active, nil
}

// deactivate tears one active connection down.
func (n nm) deactivate(ctx context.Context, active dbus.ObjectPath) error {
	return n.manager().CallWithContext(ctx, networkmanager.Interface+".DeactivateConnection", 0, active).Err
}

// getSettings reads a saved profile.
func (n nm) getSettings(ctx context.Context, path dbus.ObjectPath) (ConnectionDict, error) {
	var dict ConnectionDict
	if err := n.object(path).CallWithContext(ctx, nmbus.Connection+".GetSettings", 0).Store(&dict); err != nil {
		return nil, err
	}
	return dict, nil
}

// variantString reads a string variant, "" for anything else.
func variantString(v dbus.Variant) string {
	s, _ := v.Value().(string)
	return s
}

// dictReader reads the handful of fields the service pulls out of a
// connection dictionary.
type dictReader ConnectionDict

// str reads one string key of a section, "" when absent.
func (d dictReader) str(section, key string) string {
	return variantString(d[section][key])
}
