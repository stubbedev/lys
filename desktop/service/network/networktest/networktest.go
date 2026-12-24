// Package networktest runs a NetworkManager of its own on a private bus.
package networktest

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
)

// NetworkManager is org.freedesktop.NetworkManager on a private bus:
// saved profiles that come up when they are activated, and the devices a
// test adds. A profile for a Wi-Fi network comes up only with the password
// of that network.
type NetworkManager struct {
	t *testing.T
	// Bus is the private bus, and conn the connection NetworkManager is on.
	Bus  *dbustest.Bus
	conn *dbus.Conn

	manager, wifi *prop.Properties

	mu       sync.Mutex
	made     int
	devices  []dbus.ObjectPath
	points   []point
	profiles map[dbus.ObjectPath]network.ConnectionDict
	order    []dbus.ObjectPath
	active   map[dbus.ObjectPath]dbus.ObjectPath
}

// AccessPoint is one that is heard. It is open without a password.
type AccessPoint struct {
	Name     string
	Strength uint8
	Password string
}

type point struct {
	AccessPoint
	path dbus.ObjectPath
}

const (
	root      = dbus.ObjectPath("/")
	wifiPath  = networkmanager.Path + "/Devices/1"
	wiredPath = networkmanager.Path + "/Devices/2"
	ip4Path   = networkmanager.Path + "/IP4Config/1"
)

// What every network gives a device, and the hardware addresses of the
// devices.
const (
	Address  = "192.0.2.10"
	Gateway  = "192.0.2.1"
	DNS      = "192.0.2.53"
	WifiMAC  = "AA:BB:CC:00:00:01"
	WiredMAC = "AA:BB:CC:00:00:02"
)

// Start is a NetworkManager without a device and without a profile.
func Start(t *testing.T) *NetworkManager {
	t.Helper()
	bus := dbustest.Start(t)
	f := &NetworkManager{
		t: t, Bus: bus, conn: bus.Conn(t),
		profiles: make(map[dbus.ObjectPath]network.ConnectionDict),
		active:   make(map[dbus.ObjectPath]dbus.ObjectPath),
	}
	f.manager = f.properties(networkmanager.Path, prop.Map{networkmanager.Interface: {
		"ActiveConnections":     {Value: []dbus.ObjectPath{}, Emit: prop.EmitTrue},
		"State":                 {Value: uint32(networkmanager.StateDisconnected), Emit: prop.EmitTrue},
		"WirelessEnabled":       {Value: true, Writable: true, Emit: prop.EmitTrue},
		"Connectivity":          {Value: uint32(network.ConnectivityNone), Emit: prop.EmitTrue},
		"PrimaryConnectionType": {Value: "", Emit: prop.EmitTrue},
		"PrimaryConnection":     {Value: root, Emit: prop.EmitTrue},
	}})
	f.export(manager{f}, networkmanager.Path, networkmanager.Interface)
	f.export(settings{f}, nmbus.SettingsPath, nmbus.Settings)
	f.properties(ip4Path, prop.Map{nmbus.IP4Config: {
		"AddressData":    {Value: []map[string]dbus.Variant{{"address": dbus.MakeVariant(Address)}}},
		"Gateway":        {Value: Gateway},
		"NameserverData": {Value: []map[string]dbus.Variant{{"address": dbus.MakeVariant(DNS)}}},
	}})
	if reply, err := f.conn.RequestName(networkmanager.BusName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", networkmanager.BusName, reply, err)
	}
	return f
}

func (f *NetworkManager) export(methods any, path dbus.ObjectPath, iface string) {
	f.t.Helper()
	if err := f.conn.Export(methods, path, iface); err != nil {
		f.t.Fatal(err)
	}
}

func (f *NetworkManager) properties(path dbus.ObjectPath, props prop.Map) *prop.Properties {
	f.t.Helper()
	exported, err := prop.Export(f.conn, path, props)
	if err != nil {
		f.t.Fatal(err)
	}
	return exported
}

