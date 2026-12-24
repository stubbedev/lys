// Package network reads NetworkManager state over the system D-Bus:
// overall state, wifi (enabled flag, active AP ssid and strength), wired
// (activated device), with StateChanged/PropertiesChanged ticks.
package network

import (
	"context"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Status is a device's connectivity (NetworkStatus), ordered so the
// better of two is the greater.
type Status int

// Statuses.
const (
	StatusDisconnected Status = iota
	StatusConnecting
	StatusConnected
)

// statusOf maps a device state to a status: activated is
// connected, prepare through secondaries is connecting, and every
// other state (unmanaged, unavailable, disconnected, deactivating,
// failed) is disconnected.
func statusOf(s DeviceState) Status {
	switch s {
	case DeviceActivated:
		return StatusConnected
	case DevicePrepare, DeviceConfig, DeviceNeedAuth, DeviceIPConfig, DeviceIPCheck, DeviceSecondaries:
		return StatusConnecting
	}
	return StatusDisconnected
}

// Connectivity is NM's Connectivity: how far the connection reaches,
// ordered so the better of two is the greater.
type Connectivity int

// Connectivities, NM's values.
const (
	ConnectivityUnknown Connectivity = iota
	ConnectivityNone
	ConnectivityPortal
	ConnectivityLimited
	ConnectivityFull
	ConnectivitySite
)

// connectivityOf maps NM's Connectivity value to a Connectivity; a
// value NM does not define is unknown.
func connectivityOf(v uint32) Connectivity {
	switch Connectivity(v) {
	case ConnectivityUnknown, ConnectivityNone, ConnectivityPortal, ConnectivityLimited, ConnectivityFull, ConnectivitySite:
		return Connectivity(v)
	}
	return ConnectivityUnknown
}

// ConnectionType is NM's PrimaryConnectionType.
type ConnectionType int

// Connection types; ConnectionOther is any type without its own.
const (
	ConnectionNone ConnectionType = iota
	ConnectionWifi
	ConnectionWired
	ConnectionVPN
	ConnectionWireGuard
	ConnectionBluetooth
	ConnectionOther
)

// What connection.type holds, beside WireGuard, and the setting of a profile
// that holds what is particular to the type.
const (
	TypeWifi     = "802-11-wireless"
	TypeEthernet = "802-3-ethernet"
	// TypeVPN is a VPN that a plugin carries.
	TypeVPN = "vpn"
)

// SettingWifiSecurity is the setting that holds how a Wi-Fi network is secured.
const SettingWifiSecurity = "802-11-wireless-security"

// connectionTypeOf parses a PrimaryConnectionType; "" is no primary
// connection.
func connectionTypeOf(nm string) ConnectionType {
	switch nm {
	case "":
		return ConnectionNone
	case TypeWifi:
		return ConnectionWifi
	case TypeEthernet:
		return ConnectionWired
	case TypeVPN:
		return ConnectionVPN
	case WireGuard:
		return ConnectionWireGuard
	case "bluetooth":
		return ConnectionBluetooth
	}
	return ConnectionOther
}

// Snapshot is one network state read.
type Snapshot struct {
	// WifiEnabled is NM's WirelessEnabled.
	WifiEnabled bool
	// Primary is the type of NM's primary connection.
	Primary ConnectionType
	// Connectivity is how far that connection reaches: whether the
	// link carries anything, and whether it asks for a sign-in.
	Connectivity Connectivity
	// HasWifi and HasWired report a wireless and an ethernet device;
	// Wifi and Wired are their connectivity, the best device's when
	// there are several.
	HasWifi, HasWired bool
	Wifi, Wired       Status
	// The active access point's SSID, strength, and frequency (MHz),
	// and the device's first IPv4 address, when wifi is connected.
	WifiSSID      string
	WifiStrength  uint8
	WifiFrequency uint32
	WifiIP4       string
	// The link speed in Mb/s and first IPv4 address, when wired is
	// connected.
	WiredSpeed uint32
	WiredIP4   string
}

// Source is the module's seam.
type Source interface {
	Read(ctx context.Context) (Snapshot, error)
	// Subscribe ticks on NM state changes. The channel closes when ctx
	// completes; stop releases the match and reports what releasing it
	// met.
	Subscribe(ctx context.Context) (<-chan struct{}, func() error, error)
}

// System reads the real NetworkManager.
type System struct {
	conn *dbus.Conn
}

// NewOn reads NetworkManager over conn, which stays the caller's.
func NewOn(conn *dbus.Conn) *System { return &System{conn: conn} }

func (s *System) prop(ctx context.Context, iface, name string, out any) error {
	obj := s.conn.Object(networkmanager.BusName, networkmanager.Path)
	return obj.CallWithContext(ctx, dbusx.MethodGet, 0, iface, name).Store(out)
}

// Read collects the snapshot.
func (s *System) Read(ctx context.Context) (Snapshot, error) {
	snap := Snapshot{}
	// WirelessEnabled and Connectivity are best-effort: a property NM
	// does not report leaves wifi absent and the connectivity unknown,
	// not fatal.
	_ = s.prop(ctx, networkmanager.Interface, "WirelessEnabled", &snap.WifiEnabled)
	var connectivity uint32
	_ = s.prop(ctx, networkmanager.Interface, "Connectivity", &connectivity)
	snap.Connectivity = connectivityOf(connectivity)
	var primary string
	if err := s.prop(ctx, networkmanager.Interface, "PrimaryConnectionType", &primary); err != nil {
		return snap, fmt.Errorf("network: PrimaryConnectionType: %w", err)
	}
	snap.Primary = connectionTypeOf(primary)

	var devices []dbus.ObjectPath
	obj := s.conn.Object(networkmanager.BusName, networkmanager.Path)
	if err := obj.CallWithContext(ctx, networkmanager.Interface+".GetDevices", 0).Store(&devices); err != nil {
		return snap, fmt.Errorf("network: GetDevices: %w", err)
	}
	for _, devicePath := range devices {
		if !(nm{s.conn}).managed(ctx, devicePath) {
			continue
		}
		dev := s.conn.Object(networkmanager.BusName, devicePath)
		var deviceType uint32
		if err := dev.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.Device, "DeviceType").Store(&deviceType); err != nil {
			continue
		}
		var state uint32
		if err := dev.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.Device, "State").Store(&state); err != nil {
			continue
		}
		status := statusOf(DeviceState(state))
		switch deviceType {
		case nmbus.DeviceEthernet:
			snap.HasWired = true
			if status == StatusConnected && snap.Wired != StatusConnected {
				_ = dev.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.Wired, "Speed").Store(&snap.WiredSpeed)
				snap.WiredIP4 = s.ip4(ctx, dev)
			}
			snap.Wired = max(snap.Wired, status)
		case nmbus.DeviceWifi:
			snap.HasWifi = true
			if status != StatusConnected || snap.Wifi == StatusConnected {
				snap.Wifi = max(snap.Wifi, status)
				continue
			}
			snap.Wifi = StatusConnected
			var ap dbus.ObjectPath
			// ActiveAccessPoint is a Device.Wireless property, not a
			// Device one.
			if err := dev.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.Wireless, "ActiveAccessPoint").Store(&ap); err != nil || ap == "/" {
				continue
			}
			apObj := s.conn.Object(networkmanager.BusName, ap)
			var ssidBytes []byte
			var strength uint8
			if err := apObj.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.AccessPoint, "Ssid").Store(&ssidBytes); err != nil {
				continue
			}
			_ = apObj.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.AccessPoint, "Strength").Store(&strength)
			_ = apObj.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.AccessPoint, "Frequency").Store(&snap.WifiFrequency)
			snap.WifiIP4 = s.ip4(ctx, dev)
			snap.WifiSSID = strings.TrimRight(string(ssidBytes), "\x00")
			snap.WifiStrength = strength
		}
	}
	return snap, nil
}

