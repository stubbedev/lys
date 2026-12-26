package bar

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/network"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// launcherWifiDevice is the wireless device the launcher's Wi-Fi source
// drives (*network.Wifi).
type launcherWifiDevice interface {
	AccessPoints(ctx context.Context) ([]network.AccessPoint, error)
	ActiveSSID(ctx context.Context) (string, error)
	KnownSSIDs() map[string]bool
	ConnectAndWait(ctx context.Context, ap dbus.ObjectPath, password string, progress func(network.DeviceState)) error
	Disconnect(ctx context.Context) error
	Forget(ctx context.Context, ssid string) error
}

// launcherWifi is the wireless device as the launcher's Wi-Fi source
// reads it: each network once, at its strongest access point, in the
// network dropdown's words and icons.
type launcherWifi struct{ dev launcherWifiDevice }

func (w launcherWifi) Networks(ctx context.Context) ([]search.WifiNetwork, error) {
	aps, err := w.dev.AccessPoints(ctx)
	if err != nil {
		return nil, err
	}
	active, err := w.dev.ActiveSSID(ctx)
	if err != nil {
		return nil, err
	}
	known := w.dev.KnownSSIDs()
	visible := sortedUniqueAccessPoints(aps, "", known)
	out := make([]search.WifiNetwork, 0, len(visible)+len(known))
	inRange := make(map[string]bool, len(visible))
	for _, ap := range visible {
		inRange[ap.ssid] = true
		out = append(out, search.WifiNetwork{
			SSID: ap.ssid, Security: securityLabel(ap.security), Icon: signalStrengthIcon(ap.strength).Name, Strength: ap.strength,
			InRange: true, Saved: ap.known, Connected: ap.ssid == active, Join: ap.join(),
		})
	}
	var away []string
	for name := range known {
		if !inRange[name] {
			away = append(away, name)
		}
	}
	slices.Sort(away)
	for _, name := range away {
		out = append(out, search.WifiNetwork{SSID: name, Icon: signalStrengthIcon(0).Name, Saved: true})
	}
	return out, nil
}

func (w launcherWifi) Connect(ctx context.Context, ssid, password string) error {
	aps, err := w.dev.AccessPoints(ctx)
	if err != nil {
		return err
	}
	visible := sortedUniqueAccessPoints(aps, "", nil)
	i := slices.IndexFunc(visible, func(ap apSnapshot) bool { return ap.ssid == ssid })
	if i < 0 {
		return fmt.Errorf("%w: %q is not in range", search.ErrWifiGone, ssid)
	}
	err = w.dev.ConnectAndWait(ctx, visible[i].path, password, nil)
	var ce *network.ConnectError
	switch {
	case !errors.As(err, &ce):
		return err
	case ce.Failure == network.FailureAuth:
		return fmt.Errorf("%w: %w", search.ErrWifiRefused, err)
	case ce.Failure == network.FailureNotFound:
		return fmt.Errorf("%w: %w", search.ErrWifiGone, err)
	}
	return err
}

func (w launcherWifi) Disconnect(ctx context.Context, ssid string) error {
	active, err := w.dev.ActiveSSID(ctx)
	if err != nil {
		return err
	}
	if active != ssid {
		return fmt.Errorf("%w: %q is not connected", search.ErrWifiGone, ssid)
	}
	return w.dev.Disconnect(ctx)
}

func (w launcherWifi) Forget(ctx context.Context, ssid string) error {
	if !w.dev.KnownSSIDs()[ssid] {
		return fmt.Errorf("%w: %q is not saved", search.ErrWifiGone, ssid)
	}
	return w.dev.Forget(ctx, ssid)
}

// launcherVPNDevice is NetworkManager's VPNs as the launcher drives
// them (*network.VPNService).
type launcherVPNDevice interface {
	Entries() []network.VPN
	Get(uuid string) (network.VPN, bool)
	Connect(ctx context.Context, uuid string) error
	Disconnect(ctx context.Context, uuid string) error
}

// launcherVPNs is the VPN profiles in the network dropdown's words and
// icons.
type launcherVPNs struct{ vpns launcherVPNDevice }

