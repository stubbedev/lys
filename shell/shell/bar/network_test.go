package bar

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/apptest"
)

// fakeNetworkSource is a scripted network.Source, safe across a follow
// goroutine and the test.
type fakeNetworkSource struct {
	mu    sync.Mutex
	snap  network.Snapshot
	ticks chan struct{}
}

func (f *fakeNetworkSource) Read(context.Context) (network.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap, nil
}

func (f *fakeNetworkSource) setSnap(s network.Snapshot) {
	f.mu.Lock()
	f.snap = s
	f.mu.Unlock()
}

func (f *fakeNetworkSource) Subscribe(context.Context) (<-chan struct{}, func() error, error) {
	return f.ticks, func() error { return nil }, nil
}

func newTestNetworkModule(t *testing.T, cfg *config.Config, snap network.Snapshot) *networkModule {
	t.Helper()
	style := computeStyle(cfg, styling.Default()).forModules()
	ctx := ModuleContext{Config: cfg, Font: testFont(t), Style: &style, gen: testGen(t)}
	return newNetworkModule(ctx, &fakeNetworkSource{snap: snap, ticks: make(chan struct{}, 2)})
}

// The link display: the primary connection's device decides, a
// missing device says so, no primary connection is offline, and other
// primaries prefer wifi to wired.
func TestLinkDisplayFollowsThePrimaryConnection(t *testing.T) {
	cfg := plainIcons().Network
	wifiUp := network.Snapshot{WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90}
	wiredUp := network.Snapshot{HasWired: true, Wired: network.StatusConnected}
	both := wifiUp
	both.HasWired, both.Wired = true, network.StatusConnected
	strongest := cfg.WifiSignalIcons[len(cfg.WifiSignalIcons)-1]
	for _, tc := range []struct {
		name        string
		primary     network.ConnectionType
		snap        network.Snapshot
		icon, label string
	}{
		{"wifi primary", network.ConnectionWifi, both, strongest, "home"},
		{"wired primary over a live wifi", network.ConnectionWired, both, cfg.WiredConnectedIcon, i18n.T("bar-network-wired")},
		{"wifi primary without a card", network.ConnectionWifi, wiredUp, cfg.WifiOfflineIcon, i18n.T("bar-network-no-wifi")},
		{"wired primary without a port", network.ConnectionWired, wifiUp, cfg.WiredDisconnectedIcon, i18n.T("bar-network-no-ethernet")},
		{"no primary", network.ConnectionNone, both, cfg.WifiOfflineIcon, i18n.T("bar-network-offline")},
		{"vpn primary prefers wifi", network.ConnectionVPN, both, strongest, "home"},
		{"vpn primary on wired only", network.ConnectionVPN, wiredUp, cfg.WiredConnectedIcon, i18n.T("bar-network-wired")},
		{"other primary, no devices", network.ConnectionOther, network.Snapshot{}, cfg.WifiOfflineIcon, i18n.T("bar-network-offline")},
	} {
		tc.snap.Primary = tc.primary
		icon, label := linkDisplay(cfg, tc.snap)
		if icon.Name != tc.icon || label != tc.label {
			t.Errorf("%s: %q %q, want %q %q", tc.name, icon.Name, label, tc.icon, tc.label)
		}
	}
}