// Subscribe ticks on NM's StateChanged and on property changes of the
// manager object.
func (s *System) Subscribe(ctx context.Context) (<-chan struct{}, func() error, error) {
	return s.ticks(ctx, managerRoutes)
}

// SubscribeActive ticks as Subscribe does, and on each active connection
// moving to another state, which the manager's properties do not show.
func (s *System) SubscribeActive(ctx context.Context) (<-chan struct{}, func() error, error) {
	return s.ticks(ctx, func(changed func()) []dbusx.Route {
		return append(managerRoutes(changed),
			dbusx.OnUnder(activeStateChanged, activeConnectionsPath, func(dbus.ObjectPath, activeStateChange, dbus.Sequence) error {
				changed()
				return nil
			}))
	})
}

func (s *System) ticks(ctx context.Context, routes func(changed func()) []dbusx.Route) (<-chan struct{}, func() error, error) {
	ticks, stop, err := dbusx.Ticks(ctx, s.conn, dbusx.FromOwner(networkmanager.BusName), "network", routes)
	if err != nil {
		return nil, nil, fmt.Errorf("network: %w", err)
	}
	return ticks, stop, nil
}

// managerStateChange is what the manager's StateChanged carries.
type managerStateChange struct {
	State uint32 `dbus:"state"`
}

