package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type netState struct {
	snap     network.Snapshot
	wifi     bool
	wifiOn   bool
	aps      []network.AccessPoint
	active   string
	known    map[string]bool
	radios   bool
	airplane bool
	vpns     []vpnRow
	saved    []network.Profile
	details  []linkDetail
	proxy    *proxyState
}

type linkDetail struct {
	link    network.Link
	details network.LinkDetails
}

type vpnRow struct {
	profile network.Profile
	state   network.ActiveState
	up      bool
}

func (v vpnRow) wireguard() bool { return v.profile.Type == vpnTypeWireGuard }

const (
	vpnTypeVPN       = "vpn"
	vpnTypeWireGuard = "wireguard"
	wifiProfileType  = "802-11-wireless"
)

type netControl interface {
	read(ctx context.Context) (netState, error)
	changes(ctx context.Context) (<-chan struct{}, error)
	scan(ctx context.Context) error
	setWifi(ctx context.Context, on bool) error
	setAirplane(ctx context.Context, on bool) error
	connect(ctx context.Context, ap network.AccessPoint, password string) error
	joinHidden(ctx context.Context, net network.HiddenNetwork, password string) error
	connectEnterprise(ctx context.Context, ap network.AccessPoint, eap network.EAPSettings) error
	joinHiddenEnterprise(ctx context.Context, net network.HiddenNetwork, eap network.EAPSettings) error
	forget(ctx context.Context, ssid string) error
	disconnect(ctx context.Context) error
	activate(ctx context.Context, profile dbus.ObjectPath) error
	deactivate(ctx context.Context, uuid string) error
	remove(ctx context.Context, profile dbus.ObjectPath) error
	setAutoconnect(ctx context.Context, profile dbus.ObjectPath, on bool) error
	vpnKinds() []network.VPNKind
	readVPN(ctx context.Context, profile dbus.ObjectPath) (vpnProfile, error)
	addVPN(ctx context.Context, name string, p vpnProfile) error
	updateVPN(ctx context.Context, uuid, name string, p vpnProfile) error
	setProxy(ctx context.Context, profile dbus.ObjectPath, proxy network.Proxy) error
	close() error
}

type nmControl struct {
	conn   *dbus.Conn
	cancel context.CancelFunc
	svc    *network.Service
	sys    *network.System
	radio  *rfkill.Switch
}