// The wifi icon and label over the radio and device states; a
// disconnected card reads disconnected, never connecting.
func TestWifiStates(t *testing.T) {
	cfg := plainIcons().Network
	for _, tc := range []struct {
		name        string
		snap        network.Snapshot
		icon, label string
	}{
		{"radio off", network.Snapshot{HasWifi: true}, cfg.WifiDisabledIcon, i18n.T("bar-network-disconnected")},
		{"disconnected", network.Snapshot{WifiEnabled: true, HasWifi: true}, cfg.WifiOfflineIcon, i18n.T("bar-network-disconnected")},
		{"connecting", network.Snapshot{WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnecting}, cfg.WifiAcquiringIcon, i18n.T("bar-network-connecting")},
		{"hidden ssid", network.Snapshot{WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected}, cfg.WifiSignalIcons[0], i18n.T("bar-network-wifi-fallback")},
	} {
		tc.snap.Primary = network.ConnectionWifi
		icon, label := linkDisplay(cfg, tc.snap)
		if icon.Name != tc.icon || label != tc.label {
			t.Errorf("%s: %q %q, want %q %q", tc.name, icon.Name, label, tc.icon, tc.label)
		}
	}
	cfg.WifiSignalIcons = nil
	if got := wifiIcon(cfg, network.Snapshot{WifiEnabled: true, Wifi: network.StatusConnected}); got.Name != cfg.WifiConnectedIcon {
		t.Errorf("no signal icons: %q, want the connected icon", got.Name)
	}
}

// For every link state and VPN state, the link's icon and label are
// linkDisplay's, never replaced; the VPN icon joins them only while a
// VPN connects or is connected, an off or failed VPN adds nothing, and
// vpn-show never adds nothing at any state.
func TestVPNIconSitsBesideTheLinkIcon(t *testing.T) {
	links := map[string]network.Snapshot{
		"wifi":            {Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90},
		"wifi connecting": {Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnecting},
		"wifi off":        {Primary: network.ConnectionWifi, HasWifi: true},
		"wired":           {Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected},
		"wired down":      {Primary: network.ConnectionWired, HasWired: true},
		"offline":         {Primary: network.ConnectionNone},
	}
	for _, cfg := range []config.NetworkConfig{config.Defaults().Network, plainIcons().Network} {
		vpns := map[network.VPNState]config.IconChoice{
			network.VPNConnected:  {Name: cfg.VpnConnectedIcon, State: config.VpnConnected},
			network.VPNConnecting: {Name: cfg.VpnConnectingIcon, State: config.VpnConnecting},
		}
		for _, show := range []config.VpnShow{config.VpnShowAuto, config.VpnShowNever} {
			cfg.VpnShow = show
			for _, state := range []network.VPNState{network.VPNDisconnected, network.VPNFailed, network.VPNConnecting, network.VPNConnected} {
				vpn, shown := vpns[state]
				if show == config.VpnShowNever {
					vpn, shown = config.IconChoice{}, false
				}
				for name, snap := range links {
					link, label := linkDisplay(cfg, snap)
					want := networkFace{link: link, label: label, vpn: vpn, vpnShown: shown}
					if got := networkDisplay(cfg, snap, state); got != want {
						t.Errorf("%s, %s, VPN %d: %+v, want %+v", show, name, state, got, want)
					}
				}
			}
		}
	}
}