func (f *NetworkManager) emit(path dbus.ObjectPath, signal string, values ...any) {
	if err := f.conn.Emit(path, signal, values...); err != nil {
		f.t.Errorf("emit %s: %v", signal, err)
	}
}

func (f *NetworkManager) next(kind string) dbus.ObjectPath {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.made++
	return dbus.ObjectPath(fmt.Sprintf("%s/%s/%d", networkmanager.Path, kind, f.made))
}

func device(kind int, state network.DeviceState, config dbus.ObjectPath, mac string) map[string]*prop.Prop {
	return map[string]*prop.Prop{
		"DeviceType":       {Value: uint32(kind)}, //nolint:gosec // one of two small constants
		"State":            {Value: uint32(state), Emit: prop.EmitTrue},
		"ActiveConnection": {Value: root, Emit: prop.EmitTrue},
		"Ip4Config":        {Value: config, Emit: prop.EmitTrue},
		"HwAddress":        {Value: mac},
		"Managed":          {Value: true},
	}
}

// AddWired adds an ethernet device that is connected at speed Mbit/s.
func (f *NetworkManager) AddWired(speed uint32) {
	f.t.Helper()
	f.properties(wiredPath, prop.Map{
		nmbus.Device: device(nmbus.DeviceEthernet, network.DeviceActivated, ip4Path, WiredMAC),
		nmbus.Wired:  {"Speed": {Value: speed}},
	})
	f.mu.Lock()
	f.devices = append(f.devices, wiredPath)
	f.mu.Unlock()
	f.primary(network.TypeEthernet)
}

// AddWifi adds a wireless device that hears points.
func (f *NetworkManager) AddWifi(points ...AccessPoint) {
	f.t.Helper()
	f.wifi = f.properties(wifiPath, prop.Map{
		nmbus.Device: device(nmbus.DeviceWifi, network.DeviceDisconnected, root, WifiMAC),
		nmbus.Wireless: {
			"LastScan":          {Value: int64(0), Emit: prop.EmitTrue},
			"ActiveAccessPoint": {Value: root, Emit: prop.EmitTrue},
		},
	})
	f.export(wireless{f}, wifiPath, nmbus.Wireless)
	for _, p := range points {
		path := f.next("AccessPoint")
		var flags, rsn uint32
		if p.Password != "" {
			flags, rsn = nmbus.APPrivacy, nmbus.KeyMgmtPSK
		}
		f.properties(path, prop.Map{nmbus.AccessPoint: {
			"Ssid":      {Value: []byte(p.Name)},
			"Strength":  {Value: p.Strength},
			"Flags":     {Value: flags},
			"WpaFlags":  {Value: uint32(0)},
			"RsnFlags":  {Value: rsn},
			"Frequency": {Value: uint32(2412)},
			"HwAddress": {Value: ""},
		}})
		f.points = append(f.points, point{AccessPoint: p, path: path})
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devices = append(f.devices, wifiPath)
}

// Save keeps a profile of the NetworkManager type kind.
func (f *NetworkManager) Save(uuid, name, kind string) {
	f.t.Helper()
	f.save(network.ConnectionDict{"connection": {
		"uuid": dbus.MakeVariant(uuid), "id": dbus.MakeVariant(name), "type": dbus.MakeVariant(kind),
	}})
}

// SaveWifi keeps the profile of a Wi-Fi network.
func (f *NetworkManager) SaveWifi(uuid, name, password string) {
	f.t.Helper()
	f.save(network.ConnectionDict{
		"connection": {
			"uuid": dbus.MakeVariant(uuid), "id": dbus.MakeVariant(name), "type": dbus.MakeVariant(network.TypeWifi),
		},
		network.TypeWifi:            {"ssid": dbus.MakeVariant([]byte(name))},
		network.SettingWifiSecurity: {"psk": dbus.MakeVariant(password)},
	})
}

func (f *NetworkManager) save(dict network.ConnectionDict) dbus.ObjectPath {
	path := f.next("Settings")
	f.mu.Lock()
	f.profiles[path] = dict
	f.order = append(f.order, path)
	f.mu.Unlock()
	f.export(profile{f, path}, path, nmbus.Connection)
	return path
}

// Saved are the names of the profiles, in the order they were made.
func (f *NetworkManager) Saved() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, len(f.order))
	for i, path := range f.order {
		names[i] = text(f.profiles[path], "connection", "id")
	}
	return names
}

