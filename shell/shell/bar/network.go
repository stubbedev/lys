package bar

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

// networkFace is what the module shows: the link's one icon, marked by
// a VPN, and its label.
type networkFace struct {
	link  config.IconChoice
	label string
}

// networkDisplay is the link's icon, in its VPN state while a VPN marks
// it, and its label.
func networkDisplay(cfg config.NetworkConfig, snap network.Snapshot, vpn network.VPNState) networkFace {
	link, label := linkDisplay(cfg, snap)
	link.State = link.State.MarkedBy(vpnMark(cfg, vpn))
	return networkFace{link: link, label: label}
}

// vpnMark is the mark a VPN puts on the link's icon while it connects
// or is connected; none while every VPN is off or vpn-show is never.
func vpnMark(cfg config.NetworkConfig, vpn network.VPNState) config.VpnMark {
	if cfg.VpnShow == config.VpnShowNever {
		return config.VpnUnmarked
	}
	return vpnLookOf(vpn).mark
}

// linkDisplay is the primary connection's device,
// "No Wi-Fi"/"No Ethernet" when it has none, offline without a primary
// connection, and otherwise wifi before wired.
func linkDisplay(cfg config.NetworkConfig, snap network.Snapshot) (icon config.IconChoice, label string) {
	switch snap.Primary {
	case network.ConnectionWifi:
		if !snap.HasWifi {
			return cfg.OfflineChoice(), shelllocale.T("bar-network-no-wifi")
		}
		return wifiDisplay(cfg, snap)
	case network.ConnectionWired:
		if !snap.HasWired {
			icon, _ := wiredFace(cfg, network.StatusDisconnected)
			return icon, shelllocale.T("bar-network-no-ethernet")
		}
		return wiredDisplay(cfg, snap)
	case network.ConnectionNone:
		return cfg.OfflineChoice(), shelllocale.T("bar-network-offline")
	}
	switch {
	case snap.HasWifi:
		return wifiDisplay(cfg, snap)
	case snap.HasWired:
		return wiredDisplay(cfg, snap)
	}
	return cfg.OfflineChoice(), shelllocale.T("bar-network-offline")
}

// connectivityDisplay is a connected link's icon and label while NM
// says the link carries nothing or asks for a sign-in; false while the
// link reaches NM's connectivity check, reaches its site only, and
// while NM says nothing.
func connectivityDisplay(cfg config.NetworkConfig, c network.Connectivity) (config.IconChoice, string, bool) {
	switch c {
	case network.ConnectivityNone, network.ConnectivityLimited:
		return cfg.NoInternetChoice(), shelllocale.T("bar-network-no-internet"), true
	case network.ConnectivityPortal:
		return cfg.SignInChoice(), shelllocale.T("bar-network-sign-in"), true
	}
	return config.IconChoice{}, "", false
}

// wifiDisplay is the wifi link's icon and label: the carrying-nothing
// or sign-in state while the device is activated and NM reports it,
// else wifiFace.
func wifiDisplay(cfg config.NetworkConfig, snap network.Snapshot) (config.IconChoice, string) {
	if snap.Wifi == network.StatusConnected {
		if icon, label, ok := connectivityDisplay(cfg, snap.Connectivity); ok {
			return icon, label
		}
	}
	return wifiFace(cfg, snap)
}

// wiredDisplay is the wired link's icon and label, the carrying-nothing
// or sign-in state as wifiDisplay's.
func wiredDisplay(cfg config.NetworkConfig, snap network.Snapshot) (config.IconChoice, string) {
	if snap.Wired == network.StatusConnected {
		if icon, label, ok := connectivityDisplay(cfg, snap.Connectivity); ok {
			return icon, label
		}
	}
	return wiredFace(cfg, snap.Wired)
}

// wifiFace is the wifi link's icon and label for its status: acquiring
// and connecting, offline and disconnected, or the signal list bucketed
// over the strength and the SSID (the _bar.ftl fallback when hidden). A
// disabled radio shows its own icon over the status's label.
func wifiFace(cfg config.NetworkConfig, snap network.Snapshot) (config.IconChoice, string) {
	icon, label := wifiStatusFace(cfg, snap)
	if !snap.WifiEnabled {
		icon = config.IconChoice{Name: cfg.WifiDisabledIcon, State: config.WifiDisabled}
	}
	return icon, label
}

