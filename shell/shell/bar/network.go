package bar

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

// vpnView is what the module shows of the VPNs: whether NM holds any
// profile, and their aggregate state.
type vpnView struct {
	configured bool
	state      network.VPNState
}

// networkDisplay is the link's icon and label, the VPN
// icon taking the icon over while the VPN is shown.
func networkDisplay(cfg config.NetworkConfig, snap network.Snapshot, vpn vpnView) (icon config.IconChoice, label string) {
	icon, label = linkDisplay(cfg, snap)
	if v, ok := vpnIcon(cfg, vpn); ok {
		icon = v
	}
	return icon, label
}

// vpnIcon is the VPN overlay icon; false when vpn-show hides it (auto
// waits for a profile).
func vpnIcon(cfg config.NetworkConfig, vpn vpnView) (config.IconChoice, bool) {
	if cfg.VpnShow == config.VpnShowNever || cfg.VpnShow == config.VpnShowAuto && !vpn.configured {
		return config.IconChoice{}, false
	}
	switch vpn.state {
	case network.VPNConnected:
		return config.IconChoice{Name: cfg.VpnConnectedIcon, State: config.VpnConnected}, true
	case network.VPNConnecting:
		return config.IconChoice{Name: cfg.VpnConnectingIcon, State: config.VpnConnecting}, true
	}
	return config.IconChoice{Name: cfg.VpnDisconnectedIcon, State: config.VpnDisconnected}, true
}

// linkDisplay is the primary connection's device,
// "No Wi-Fi"/"No Ethernet" when it has none, offline without a primary
// connection, and otherwise wifi before wired.
func linkDisplay(cfg config.NetworkConfig, snap network.Snapshot) (icon config.IconChoice, label string) {
	switch snap.Primary {
	case network.ConnectionWifi:
		if !snap.HasWifi {
			return cfg.OfflineChoice(), i18n.T("bar-network-no-wifi")
		}
		return wifiIcon(cfg, snap), wifiLabel(snap)
	case network.ConnectionWired:
		if !snap.HasWired {
			return wiredIcon(cfg, network.StatusDisconnected), i18n.T("bar-network-no-ethernet")
		}
		return wiredIcon(cfg, snap.Wired), wiredLabel(snap.Wired)
	case network.ConnectionNone:
		return cfg.OfflineChoice(), i18n.T("bar-network-offline")
	}
	switch {
	case snap.HasWifi:
		return wifiIcon(cfg, snap), wifiLabel(snap)
	case snap.HasWired:
		return wiredIcon(cfg, snap.Wired), wiredLabel(snap.Wired)
	}
	return cfg.OfflineChoice(), i18n.T("bar-network-offline")
}

// wifiIcon is disabled, acquiring, offline, or
// the signal list bucketed over the strength.
func wifiIcon(cfg config.NetworkConfig, snap network.Snapshot) config.IconChoice {
	if !snap.WifiEnabled {
		return config.IconChoice{Name: cfg.WifiDisabledIcon, State: config.WifiDisabled}
	}
	switch snap.Wifi {
	case network.StatusConnecting:
		return config.IconChoice{Name: cfg.WifiAcquiringIcon, State: config.WifiAcquiring}
	case network.StatusDisconnected:
		return cfg.OfflineChoice()
	}
	return cfg.WifiSignalIcon(snap.WifiStrength)
}

// wifiLabel is the SSID (the _bar.ftl fallback when
// hidden), connecting, or disconnected.
func wifiLabel(snap network.Snapshot) string {
	switch snap.Wifi {
	case network.StatusConnected:
		if snap.WifiSSID != "" {
			return snap.WifiSSID
		}
		return i18n.T("bar-network-wifi-fallback")
	case network.StatusConnecting:
		return i18n.T("bar-network-connecting")
	}
	return i18n.T("bar-network-disconnected")
}

func wiredIcon(cfg config.NetworkConfig, s network.Status) config.IconChoice {
	switch s {
	case network.StatusConnected:
		return config.IconChoice{Name: cfg.WiredConnectedIcon, State: config.WiredConnected}
	case network.StatusConnecting:
		return config.IconChoice{Name: cfg.WiredAcquiringIcon, State: config.WiredAcquiring}
	}
	return config.IconChoice{Name: cfg.WiredDisconnectedIcon, State: config.WiredDisconnected}
}

func wiredLabel(s network.Status) string {
	switch s {
	case network.StatusConnected:
		return i18n.T("bar-network-wired")
	case network.StatusConnecting:
		return i18n.T("bar-network-connecting")
	}
	return i18n.T("bar-network-disconnected")
}

// network is the module: the wifi/wired label.
type networkModule struct {
	ctx    ModuleContext
	source network.Source
	// vpn is the VPN service the icon overlays; nil without NM.
	vpn        *network.VPNService
	btn        *barButton
	icon       *widget.Icon
	shownIcon  config.IconChoice
	shownLabel string
	firstRead
}

type networkRead struct {
	snap network.Snapshot
	vpn  vpnView
}

func newNetwork(ctx ModuleContext) (Module, error) {
	if ctx.App == nil {
		return nil, errors.New("network: requires the application loop")
	}
	if ctx.Network == nil {
		return nil, errors.New("network: no NetworkManager source available")
	}
	m := &networkModule{ctx: ctx, source: ctx.Network}
	if ctx.Networking != nil {
		m.vpn = ctx.Networking.VPN
	}
	m.icon = barview.Icon(ctx.Config.Network.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	reads := followReads(ctx, "network", &m.firstRead, ctx.Network.Subscribe, m.read, m.apply)
	if m.vpn != nil {
		reads.on(m.vpn.Changes(ctx.Life()), nil)
	}
	return m, nil
}

func (m *networkModule) read(ctx context.Context) (networkRead, error) {
	snap, err := m.source.Read(ctx)
	if err != nil {
		return networkRead{}, err
	}
	r := networkRead{snap: snap}
	if m.vpn != nil {
		r.vpn = vpnView{configured: !m.vpn.IsEmpty(), state: m.vpn.Aggregate()}
	}
	return r, nil
}

// apply restyles the label and state icon; the same display touches nothing.
func (m *networkModule) apply(r networkRead) {
	cfg := m.ctx.Config.Network
	icon, label := networkDisplay(cfg, r.snap, r.vpn)
	if icon == m.shownIcon && label == m.shownLabel {
		return
	}
	m.shownIcon, m.shownLabel = icon, label
	m.btn.SetLabel(label)
	if m.icon != nil {
		barview.ShowIcon(m.icon, icon)
	}
}

func (m *networkModule) Root() widget.Widget { return m.btn }