var managerStateChanged = dbusx.NewSignal[managerStateChange](networkmanager.Interface, "StateChanged")

// managerRoutes call changed for the manager's own changes: its state,
// and the properties of its interface.
func managerRoutes(changed func()) []dbusx.Route {
	return []dbusx.Route{
		dbusx.On(managerStateChanged, networkmanager.Path, func(managerStateChange, dbus.Sequence) error {
			changed()
			return nil
		}),
		dbusx.On(dbusx.PropertiesChanged, networkmanager.Path, func(dbusx.ChangedProperties, dbus.Sequence) error {
			changed()
			return nil
		}).WithArg0(networkmanager.Interface),
	}
}

// Link is a kind of network device a detail read asks about.
type Link int

// Links.
const (
	LinkWired Link = iota
	LinkWifi
)

var linkDeviceTypes = map[Link]uint32{LinkWired: nmbus.DeviceEthernet, LinkWifi: nmbus.DeviceWifi}

// LinkDetails is what a connected device's link carries beyond its
// status: its hardware address, its IPv4 gateway, the DNS servers it
// was given and its first IPv6 address.
type LinkDetails struct {
	HardwareAddress string
	Gateway         string
	DNS             []string
	IP6             string
}

// Details reads the first connected device of kind; false when none
// of that kind is connected.
func (s *System) Details(ctx context.Context, kind Link) (LinkDetails, bool, error) {
	var devices []dbus.ObjectPath
	if err := s.conn.Object(networkmanager.BusName, networkmanager.Path).CallWithContext(ctx, networkmanager.Interface+".GetDevices", 0).Store(&devices); err != nil {
		return LinkDetails{}, false, fmt.Errorf("network: GetDevices: %w", err)
	}
	n := nm{s.conn}
	for _, path := range devices {
		var deviceType, state uint32
		if n.prop(ctx, path, nmbus.Device, "DeviceType", &deviceType) != nil || deviceType != linkDeviceTypes[kind] || !n.managed(ctx, path) {
			continue
		}
		if n.prop(ctx, path, nmbus.Device, "State", &state) != nil || statusOf(DeviceState(state)) != StatusConnected {
			continue
		}
		var d LinkDetails
		if err := n.prop(ctx, path, nmbus.Device, "HwAddress", &d.HardwareAddress); err != nil {
			return LinkDetails{}, false, fmt.Errorf("network: the hardware address of %s: %w", path, err)
		}
		var ip4, ip6 dbus.ObjectPath
		if n.prop(ctx, path, nmbus.Device, "Ip4Config", &ip4) == nil && ip4 != rootPath && ip4 != "" {
			_ = n.prop(ctx, ip4, nmbus.IP4Config, "Gateway", &d.Gateway)
			var servers []map[string]dbus.Variant
			if n.prop(ctx, ip4, nmbus.IP4Config, "NameserverData", &servers) == nil {
				for _, srv := range servers {
					if addr, ok := srv["address"].Value().(string); ok {
						d.DNS = append(d.DNS, addr)
					}
				}
			}
		}
		if n.prop(ctx, path, nmbus.Device, "Ip6Config", &ip6) == nil && ip6 != rootPath && ip6 != "" {
			if addrs := n.configAddresses(ctx, ip6, nmbus.IP6Config); len(addrs) > 0 {
				d.IP6 = addrs[0]
			}
		}
		return d, true, nil
	}
	return LinkDetails{}, false, nil
}

// ip4 is a device's first IPv4 address (Ip4Config's AddressData), ""
// when it has none.
func (s *System) ip4(ctx context.Context, dev dbus.BusObject) string {
	var cfg dbus.ObjectPath
	if err := dev.CallWithContext(ctx, dbusx.MethodGet, 0, nmbus.Device, "Ip4Config").Store(&cfg); err != nil || cfg == "/" || cfg == "" {
		return ""
	}
	for _, addr := range (nm{s.conn}).configAddresses(ctx, cfg, nmbus.IP4Config) {
		if addr != "" {
			return addr
		}
	}
	return ""
}
