package groups

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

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
	aps, err := w.AccessPoints(ctx)
	if err != nil {
		return nil, err
	}
	active := w.ActiveSSID(ctx)
	known := w.KnownSSIDs()
	byName := map[string]NetworkWifi{}
	for _, ap := range aps {
		name := ap.Name()
		row := NetworkWifi{
			SSID: name, Security: ap.Security.String(), Strength: ap.Strength, Frequency: ap.Frequency,
			Connected: name == active && active != "", Saved: known[name],
		}
		if prev, ok := byName[name]; !ok || row.Strength > prev.Strength {
			byName[name] = row
		}
	}
	for name := range known {
		if _, ok := byName[name]; !ok {
			byName[name] = NetworkWifi{SSID: name, Saved: true}
		}
	}
	out := make([]NetworkWifi, 0, len(byName))
	for _, row := range byName {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Connected != out[j].Connected {
			return out[i].Connected
		}
		if out[i].Strength != out[j].Strength {
			return out[i].Strength > out[j].Strength
		}
		return out[i].SSID < out[j].SSID
	})
	return out, nil
}

func (r *RealNetwork) ConnectWifi(ctx context.Context, ssid, password string) error {
	w, err := r.wifi(ctx)
	if err != nil {
		return err
	}
	aps, err := w.AccessPoints(ctx)
	if err != nil {
		return err
	}
	var chosen *network.AccessPoint
	for i := range aps {
		if aps[i].Name() != ssid {
			continue
		}
		if chosen == nil || aps[i].Strength > chosen.Strength {
			chosen = &aps[i]
		}
	}
	if chosen == nil {
		known := w.KnownSSIDs()
		if !known[ssid] {
			return fmt.Errorf("network: no Wi-Fi network %q", ssid)
		}
		hidden, err := network.NewHiddenNetwork(ssid, network.SecurityNone)
		if err != nil {
			return err
		}
		return w.JoinHiddenAndWait(ctx, hidden, password, nil)
	}
	return w.ConnectAndWait(ctx, chosen.Path, password, nil)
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

func activeStateName(state network.ActiveState, ok bool) string {
	if !ok {
		return "disconnected"
	}
	switch state {
	case network.ActiveActivated:
		return "connected"
	case network.ActiveActivating:
		return "connecting"
	case network.ActiveDeactivating:
		return "disconnecting"
	}
	return "disconnected"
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
		state, ok := states[p.UUID]
		out[i] = NetworkProfile{
			UUID: p.UUID, ID: p.ID, Type: p.Type, SSID: strings.ToValidUTF8(string(p.SSID), "\uFFFD"),
			Autoconnect: p.Autoconnect, Active: ok && state == network.ActiveActivated,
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
		state, ok := states[p.UUID]
		out = append(out, NetworkVPN{
			UUID: p.UUID, Name: p.ID, WireGuard: p.Type == network.WireGuard,
			State: activeStateName(state, ok),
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
