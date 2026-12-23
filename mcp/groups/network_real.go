package groups

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/service/network"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
)

var errNoWifi = errors.New("network: no Wi-Fi device")

type RealNetwork struct {
	conn   *dbus.Conn
	client *network.Client
	sys    *network.System
}

func NewRealNetwork(conn *dbus.Conn) *RealNetwork {
	r := &RealNetwork{conn: conn}
	if conn != nil {
		r.client = network.NewClient(conn)
		r.sys = network.NewOn(conn)
	}
	return r
}

func (r *RealNetwork) Status(ctx context.Context) (network.Snapshot, error) {
	if r.sys == nil {
		return network.Snapshot{}, errors.New("network: no system bus")
	}
	return r.sys.Read(ctx)
}

func (r *RealNetwork) LinkDetails(ctx context.Context, kind network.Link) (network.LinkDetails, bool, error) {
	if r.sys == nil {
		return network.LinkDetails{}, false, errors.New("network: no system bus")
	}
	return r.sys.Details(ctx, kind)
}

func (r *RealNetwork) wifi(ctx context.Context) (*network.Wifi, error) {
	if r.client == nil {
		return nil, errors.New("network: no system bus")
	}
	w, ok, err := r.client.Wifi(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errNoWifi
	}
	return w, nil
}

func (r *RealNetwork) WifiEnabled(ctx context.Context) (bool, error) {
	w, err := r.wifi(ctx)
	if err != nil {
		return false, err
	}
	return w.Enabled(ctx)
}

func (r *RealNetwork) SetWifiEnabled(ctx context.Context, on bool) error {
	w, err := r.wifi(ctx)
	if err != nil {
		return err
	}
	return w.SetEnabled(ctx, on)
}

func (r *RealNetwork) ScanWifi(ctx context.Context) error {
	w, err := r.wifi(ctx)
	if err != nil {
		return err
	}
	return w.Scan(ctx)
}

func (r *RealNetwork) WifiNetworks(ctx context.Context) ([]NetworkWifi, error) {
	w, err := r.wifi(ctx)
	if err != nil {
		return nil, err
	}
	enabled, err := w.Enabled(ctx)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return []NetworkWifi{}, nil
	}
	networks, err := w.Networks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]NetworkWifi, len(networks))
	for i, n := range networks {
		out[i] = NetworkWifi{SSID: n.Name, Strength: n.Strength, Frequency: n.Frequency, Connected: n.Connected, Saved: n.Saved}
		if n.InRange {
			out[i].Security = n.Security.String()
		}
	}
	return out, nil
}

func (r *RealNetwork) ConnectWifi(ctx context.Context, ssid, password string) error {
	w, err := r.wifi(ctx)
	if err != nil {
		return err
	}
	return w.Join(ctx, ssid, password)
}

func (r *RealNetwork) DisconnectWifi(ctx context.Context) error {
	w, err := r.wifi(ctx)
	if err != nil {
		return err
	}
	return w.Disconnect(ctx)
}

func (r *RealNetwork) ForgetWifi(ctx context.Context, ssid string) error {
	w, err := r.wifi(ctx)
	if err != nil {
		return err
	}
	return w.Forget(ctx, ssid)
}

func (r *RealNetwork) Profiles(ctx context.Context) ([]NetworkProfile, error) {
	if r.client == nil {
		return nil, errors.New("network: no system bus")
	}
	settings, err := r.client.Settings(ctx)
	if err != nil {
		return nil, err
	}
	states, err := settings.ActiveStates(ctx)
	if err != nil {
		return nil, err
	}
	profiles := settings.Profiles()
	out := make([]NetworkProfile, len(profiles))
	for i, p := range profiles {
		out[i] = NetworkProfile{
			UUID: p.UUID, ID: p.ID, Type: p.Type, SSID: p.NetworkName(),
			Autoconnect: p.Autoconnect, Active: states[p.UUID] == network.ActiveActivated,
		}
	}
	return out, nil
}

func (r *RealNetwork) VPNs(ctx context.Context) ([]NetworkVPN, error) {
	if r.client == nil {
		return nil, errors.New("network: no system bus")
	}
	settings, err := r.client.Settings(ctx)
	if err != nil {
		return nil, err
	}
	states, err := settings.ActiveStates(ctx)
	if err != nil {
		return nil, err
	}
	var out []NetworkVPN
	for _, p := range settings.Profiles() {
		if p.Type != "vpn" && p.Type != network.WireGuard {
			continue
		}
		out = append(out, NetworkVPN{
			UUID: p.UUID, Name: p.ID, WireGuard: p.Type == network.WireGuard,
			State: states[p.UUID].String(),
		})
	}
	return out, nil
}

func (r *RealNetwork) ConnectVPN(ctx context.Context, uuid string) error {
	if r.client == nil {
		return errors.New("network: no system bus")
	}
	settings, err := r.client.Settings(ctx)
	if err != nil {
		return err
	}
	for _, p := range settings.Profiles() {
		if p.UUID == uuid && (p.Type == "vpn" || p.Type == network.WireGuard) {
			return settings.Activate(ctx, p.Path)
		}
	}
	return mcp.Unknown("vpn", uuid)
}

func (r *RealNetwork) DisconnectVPN(ctx context.Context, uuid string) error {
	if r.client == nil {
		return errors.New("network: no system bus")
	}
	settings, err := r.client.Settings(ctx)
	if err != nil {
		return err
	}
	for _, p := range settings.Profiles() {
		if p.UUID == uuid && (p.Type == "vpn" || p.Type == network.WireGuard) {
			return settings.Deactivate(ctx, uuid)
		}
	}
	return mcp.Unknown("vpn", uuid)
}