// A connected link NM reports as carrying nothing paints the
// carrying-nothing state and its words, wifi and wired alike, a portal
// asks for the sign-in, and a link that reaches NM's check paints
// today's icon and label; a link that is not activated paints its own
// state whatever NM's connectivity says.
func TestAConnectedLinkPaintsWhatItCarries(t *testing.T) {
	cfg := plainIcons()
	cfg.Network.NoInternetIcon, cfg.Network.SignInIcon = "cloud-off", "globe"
	wifi := network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90}
	wired := network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected}
	connecting := wifi
	connecting.Wifi = network.StatusConnecting
	strongest := cfg.Network.WifiSignalIcons[len(cfg.Network.WifiSignalIcons)-1]
	for _, tc := range []struct {
		name        string
		snap        network.Snapshot
		icon, label string
		state       config.IconState
	}{
		{"wifi carrying nothing", withConnectivity(wifi, network.ConnectivityNone), "cloud-off", i18n.T("bar-network-no-internet"), ""},
		{"wifi limited", withConnectivity(wifi, network.ConnectivityLimited), "cloud-off", i18n.T("bar-network-no-internet"), ""},
		{"wifi portal", withConnectivity(wifi, network.ConnectivityPortal), "globe", i18n.T("bar-network-sign-in"), ""},
		{"wired carrying nothing", withConnectivity(wired, network.ConnectivityNone), "cloud-off", i18n.T("bar-network-no-internet"), ""},
		{"wired limited", withConnectivity(wired, network.ConnectivityLimited), "cloud-off", i18n.T("bar-network-no-internet"), ""},
		{"wired portal", withConnectivity(wired, network.ConnectivityPortal), "globe", i18n.T("bar-network-sign-in"), ""},
		{"wifi full", withConnectivity(wifi, network.ConnectivityFull), strongest, "home", config.WifiFull},
		{"wifi site", withConnectivity(wifi, network.ConnectivitySite), strongest, "home", config.WifiFull},
		{"wifi connectivity unknown", withConnectivity(wifi, network.ConnectivityUnknown), strongest, "home", config.WifiFull},
		{"wired full", withConnectivity(wired, network.ConnectivityFull), "wired-connected", i18n.T("bar-network-wired"), config.WiredConnected},
		{"connecting wifi at no connectivity", withConnectivity(connecting, network.ConnectivityNone), "wifi-acquiring", i18n.T("bar-network-connecting"), config.WifiAcquiring},
		{"disconnected wifi at a portal", withConnectivity(network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true}, network.ConnectivityPortal), "wifi-offline", i18n.T("bar-network-disconnected"), config.WifiOffline},
	} {
		icon, label := linkDisplay(cfg.Network, tc.snap)
		if icon.Name != tc.icon || icon.State != tc.state || label != tc.label {
			t.Errorf("%s: %q in %q, %q, want %q in %q, %q", tc.name, icon.Name, icon.State, label, tc.icon, tc.state, tc.label)
		}
	}
}

// withConnectivity is snap as NM reporting c.
func withConnectivity(snap network.Snapshot, c network.Connectivity) network.Snapshot {
	snap.Connectivity = c
	return snap
}

// The module repaints the link as NM's connectivity moves: the
// carrying-nothing state while the link is local, today's icon and SSID
// once NM's check passes, and the carrying-nothing state again.
func TestNetworkModuleRepaintsWhenConnectivityMoves(t *testing.T) {
	cfg := plainIcons()
	cfg.Network.NoInternetIcon, cfg.Network.SignInIcon = "cloud-off", "globe"
	snap := network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90, Connectivity: network.ConnectivityNone}
	src := &fakeNetworkSource{snap: snap, ticks: make(chan struct{}, 4)}
	ctx := newTestContext(t, cfg)
	ctx.Network = src
	ctx.App = apptest.Run(t)
	mod, err := createOnHeadlessLoop("network", ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := mod.(*networkModule)
	strongest := cfg.Network.WifiSignalIcons[len(cfg.Network.WifiSignalIcons)-1]
	painted := func(what, icon, label string) {
		t.Helper()
		waitHeadless(t, what, func() bool { return m.shown.link.Name == icon && m.shown.label == label })
		if got := m.shown.link.Name; got != icon {
			t.Errorf("%s: the link shows %q, want %q", what, got, icon)
		}
		if got := m.shown.label; got != label {
			t.Errorf("%s: the label reads %q, want %q", what, got, label)
		}
	}
	painted("the first read at no connectivity", "cloud-off", i18n.T("bar-network-no-internet"))
	src.setSnap(withConnectivity(snap, network.ConnectivityFull))
	src.ticks <- struct{}{}
	painted("the read after the link came up", strongest, "home")
	src.setSnap(withConnectivity(snap, network.ConnectivityPortal))
	src.ticks <- struct{}{}
	painted("the read after the portal appeared", "globe", i18n.T("bar-network-sign-in"))
	src.setSnap(withConnectivity(snap, network.ConnectivityNone))
	src.ticks <- struct{}{}
	painted("the read after the link went local again", "cloud-off", i18n.T("bar-network-no-internet"))
}

