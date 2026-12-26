// Package network reads NetworkManager state over the system D-Bus:
// overall state, wifi (enabled flag, active AP ssid and strength), wired
// (activated device), with StateChanged/PropertiesChanged ticks.
package network

import (
	"context"
	"fmt"
	"slices"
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

// Read collects the snapshot. A property NM does not report reads as its
// zero, and a device or an access point NM takes away meanwhile as absent;
// what NM cannot be asked fails the read.
func (s *System) Read(ctx context.Context) (Snapshot, error) {
	snap, err := s.read(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("network: read NetworkManager's state: %w", err)
	}
	return snap, nil
}

func (s *System) read(ctx context.Context) (Snapshot, error) {
	n := nm{s.conn}
	var snap Snapshot
	var connectivity uint32
	var primary string
	err := n.read(ctx, networkmanager.Path, networkmanager.Interface,
		into("WirelessEnabled", &snap.WifiEnabled),
		into("Connectivity", &connectivity),
		into("PrimaryConnectionType", &primary))
	if err != nil {
		return snap, err
	}
	snap.Connectivity, snap.Primary = connectivityOf(connectivity), connectionTypeOf(primary)
	devices, err := n.managedDevices(ctx)
	if err != nil {
		return snap, err
	}
	for _, d := range devices {
		status := statusOf(d.state)
		switch d.kind {
		case nmbus.DeviceEthernet:
			if status == StatusConnected && snap.Wired != StatusConnected {
				if snap.WiredSpeed, snap.WiredIP4, err = n.wiredLink(ctx, d); err != nil {
					return snap, err
				}
			}
			snap.HasWired, snap.Wired = true, max(snap.Wired, status)
		case nmbus.DeviceWifi:
			if status == StatusConnected && snap.Wifi != StatusConnected {
				ap, ip4, err := n.wifiLink(ctx, d)
				if err != nil {
					return snap, err
				}
				snap.WifiSSID, snap.WifiStrength, snap.WifiFrequency = strings.TrimRight(string(ap.SSID), "\x00"), ap.Strength, ap.Frequency
				snap.WifiIP4 = ip4
			}
			snap.HasWifi, snap.Wifi = true, max(snap.Wifi, status)
		}
	}
	return snap, nil
}

// wiredLink is the speed of a connected ethernet device in Mb/s, and its
// first IPv4 address.
func (n nm) wiredLink(ctx context.Context, d device) (speed uint32, ip4 string, err error) {
	if err := unlessGone(n.read(ctx, d.path, nmbus.Wired, into("Speed", &speed))); err != nil {
		return 0, "", err
	}
	config, err := n.ipConfig(ctx, d.ip4, nmbus.IP4Config)
	return speed, config.address(), err
}

// wifiLink is the access point a connected wireless device is on, the zero
// one while it is between two, and the device's first IPv4 address.
func (n nm) wifiLink(ctx context.Context, d device) (ap AccessPoint, ip4 string, err error) {
	ap, _, err = n.activeAccessPoint(ctx, d.path)
	if err != nil {
		return AccessPoint{}, "", err
	}
	config, err := n.ipConfig(ctx, d.ip4, nmbus.IP4Config)
	return ap, config.address(), err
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
	details, connected, err := (nm{s.conn}).linkDetails(ctx, linkDeviceTypes[kind])
	if err != nil {
		return LinkDetails{}, false, fmt.Errorf("network: read a link's details: %w", err)
	}
	return details, connected, nil
}

func (n nm) linkDetails(ctx context.Context, kind uint32) (LinkDetails, bool, error) {
	devices, err := n.managedDevices(ctx)
	if err != nil {
		return LinkDetails{}, false, err
	}
	i := slices.IndexFunc(devices, func(d device) bool { return d.kind == kind && statusOf(d.state) == StatusConnected })
	if i < 0 {
		return LinkDetails{}, false, nil
	}
	d := devices[i]
	ip4, err := n.ipConfig(ctx, d.ip4, nmbus.IP4Config)
	if err != nil {
		return LinkDetails{}, false, err
	}
	ip6, err := n.ipConfig(ctx, d.ip6, nmbus.IP6Config)
	if err != nil {
		return LinkDetails{}, false, err
	}
	return LinkDetails{HardwareAddress: d.hardwareAddress, Gateway: ip4.gateway, DNS: ip4.nameservers, IP6: ip6.address()}, true, nil
}