func text(dict network.ConnectionDict, section, key string) string {
	s, _ := dict[section][key].Value().(string)
	return s
}

func (f *NetworkManager) primary(kind string) {
	state, reach := networkmanager.StateConnectedGlobal, network.ConnectivityFull
	if kind == "" {
		state, reach = networkmanager.StateDisconnected, network.ConnectivityNone
	}
	f.manager.SetMust(networkmanager.Interface, "PrimaryConnectionType", kind)
	f.manager.SetMust(networkmanager.Interface, "Connectivity", uint32(reach))
	f.manager.SetMust(networkmanager.Interface, "State", uint32(state))
	f.emit(networkmanager.Path, networkmanager.Interface+".StateChanged", uint32(state))
}

func (f *NetworkManager) publishActive() {
	f.mu.Lock()
	paths := make([]dbus.ObjectPath, 0, len(f.active))
	for path := range f.active {
		paths = append(paths, path)
	}
	f.mu.Unlock()
	slices.Sort(paths)
	f.manager.SetMust(networkmanager.Interface, "ActiveConnections", paths)
}

// heard is the access point of the network called name.
func (f *NetworkManager) heard(name string) (point, bool) {
	i := slices.IndexFunc(f.points, func(p point) bool { return p.Name == name })
	if i < 0 {
		return point{}, false
	}
	return f.points[i], true
}

func (f *NetworkManager) activate(saved dbus.ObjectPath) (dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	dict, ok := f.profiles[saved]
	f.mu.Unlock()
	if !ok {
		return "", dbus.NewError("org.freedesktop.NetworkManager.UnknownConnection", []any{"no such connection"})
	}
	path := f.next("ActiveConnection")
	props := f.properties(path, prop.Map{nmbus.Active: {
		"Uuid":       {Value: text(dict, "connection", "uuid")},
		"Connection": {Value: saved},
		"State":      {Value: uint32(network.ActiveActivating), Emit: prop.EmitTrue},
	}})
	f.mu.Lock()
	f.active[path] = saved
	f.mu.Unlock()
	f.publishActive()
	kind := text(dict, "connection", "type")
	if kind == network.TypeWifi && !f.associate(dict, path) {
		f.end(path, network.ReasonNoSecrets)
		return path, nil
	}
	props.SetMust(nmbus.Active, "State", uint32(network.ActiveActivated))
	f.emit(path, nmbus.Active+".StateChanged", uint32(network.ActiveActivated), uint32(network.ReasonNone))
	f.primary(kind)
	return path, nil
}

// associate takes the wireless device to the network of dict, and reports
// whether its password let it in.
func (f *NetworkManager) associate(dict network.ConnectionDict, active dbus.ObjectPath) bool {
	ssid, _ := dict[network.TypeWifi]["ssid"].Value().([]byte)
	at, heard := f.heard(string(ssid))
	f.move(network.DevicePrepare, network.DeviceReasonNone)
	switch {
	case !heard:
		f.move(network.DeviceFailed, network.DeviceReasonSSIDNotFound)
		return false
	case at.Password != text(dict, network.SettingWifiSecurity, "psk"):
		f.move(network.DeviceFailed, network.DeviceReasonNoSecrets)
		return false
	}
	f.wifi.SetMust(nmbus.Wireless, "ActiveAccessPoint", at.path)
	f.wifi.SetMust(nmbus.Device, "ActiveConnection", active)
	f.wifi.SetMust(nmbus.Device, "Ip4Config", ip4Path)
	f.move(network.DeviceActivated, network.DeviceReasonNone)
	return true
}

