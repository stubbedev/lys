package network

import (
	"fmt"
	"sync"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
)

const fakeWifiPath = dbus.ObjectPath("/org/freedesktop/NetworkManager/Devices/1")

// fakeWifi is the fake NM's wireless device and its access points.
type fakeWifi struct {
	f     *fakeNM
	props *prop.Properties

	mu     sync.Mutex
	aps    []dbus.ObjectPath
	nextAP int
	scans  int
	// held leaves the scans asked for running until holdScans' finish.
	held bool
	// refusal, when set, is what a scan is answered with.
	refusal *dbus.Error
}

type fakeAP struct {
	ssid     string
	strength uint8
	flags    uint32
	wpa      uint32
	rsn      uint32
	bssid    string
}

// exportWifi puts the fake's wireless device on the bus.
func (f *fakeNM) exportWifi() {
	w := f.wifi
	if w == nil {
		w = &fakeWifi{f: f}
		f.wifi = w
	}
	props, err := prop.Export(f.conn, fakeWifiPath, prop.Map{
		nmbus.Device: {
			"DeviceType":       {Value: uint32(nmbus.DeviceWifi)},
			"State":            {Value: uint32(DeviceDisconnected), Emit: prop.EmitTrue},
			"ActiveConnection": {Value: rootPath, Emit: prop.EmitTrue},
			"Ip4Config":        {Value: rootPath, Emit: prop.EmitTrue},
			"HwAddress":        {Value: fakeWifiMAC},
			"Managed":          {Value: true},
		},
		nmbus.Wireless: {
			propLastScan:        {Value: int64(0), Emit: prop.EmitTrue},
			"ActiveAccessPoint": {Value: rootPath, Emit: prop.EmitTrue},
		},
	})
	must(f.t, err)
	w.props = props
	must(f.t, f.conn.Export(fakeWireless{w}, fakeWifiPath, nmbus.Wireless))
}

// addAP makes an access point visible.
func (w *fakeWifi) addAP(ap fakeAP) dbus.ObjectPath {
	w.mu.Lock()
	w.nextAP++
	path := dbus.ObjectPath(fmt.Sprintf("/org/freedesktop/NetworkManager/AccessPoint/%d", w.nextAP))
	w.aps = append(w.aps, path)
	w.mu.Unlock()
	_, err := prop.Export(w.f.conn, path, prop.Map{nmbus.AccessPoint: {
		"Ssid":      {Value: []byte(ap.ssid)},
		"Strength":  {Value: ap.strength},
		"Flags":     {Value: ap.flags},
		"WpaFlags":  {Value: ap.wpa},
		"RsnFlags":  {Value: ap.rsn},
		"Frequency": {Value: uint32(2412)},
		"HwAddress": {Value: ap.bssid},
	}})
	must(w.f.t, err)
	return path
}

// deviceState moves the device and signals it, StateChanged(new, old,
// reason).
func (w *fakeWifi) deviceState(state DeviceState, reason DeviceReason) {
	old, _ := w.props.GetMust(nmbus.Device, "State").(uint32)
	w.props.SetMust(nmbus.Device, "State", uint32(state))
	must(w.f.t, w.f.conn.Emit(fakeWifiPath, nmbus.Device+".StateChanged", uint32(state), old, uint32(reason)))
}

type fakeWireless struct{ w *fakeWifi }

func (x fakeWireless) GetAllAccessPoints() ([]dbus.ObjectPath, *dbus.Error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	return append([]dbus.ObjectPath(nil), x.w.aps...), nil
}

func (x fakeWireless) RequestScan(map[string]dbus.Variant) *dbus.Error {
	done, refused := x.w.f.serve()
	if refused != nil {
		return refused
	}
	defer done()
	x.w.mu.Lock()
	x.w.scans++
	held, refusal := x.w.held, x.w.refusal
	x.w.mu.Unlock()
	if refusal != nil {
		return refusal
	}
	if !held {
		x.w.finishScan()
	}
	return nil
}

// finishScan says the scans asked for are done, as NM does.
func (w *fakeWifi) finishScan() {
	w.props.SetMust(nmbus.Wireless, propLastScan, int64(w.scanCount()))
}

// holdScans leaves the scans asked for from now on running until
// finish.
func (w *fakeWifi) holdScans() (finish func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.held = true
	return w.finishScan
}

func (w *fakeWifi) refuseScans(with *dbus.Error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.refusal = with
}

func (w *fakeWifi) scanCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.scans
}

const (
	fakeWiredPath = dbus.ObjectPath("/org/freedesktop/NetworkManager/Devices/2")
	fakeGateway   = "192.0.2.1"
	fakeDNS       = "192.0.2.53"
	fakeWiredMAC  = "AA:BB:CC:00:00:02"
	fakeWifiMAC   = "AA:BB:CC:00:00:01"
)

const fakeAccessPointRadio = dbus.ObjectPath("/org/freedesktop/NetworkManager/Devices/3")

// exportUnmanagedRadio lists, before the managed one, a wireless device
// NetworkManager leaves alone, as hostapd's radio is.
func (f *fakeNM) exportUnmanagedRadio() {
	_, err := prop.Export(f.conn, fakeAccessPointRadio, prop.Map{nmbus.Device: {
		"DeviceType": {Value: uint32(nmbus.DeviceWifi)},
		"State":      {Value: uint32(DeviceUnmanaged)},
		"Managed":    {Value: false},
	}})
	must(f.t, err)
	f.mu.Lock()
	f.unmanagedRadio = true
	f.mu.Unlock()
}

// exportIP4 puts an IP4Config object carrying addr on the bus.
func (f *fakeNM) exportIP4(path dbus.ObjectPath, addr string) {
	_, err := prop.Export(f.conn, path, prop.Map{nmbus.IP4Config: {
		propAddressData: {Value: []map[string]dbus.Variant{
			{"address": dbus.MakeVariant(addr), "prefix": dbus.MakeVariant(uint32(24))},
		}},
		"Gateway":        {Value: fakeGateway},
		"NameserverData": {Value: []map[string]dbus.Variant{{"address": dbus.MakeVariant(fakeDNS)}}},
	}})
	must(f.t, err)
}

// exportWired adds an activated ethernet device at speed Mb/s with addr.
func (f *fakeNM) exportWired(speed uint32, addr string) {
	cfg := dbus.ObjectPath("/org/freedesktop/NetworkManager/IP4Config/2")
	f.exportIP4(cfg, addr)
	_, err := prop.Export(f.conn, fakeWiredPath, prop.Map{
		nmbus.Device: {
			"DeviceType": {Value: uint32(nmbus.DeviceEthernet)},
			"State":      {Value: uint32(DeviceActivated)},
			"Ip4Config":  {Value: cfg},
			"HwAddress":  {Value: fakeWiredMAC},
			"Managed":    {Value: true},
		},
		nmbus.Wired: {"Speed": {Value: speed}},
	})
	must(f.t, err)
	f.mu.Lock()
	f.wired = true
	f.mu.Unlock()
}

// associate makes ap the wifi's active access point with addr, activated.
func (w *fakeWifi) associate(ap dbus.ObjectPath, addr string) {
	cfg := dbus.ObjectPath("/org/freedesktop/NetworkManager/IP4Config/1")
	w.f.exportIP4(cfg, addr)
	w.props.SetMust(nmbus.Wireless, "ActiveAccessPoint", ap)
	w.props.SetMust(nmbus.Device, "Ip4Config", cfg)
	w.deviceState(DeviceActivated, 0)
}