func openNetwork(dial func() (*dbus.Conn, error)) (netControl, error) {
	conn, err := dial()
	if err != nil {
		return nil, fmt.Errorf("connect to the system bus: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	svc, err := network.StartConnections(ctx, conn)
	if err != nil {
		cancel()
		return nil, errors.Join(err, conn.Close())
	}
	return &nmControl{conn: conn, cancel: cancel, svc: svc, sys: network.NewOn(conn), radio: rfkill.New(rfkill.DevicePath)}, nil
}

func (c *nmControl) read(ctx context.Context) (netState, error) {
	snap, err := c.sys.Read(ctx)
	if err != nil {
		return netState{}, fmt.Errorf("read NetworkManager's state: %w", err)
	}
	st := netState{snap: snap, wifi: c.svc.Wifi != nil}
	for _, link := range []network.Link{network.LinkWired, network.LinkWifi} {
		d, ok, err := c.sys.Details(ctx, link)
		if err != nil {
			return netState{}, err
		}
		if ok {
			st.details = append(st.details, linkDetail{link: link, details: d})
		}
	}
	if st.vpns, err = c.vpns(ctx); err != nil {
		return netState{}, err
	}
	st.saved = savedWifi(c.svc.Settings.Profiles())
	if st.proxy, err = c.proxy(ctx); err != nil {
		return netState{}, err
	}
	radios, err := c.radio.Read(ctx)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return netState{}, err
	default:
		st.radios, st.airplane = radios.Available(), radios.Airplane()
	}
	if c.svc.Wifi == nil {
		return st, nil
	}
	if st.wifiOn, err = c.svc.Wifi.Enabled(ctx); err != nil {
		return netState{}, fmt.Errorf("read whether Wi-Fi is on: %w", err)
	}
	if st.aps, err = c.svc.Wifi.AccessPoints(ctx); err != nil {
		return netState{}, fmt.Errorf("list the Wi-Fi networks: %w", err)
	}
	st.active = c.svc.Wifi.ActiveSSID(ctx)
	st.known = c.svc.Wifi.KnownSSIDs()
	return st, nil
}

func (c *nmControl) vpns(ctx context.Context) ([]vpnRow, error) {
	states, err := c.svc.Settings.ActiveStates(ctx)
	if err != nil {
		return nil, err
	}
	var out []vpnRow
	for _, prof := range c.svc.Settings.Profiles() {
		if prof.Type != vpnTypeVPN && prof.Type != vpnTypeWireGuard {
			continue
		}
		state, up := states[prof.UUID]
		out = append(out, vpnRow{profile: prof, state: state, up: up})
	}
	return out, nil
}

// savedWifi are the saved Wi-Fi profiles by name.
func savedWifi(profiles []network.Profile) []network.Profile {
	var out []network.Profile
	for _, p := range profiles {
		if p.Type == wifiProfileType {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b network.Profile) int { return cmp.Or(cmp.Compare(a.ID, b.ID), cmp.Compare(a.UUID, b.UUID)) })
	return out
}

func (c *nmControl) proxy(ctx context.Context) (*proxyState, error) {
	prof, ok, err := c.svc.Settings.PrimaryProfile(ctx)
	if err != nil || !ok {
		return nil, err
	}
	proxy, err := c.svc.Settings.Proxy(ctx, prof.Path)
	if err != nil {
		return nil, err
	}
	return &proxyState{profile: prof, proxy: proxy}, nil
}

func (c *nmControl) setProxy(ctx context.Context, profile dbus.ObjectPath, proxy network.Proxy) error {
	return c.svc.Settings.SetProxy(ctx, profile, proxy)
}

func (c *nmControl) activate(ctx context.Context, profile dbus.ObjectPath) error {
	return c.svc.Settings.Activate(ctx, profile)
}

func (c *nmControl) deactivate(ctx context.Context, uuid string) error {
	return c.svc.Settings.Deactivate(ctx, uuid)
}

func (c *nmControl) remove(ctx context.Context, profile dbus.ObjectPath) error {
	return c.svc.Settings.Delete(ctx, profile)
}

func (c *nmControl) setAutoconnect(ctx context.Context, profile dbus.ObjectPath, on bool) error {
	return c.svc.Settings.SetAutoconnect(ctx, profile, on)
}

func (c *nmControl) vpnKinds() []network.VPNKind { return network.AvailableKinds() }

func (c *nmControl) readVPN(ctx context.Context, profile dbus.ObjectPath) (vpnProfile, error) {
	dict, err := c.svc.Settings.Get(ctx, profile)
	if err != nil {
		return vpnProfile{}, fmt.Errorf("read the VPN profile %s: %w", profile, err)
	}
	return vpnProfile{kind: network.KindOf(dict), values: network.ReadProfileValues(dict)}, nil
}

func (c *nmControl) addVPN(ctx context.Context, name string, p vpnProfile) error {
	return c.svc.Settings.AddVPN(ctx, network.VPNInput{Kind: p.kind, Name: name, Values: p.values})
}

func (c *nmControl) updateVPN(ctx context.Context, uuid, name string, p vpnProfile) error {
	return c.svc.Settings.UpdateVPN(ctx, uuid, network.VPNInput{Kind: p.kind, Name: name, Values: p.values})
}

func (c *nmControl) changes(ctx context.Context) (<-chan struct{}, error) {
	nm, stopNM, err := c.sys.Subscribe(ctx)
	if err != nil {
		return nil, fmt.Errorf("follow NetworkManager: %w", err)
	}
	profiles := c.svc.Settings.Changes(ctx)
	radios, stopRadios, err := c.radio.Subscribe(ctx)
	if errors.Is(err, fs.ErrNotExist) {
		radios, stopRadios, err = nil, func() error { return nil }, nil
	}
	if err != nil {
		return nil, errors.Join(err, stopNM())
	}
	return mergeTicks("the network", func() error { return errors.Join(stopNM(), stopRadios()) }, nm, profiles, radios), nil
}

func (c *nmControl) wifi() (*network.Wifi, error) {
	if c.svc.Wifi == nil {
		return nil, errors.New("there is no Wi-Fi device")
	}
	return c.svc.Wifi, nil
}

func (c *nmControl) scan(ctx context.Context) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	w.ScanAndWait(ctx, networkScanWait)
	return nil
}

func (c *nmControl) setWifi(ctx context.Context, on bool) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	return w.SetEnabled(ctx, on)
}

func (c *nmControl) setAirplane(ctx context.Context, on bool) error {
	return c.radio.SetAirplane(ctx, on)
}

func (c *nmControl) connect(ctx context.Context, ap network.AccessPoint, password string) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	return w.ConnectAndWait(ctx, ap.Path, password, nil)
}

func (c *nmControl) joinHidden(ctx context.Context, net network.HiddenNetwork, password string) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	return w.JoinHiddenAndWait(ctx, net, password, nil)
}

func (c *nmControl) connectEnterprise(ctx context.Context, ap network.AccessPoint, eap network.EAPSettings) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	return w.ConnectEnterpriseAndWait(ctx, ap.Path, eap, nil)
}

func (c *nmControl) joinHiddenEnterprise(ctx context.Context, net network.HiddenNetwork, eap network.EAPSettings) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	return w.JoinHiddenEnterpriseAndWait(ctx, net, eap, nil)
}

func (c *nmControl) forget(ctx context.Context, ssid string) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	return w.Forget(ctx, ssid)
}

func (c *nmControl) disconnect(ctx context.Context) error {
	w, err := c.wifi()
	if err != nil {
		return err
	}
	return w.Disconnect(ctx)
}

func (c *nmControl) close() error {
	c.cancel()
	return c.conn.Close()
}
