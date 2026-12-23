package network

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// The NetworkManager D-Bus surface the service uses beyond network.go's
// status read: settings, active connections, the agent manager, and
// the wireless device.
const (
	settingsPath      = "/org/freedesktop/NetworkManager/Settings"
	settingsIface     = "org.freedesktop.NetworkManager.Settings"
	connectionIface   = "org.freedesktop.NetworkManager.Settings.Connection"
	activeIface       = "org.freedesktop.NetworkManager.Connection.Active"
	agentManagerPath  = "/org/freedesktop/NetworkManager/AgentManager"
	agentManagerIface = "org.freedesktop.NetworkManager.AgentManager"
	wirelessIface     = "org.freedesktop.NetworkManager.Device.Wireless"
	busPath           = "/org/freedesktop/DBus"
	rootPath          = dbus.ObjectPath("/")
)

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
	return n.object(path).CallWithContext(ctx, dbusx.PropertiesInterface+".Get", 0, iface, name).Store(out)
}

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
		if err := n.prop(ctx, path, activeIface, "Uuid", &uuid); err != nil {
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
	if err := n.prop(ctx, path, activeIface, "State", &state); err != nil {
		return ActiveUnknown, fmt.Errorf("read the state of %s: %w", path, err)
	}
	return ActiveState(state), nil
}

// configAddresses reads an IP config object's addresses (AddressData),
// none when it cannot be read.
func (n nm) configAddresses(ctx context.Context, config dbus.ObjectPath, iface string) []string {
	var data []map[string]dbus.Variant
	if err := n.prop(ctx, config, iface, propAddressData, &data); err != nil {
		return nil
	}
	addresses := make([]string, 0, len(data))
	for _, entry := range data {
		if address, ok := entry["address"].Value().(string); ok {
			addresses = append(addresses, address)
		}
	}
	return addresses
}

// managerState reads NMState.
func (n nm) managerState(ctx context.Context) networkmanager.State {
	var state uint32
	if err := n.prop(ctx, networkmanager.Path, networkmanager.Interface, "State", &state); err != nil {
		return networkmanager.StateUnknown
	}
	return networkmanager.State(state)
}

// managed reports whether NetworkManager manages the device at path: a
// radio it leaves alone, an access point hostapd runs, is not one it
// scans or connects on.
func (n nm) managed(ctx context.Context, path dbus.ObjectPath) bool {
	var on bool
	return n.prop(ctx, path, deviceIface, "Managed", &on) == nil && on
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
	if err := n.object(path).CallWithContext(ctx, connectionIface+".GetSettings", 0).Store(&dict); err != nil {
		return nil, err
	}
	return dict, nil
}

// variantString reads a string variant, "" for anything else.
func variantString(v dbus.Variant) string {
	s, _ := v.Value().(string)
	return s
}

// stringDict reads an a{ss} variant (vpn.data, vpn.secrets).
func stringDict(v dbus.Variant) map[string]string {
	m, _ := v.Value().(map[string]string)
	return m
}

// dictReader reads the handful of fields the service pulls out of a
// connection dictionary.
type dictReader ConnectionDict

// str reads one string key of a section, "" when absent.
func (d dictReader) str(section, key string) string {
	return variantString(d[section][key])
}