func (v launcherVPNs) Profiles() []search.VPNProfile {
	entries := v.vpns.Entries()
	out := make([]search.VPNProfile, len(entries))
	for i, e := range entries {
		out[i] = search.VPNProfile{
			UUID: e.UUID, Name: e.Name, Caption: vpnRowCaption(e), Icon: vpnLookOf(e.State).icon,
			Up: e.State.IsConnected() || e.State.IsConnecting(),
		}
	}
	return out
}

func (v launcherVPNs) Connect(ctx context.Context, uuid string) error {
	return v.whileListed(uuid, func() error { return v.vpns.Connect(ctx, uuid) })
}

func (v launcherVPNs) Disconnect(ctx context.Context, uuid string) error {
	return v.whileListed(uuid, func() error { return v.vpns.Disconnect(ctx, uuid) })
}

// whileListed runs do while NetworkManager still has the profile.
func (v launcherVPNs) whileListed(uuid string, do func() error) error {
	if _, ok := v.vpns.Get(uuid); !ok {
		return fmt.Errorf("%w: %s", search.ErrVPNGone, uuid)
	}
	return do()
}

// linkReader reads the network module's link state.
type linkReader interface {
	Read(ctx context.Context) (network.Snapshot, error)
}

// launcherAddresses are the connected links' IPv4 addresses, wired
// first, as the network module reads them.
type launcherAddresses struct{ src linkReader }

func (a launcherAddresses) Local(ctx context.Context) ([]string, error) {
	snap, err := a.src.Read(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, addr := range []string{snap.WiredIP4, snap.WifiIP4} {
		if addr != "" {
			out = append(out, addr)
		}
	}
	return out, nil
}

// launcherBluetooth is the paired (and connected) devices in the
// Bluetooth dropdown's words and order.
type launcherBluetooth struct{ src bluetooth.Source }

func (b launcherBluetooth) Devices() []search.BluetoothDevice {
	mine, _ := splitDeviceLists(b.src.State().Devices)
	out := make([]search.BluetoothDevice, len(mine))
	for i, d := range mine {
		out[i] = search.BluetoothDevice{
			Key: string(d.path), Name: d.name, Kind: btText(d.typeKey), Battery: batteryText(d.battery), Icon: d.icon,
			Connected: d.connected, Trusted: d.trusted,
		}
	}
	return out
}

// mine runs do on the device key names while it is still one of the
// paired or connected devices.
func (b launcherBluetooth) mine(key string, do func(dbus.ObjectPath) error) error {
	path := dbus.ObjectPath(key)
	d, ok := b.src.State().Device(path)
	if snap := categorizeDevice(d); !ok || snap == nil || snap.category == categoryAvailable {
		return fmt.Errorf("%w: %s", search.ErrBluetoothGone, key)
	}
	return do(path)
}

func (b launcherBluetooth) Connect(ctx context.Context, key string) error {
	return b.mine(key, func(path dbus.ObjectPath) error { return connectDevice(ctx, b.src, path) })
}

func (b launcherBluetooth) Disconnect(ctx context.Context, key string) error {
	return b.mine(key, func(path dbus.ObjectPath) error { return b.src.Disconnect(ctx, path) })
}

func (b launcherBluetooth) Forget(ctx context.Context, key string) error {
	return b.mine(key, func(path dbus.ObjectPath) error { return b.src.Forget(ctx, path) })
}

func (b launcherBluetooth) SetTrusted(ctx context.Context, key string, trusted bool) error {
	return b.mine(key, func(path dbus.ObjectPath) error { return b.src.SetTrusted(ctx, path, trusted) })
}

// networkDepsOf are the launcher's Wi-Fi, VPN and IP address sources'
// services out of ctx, each nil where the shell runs without it; public
// looks up the public address.
func networkDepsOf(ctx ModuleContext, public search.PublicAddresses) search.NetworkDeps {
	var d search.NetworkDeps
	if n := ctx.Networking; n != nil {
		if n.Wifi != nil {
			d.Wifi = launcherWifi{dev: n.Wifi}
		}
		if n.VPN != nil {
			d.VPNs = launcherVPNs{vpns: n.VPN}
		}
	}
	if ctx.Network != nil {
		d.Addresses = launcherAddresses{src: ctx.Network}
		d.Public = public
	}
	return d
}

// newPublicAddressLookup asks search.PublicAddressURL, only when Copy
// Public Address is chosen.
func newPublicAddressLookup() *search.PublicAddressLookup {
	return search.NewPublicAddressLookup(&http.Client{}, search.PublicAddressURL)
}