func wifiStatusFace(cfg config.NetworkConfig, snap network.Snapshot) (config.IconChoice, string) {
	switch snap.Wifi {
	case network.StatusConnecting:
		return config.IconChoice{Name: cfg.WifiAcquiringIcon, State: config.WifiAcquiring}, shelllocale.T("bar-network-connecting")
	case network.StatusDisconnected:
		return cfg.OfflineChoice(), shelllocale.T("bar-network-disconnected")
	}
	if snap.WifiSSID == "" {
		return cfg.WifiSignalIcon(snap.WifiStrength), shelllocale.T("bar-network-wifi-fallback")
	}
	return cfg.WifiSignalIcon(snap.WifiStrength), snap.WifiSSID
}

// wiredFace is the wired link's icon and label for its status.
func wiredFace(cfg config.NetworkConfig, s network.Status) (config.IconChoice, string) {
	switch s {
	case network.StatusConnected:
		return config.IconChoice{Name: cfg.WiredConnectedIcon, State: config.WiredConnected}, shelllocale.T("bar-network-wired")
	case network.StatusConnecting:
		return config.IconChoice{Name: cfg.WiredAcquiringIcon, State: config.WiredAcquiring}, shelllocale.T("bar-network-connecting")
	}
	return config.IconChoice{Name: cfg.WiredDisconnectedIcon, State: config.WiredDisconnected}, shelllocale.T("bar-network-disconnected")
}

// networkModule is the module: the link's icon, marked while a VPN is
// up, and the wifi/wired label.
type networkModule struct {
	ctx    ModuleContext
	source network.Source
	// vpn is the VPN service the icon's mark follows; nil without NM.
	vpn *network.VPNService
	btn *barButton
	// icon is the link's icon, nil with icon-show off.
	icon  *widget.Icon
	shown networkFace
	firstRead
}

type networkRead struct {
	snap network.Snapshot
	vpn  network.VPNState
}

func newNetwork(ctx ModuleContext) (Module, error) {
	if ctx.App == nil {
		return nil, errors.New("network: requires the application loop")
	}
	if ctx.Network == nil {
		return nil, errors.New("network: no NetworkManager source available")
	}
	m := newNetworkModule(ctx, ctx.Network)
	if ctx.Networking != nil {
		m.vpn = ctx.Networking.VPN
	}
	reads := followReads(ctx, "network", &m.firstRead, readFollow[networkRead]{subscribe: ctx.Network.Subscribe, read: m.read, apply: m.apply})
	if m.vpn != nil {
		reads.on(m.vpn.Changes(ctx.Life()), nil)
	}
	return m, nil
}

// newNetworkModule builds the button around source, before any read:
// the link's icon, none with icon-show off.
func newNetworkModule(ctx ModuleContext, source network.Source) *networkModule {
	m := &networkModule{ctx: ctx, source: source}
	m.icon = barview.Icon(ctx.Config.Network.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	return m
}

func (m *networkModule) read(ctx context.Context) (networkRead, error) {
	snap, err := m.source.Read(ctx)
	if err != nil {
		return networkRead{}, err
	}
	r := networkRead{snap: snap}
	if m.vpn != nil {
		r.vpn = m.vpn.Aggregate()
	}
	return r, nil
}

// apply restyles the label and the link's icon; the same display
// touches nothing.
func (m *networkModule) apply(r networkRead) {
	face := networkDisplay(m.ctx.Config.Network, r.snap, r.vpn)
	if face == m.shown {
		return
	}
	m.shown = face
	m.btn.SetLabel(face.label)
	if m.icon != nil {
		barview.ShowIcon(m.icon, face.link)
	}
}

func (m *networkModule) Root() widget.Widget { return m.btn }

func (m *networkModule) button() *barButton { return m.btn }