// The VPN icon appears beside the link's icon when a VPN comes up and
// leaves when it goes down; the link's icon is the same widget all
// along, in the button and showing the link.
func TestNetworkModuleShowsTheVPNIconBesideTheLink(t *testing.T) {
	cfg := plainIcons()
	wired := network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected}
	m := newTestNetworkModule(t, cfg, wired)
	link, vpn := m.icon, m.vpnIcon
	if link == nil || vpn == nil {
		t.Fatal("the module did not build the link's icon and the VPN icon")
	}
	size := widget.SizeWithin(m.btn, widget.Size{W: 1000, H: 100})
	m.btn.Arrange(render.Rect{W: size.W, H: size.H})
	button := &m.btn.BarButton.Button
	if !widget.DescendsFrom(link, button) || !widget.DescendsFrom(vpn, button) {
		t.Fatal("the button does not hold both icons")
	}
	for _, step := range []struct {
		vpn  network.VPNState
		want string
	}{
		{network.VPNDisconnected, ""},
		{network.VPNConnecting, cfg.Network.VpnConnectingIcon},
		{network.VPNConnected, cfg.Network.VpnConnectedIcon},
		{network.VPNFailed, ""},
		{network.VPNConnected, cfg.Network.VpnConnectedIcon},
		{network.VPNDisconnected, ""},
	} {
		m.apply(networkRead{snap: wired, vpn: step.vpn})
		m.btn.Arrange(render.Rect{W: size.W, H: size.H})
		if m.icon != link || !link.Visible() || !widget.DescendsFrom(link, button) || link.Name() != cfg.Network.WiredConnectedIcon {
			t.Errorf("VPN %d: the link's icon is %q (visible %v, same widget %v), want the wired icon kept", step.vpn, link.Name(), link.Visible(), m.icon == link)
		}
		if m.vpnIcon != vpn {
			t.Errorf("VPN %d: the VPN icon was rebuilt", step.vpn)
		}
		if shown := vpn.Visible(); shown != (step.want != "") || shown && vpn.Name() != step.want {
			t.Errorf("VPN %d: VPN icon visible %v %q, want %q", step.vpn, shown, vpn.Name(), step.want)
		}
	}
}

// vpn-show never and icon-show off build no VPN icon, and the link's
// icon stays the button's own.
func TestNetworkModuleWithoutTheVPNIcon(t *testing.T) {
	wired := network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected}
	never := config.Defaults()
	never.Network.VpnShow = config.VpnShowNever
	m := newTestNetworkModule(t, never, wired)
	m.apply(networkRead{snap: wired, vpn: network.VPNConnected})
	if m.vpnIcon != nil || shownIcon(m.btn) != m.icon || m.icon.Name() != never.Network.WiredConnectedIcon {
		t.Error("vpn-show never: want the wired icon alone as the button's icon")
	}
	bare := config.Defaults()
	bare.Network.IconShow = false
	m = newTestNetworkModule(t, bare, wired)
	m.apply(networkRead{snap: wired, vpn: network.VPNConnected})
	if m.icon != nil || m.vpnIcon != nil || shownIcon(m.btn) != nil {
		t.Error("icon-show off: the module built an icon")
	}
}

func TestNewNetworkRequiresSource(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Network = nil
	if _, err := createOnHeadlessLoop("network", ctx); err == nil {
		t.Fatal("nil network source: want an error, got a module")
	}
}

func TestLoadFileAppliesNetwork(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "modules:\n  network:\n    label: always\n    wifi-offline-icon: wifi-x\n    wired-connected-icon: lan\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.Network.Label != config.LabelAlways || c.Network.WifiOfflineIcon != "wifi-x" || c.Network.WiredConnectedIcon != "lan" {
		t.Errorf("config = %+v", c.Network)
	}
}

func TestLoadFileRejectsBadNetwork(t *testing.T) {
	for _, content := range []string{} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Errorf("%q: want a load error, got nil", content)
		}
	}
}
