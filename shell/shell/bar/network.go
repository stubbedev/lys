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

// networkFace is what the module shows: the link's icon and label, and
// the VPN icon beside them while vpnShown.
type networkFace struct {
	link     config.IconChoice
	label    string
	vpn      config.IconChoice
	vpnShown bool
}

// networkDisplay is the link's icon and label with the VPN icon beside
// them; the VPN never takes the link's icon over.
func networkDisplay(cfg config.NetworkConfig, snap network.Snapshot, vpn network.VPNState) networkFace {
	link, label := linkDisplay(cfg, snap)
	face := networkFace{link: link, label: label}
	face.vpn, face.vpnShown = vpnIcon(cfg, vpn)
	return face
}

// vpnIcon is the VPN icon while a VPN connects or is connected; false
// while every VPN is off or vpn-show hides it.
func vpnIcon(cfg config.NetworkConfig, vpn network.VPNState) (config.IconChoice, bool) {
	if cfg.VpnShow == config.VpnShowNever {
		return config.IconChoice{}, false
	}
	switch vpn {
	case network.VPNConnected:
		return config.IconChoice{Name: cfg.VpnConnectedIcon, State: config.VpnConnected}, true
	case network.VPNConnecting:
		return config.IconChoice{Name: cfg.VpnConnectingIcon, State: config.VpnConnecting}, true
	}
	return config.IconChoice{}, false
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
		return wifiDisplay(cfg, snap)
	case network.ConnectionWired:
		if !snap.HasWired {
			return wiredIcon(cfg, network.StatusDisconnected), i18n.T("bar-network-no-ethernet")
		}
		return wiredDisplay(cfg, snap)
	case network.ConnectionNone:
		return cfg.OfflineChoice(), i18n.T("bar-network-offline")
	}
	switch {
	case snap.HasWifi:
		return wifiDisplay(cfg, snap)
	case snap.HasWired:
		return wiredDisplay(cfg, snap)
	}
	return cfg.OfflineChoice(), i18n.T("bar-network-offline")
}

// connectivityDisplay is a connected link's icon and label while NM
// says the link carries nothing or asks for a sign-in; false while the
// link reaches NM's connectivity check, reaches its site only, and
// while NM says nothing.
func connectivityDisplay(cfg config.NetworkConfig, c network.Connectivity) (config.IconChoice, string, bool) {
	switch c {
	case network.ConnectivityNone, network.ConnectivityLimited:
		return cfg.NoInternetChoice(), i18n.T("bar-network-no-internet"), true
	case network.ConnectivityPortal:
		return cfg.SignInChoice(), i18n.T("bar-network-sign-in"), true
	}
	return config.IconChoice{}, "", false
}

// wifiDisplay is the wifi link's icon and label: the carrying-nothing
// or sign-in state while the device is activated and NM reports it,
// else wifiIcon and wifiLabel.
func wifiDisplay(cfg config.NetworkConfig, snap network.Snapshot) (config.IconChoice, string) {
	if snap.Wifi == network.StatusConnected {
		if icon, label, ok := connectivityDisplay(cfg, snap.Connectivity); ok {
			return icon, label
		}
	}
	return wifiIcon(cfg, snap), wifiLabel(snap)
}

// wiredDisplay is the wired link's icon and label, the carrying-nothing
// or sign-in state as wifiDisplay's.
func wiredDisplay(cfg config.NetworkConfig, snap network.Snapshot) (config.IconChoice, string) {
	if snap.Wired == network.StatusConnected {
		if icon, label, ok := connectivityDisplay(cfg, snap.Connectivity); ok {
			return icon, label
		}
	}
	return wiredIcon(cfg, snap.Wired), wiredLabel(snap.Wired)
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

// networkModule is the module: the link's icon, the VPN icon beside it
// while a VPN is up, and the wifi/wired label.
type networkModule struct {
	ctx    ModuleContext
	source network.Source
	// vpn is the VPN service the VPN icon follows; nil without NM.
	vpn *network.VPNService
	btn *barButton
	// icon is the link's icon, nil with icon-show off; vpnIcon the VPN's
	// beside it, nil also with vpn-show never.
	icon, vpnIcon *widget.Icon
	shown         networkFace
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
	reads := followReads(ctx, "network", &m.firstRead, ctx.Network.Subscribe, m.read, m.apply)
	if m.vpn != nil {
		reads.on(m.vpn.Changes(ctx.Life()), nil)
	}
	return m, nil
}

// newNetworkModule builds the button around source, before any read:
// the link's icon alone, or beside it the VPN icon, hidden until a VPN
// comes up, unless vpn-show never; no icon with icon-show off.
func newNetworkModule(ctx ModuleContext, source network.Source) *networkModule {
	cfg := ctx.Config.Network
	m := &networkModule{ctx: ctx, source: source}
	m.icon = barview.Icon(cfg.Icon())
	if m.icon == nil || cfg.VpnShow == config.VpnShowNever {
		m.btn = newBarButton(ctx, m.icon, "")
		return m
	}
	m.vpnIcon = barview.ChoiceIcon(config.IconChoice{Name: cfg.VpnConnectedIcon, State: config.VpnConnected}, barview.IconPx)
	m.vpnIcon.SetVisible(false)
	m.icon.AddClass("bar-button-icon", "network-link")
	m.vpnIcon.AddClass("bar-button-icon", "network-vpn")
	icons := widget.NewBox(widget.Row, 2, 0)
	icons.AddClass("network-icons")
	icons.Append(m.icon, false)
	icons.Append(m.vpnIcon, false)
	m.btn = newBarButtonAround(ctx, icons)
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

// apply restyles the label, the link's icon and the VPN icon; the same
// display touches nothing, and the VPN icon showing or hiding leaves
// the link's icon as it is.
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
	if m.vpnIcon == nil {
		return
	}
	m.vpnIcon.SetVisible(face.vpnShown)
	if face.vpnShown {
		barview.ShowIcon(m.vpnIcon, face.vpn)
	}
}

func (m *networkModule) Root() widget.Widget { return m.btn }