func (f *NetworkManager) move(state network.DeviceState, reason network.DeviceReason) {
	old, _ := f.wifi.GetMust(nmbus.Device, "State").(uint32)
	f.wifi.SetMust(nmbus.Device, "State", uint32(state))
	f.emit(wifiPath, nmbus.Device+".StateChanged", uint32(state), old, uint32(reason))
}

func (f *NetworkManager) end(active dbus.ObjectPath, reason network.ActiveReason) {
	f.mu.Lock()
	delete(f.active, active)
	f.mu.Unlock()
	f.publishActive()
	f.emit(active, nmbus.Active+".StateChanged", uint32(network.ActiveDeactivated), uint32(reason))
}

type manager struct{ f *NetworkManager }

func (m manager) GetDevices() ([]dbus.ObjectPath, *dbus.Error) {
	m.f.mu.Lock()
	defer m.f.mu.Unlock()
	return slices.Clone(m.f.devices), nil
}

func (m manager) ActivateConnection(saved, _, _ dbus.ObjectPath) (dbus.ObjectPath, *dbus.Error) {
	return m.f.activate(saved)
}

func (m manager) AddAndActivateConnection(dict network.ConnectionDict, _, _ dbus.ObjectPath) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	saved := m.f.save(dict)
	m.f.mu.Lock()
	if _, ok := dict["connection"]["uuid"]; !ok {
		dict["connection"]["uuid"] = dbus.MakeVariant(string(saved))
	}
	m.f.mu.Unlock()
	active, err := m.f.activate(saved)
	return saved, active, err
}

func (m manager) DeactivateConnection(active dbus.ObjectPath) *dbus.Error {
	if m.f.wifi != nil && m.f.wifi.GetMust(nmbus.Device, "ActiveConnection") == active {
		m.f.wifi.SetMust(nmbus.Wireless, "ActiveAccessPoint", root)
		m.f.wifi.SetMust(nmbus.Device, "ActiveConnection", root)
		m.f.wifi.SetMust(nmbus.Device, "Ip4Config", root)
		m.f.move(network.DeviceDisconnected, network.DeviceReasonUserRequested)
	}
	m.f.end(active, network.ReasonUserDisconnected)
	m.f.primary("")
	return nil
}

type settings struct{ f *NetworkManager }

func (s settings) ListConnections() ([]dbus.ObjectPath, *dbus.Error) {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	return slices.Clone(s.f.order), nil
}

type profile struct {
	f    *NetworkManager
	path dbus.ObjectPath
}

func (p profile) GetSettings() (network.ConnectionDict, *dbus.Error) {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	shown := make(network.ConnectionDict, len(p.f.profiles[p.path]))
	for section, values := range p.f.profiles[p.path] {
		if section != network.SettingWifiSecurity {
			shown[section] = values
		}
	}
	return shown, nil
}

func (p profile) Update(dict network.ConnectionDict) *dbus.Error {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	if _, given := dict[network.SettingWifiSecurity]; !given {
		if kept, ok := p.f.profiles[p.path][network.SettingWifiSecurity]; ok {
			dict[network.SettingWifiSecurity] = kept
		}
	}
	p.f.profiles[p.path] = dict
	return nil
}

func (p profile) Delete() *dbus.Error {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	delete(p.f.profiles, p.path)
	p.f.order = slices.DeleteFunc(p.f.order, func(path dbus.ObjectPath) bool { return path == p.path })
	return nil
}

type wireless struct{ f *NetworkManager }

func (w wireless) GetAllAccessPoints() ([]dbus.ObjectPath, *dbus.Error) {
	paths := make([]dbus.ObjectPath, len(w.f.points))
	for i, p := range w.f.points {
		paths[i] = p.path
	}
	return paths, nil
}

func (w wireless) RequestScan(map[string]dbus.Variant) *dbus.Error {
	last, _ := w.f.wifi.GetMust(nmbus.Wireless, "LastScan").(int64)
	w.f.wifi.SetMust(nmbus.Wireless, "LastScan", last+1)
	return nil
}
