package bar

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeNetworkSource is a scripted network.Source, safe across a follow
// goroutine and the test.
type fakeNetworkSource struct {
	mu    sync.Mutex
	snap  network.Snapshot
	err   error
	ticks chan struct{}
}

func (f *fakeNetworkSource) Read(context.Context) (network.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap, f.err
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
	ctx := headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style})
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
		{"wired primary over a live wifi", network.ConnectionWired, both, cfg.WiredConnectedIcon, shelllocale.T("bar-network-wired")},
		{"wifi primary without a card", network.ConnectionWifi, wiredUp, cfg.WifiOfflineIcon, shelllocale.T("bar-network-no-wifi")},
		{"wired primary without a port", network.ConnectionWired, wifiUp, cfg.WiredDisconnectedIcon, shelllocale.T("bar-network-no-ethernet")},
		{"no primary", network.ConnectionNone, both, cfg.WifiOfflineIcon, shelllocale.T("bar-network-offline")},
		{"vpn primary prefers wifi", network.ConnectionVPN, both, strongest, "home"},
		{"vpn primary on wired only", network.ConnectionVPN, wiredUp, cfg.WiredConnectedIcon, shelllocale.T("bar-network-wired")},
		{"other primary, no devices", network.ConnectionOther, network.Snapshot{}, cfg.WifiOfflineIcon, shelllocale.T("bar-network-offline")},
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
		{"radio off", network.Snapshot{HasWifi: true}, cfg.WifiDisabledIcon, shelllocale.T("bar-network-disconnected")},
		{"disconnected", network.Snapshot{WifiEnabled: true, HasWifi: true}, cfg.WifiOfflineIcon, shelllocale.T("bar-network-disconnected")},
		{"connecting", network.Snapshot{WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnecting}, cfg.WifiAcquiringIcon, shelllocale.T("bar-network-connecting")},
		{"hidden ssid", network.Snapshot{WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected}, cfg.WifiSignalIcons[0], shelllocale.T("bar-network-wifi-fallback")},
	} {
		tc.snap.Primary = network.ConnectionWifi
		icon, label := linkDisplay(cfg, tc.snap)
		if icon.Name != tc.icon || label != tc.label {
			t.Errorf("%s: %q %q, want %q %q", tc.name, icon.Name, label, tc.icon, tc.label)
		}
	}
	cfg.WifiSignalIcons = nil
	if got, _ := wifiFace(cfg, network.Snapshot{WifiEnabled: true, Wifi: network.StatusConnected}); got.Name != cfg.WifiConnectedIcon {
		t.Errorf("no signal icons: %q, want the connected icon", got.Name)
	}
}

// For every link state and VPN state, the link's icon and label are
// linkDisplay's; a VPN that connects or is connected only marks the
// icon's state, an off or failed VPN marks nothing, and vpn-show never
// marks nothing at any state.
func TestAVPNMarksTheLinkIcon(t *testing.T) {
	links := map[string]network.Snapshot{
		"wifi":            {Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90},
		"wifi connecting": {Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnecting},
		"wifi off":        {Primary: network.ConnectionWifi, HasWifi: true},
		"wired":           {Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected},
		"wired down":      {Primary: network.ConnectionWired, HasWired: true},
		"offline":         {Primary: network.ConnectionNone},
	}
	marks := map[network.VPNState]config.VpnMark{
		network.VPNConnected:  config.VpnMarkConnected,
		network.VPNConnecting: config.VpnMarkConnecting,
	}
	for _, cfg := range []config.NetworkConfig{config.Defaults().Network, plainIcons().Network} {
		for _, show := range []config.VpnShow{config.VpnShowAuto, config.VpnShowNever} {
			cfg.VpnShow = show
			for _, state := range []network.VPNState{network.VPNDisconnected, network.VPNFailed, network.VPNConnecting, network.VPNConnected} {
				mark := marks[state]
				if show == config.VpnShowNever {
					mark = config.VpnUnmarked
				}
				for name, snap := range links {
					link, label := linkDisplay(cfg, snap)
					link.State = link.State.MarkedBy(mark)
					want := networkFace{link: link, label: label}
					if got := networkDisplay(cfg, snap, state); got != want {
						t.Errorf("%s, %s, VPN %d: %+v, want %+v", show, name, state, got, want)
					}
				}
			}
		}
	}
	cfg := config.Defaults().Network
	for _, tc := range []struct {
		name string
		snap network.Snapshot
		vpn  network.VPNState
		want config.IconState
	}{
		{"strong wifi, VPN up", links["wifi"], network.VPNConnected, "full-vpn"},
		{"wired, VPN coming up", links["wired"], network.VPNConnecting, "connected-vpn-connecting"},
		{"wifi connecting, VPN up", links["wifi connecting"], network.VPNConnected, config.WifiAcquiring},
		{"offline, VPN up", links["offline"], network.VPNConnected, config.WifiOffline},
		{"wired, VPN failed", links["wired"], network.VPNFailed, config.WiredConnected},
	} {
		if got := networkDisplay(cfg, tc.snap, tc.vpn).link.State; got != tc.want {
			t.Errorf("%s: state %q, want %q", tc.name, got, tc.want)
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
		{"wifi carrying nothing", withConnectivity(wifi, network.ConnectivityNone), "cloud-off", shelllocale.T("bar-network-no-internet"), ""},
		{"wifi limited", withConnectivity(wifi, network.ConnectivityLimited), "cloud-off", shelllocale.T("bar-network-no-internet"), ""},
		{"wifi portal", withConnectivity(wifi, network.ConnectivityPortal), "globe", shelllocale.T("bar-network-sign-in"), ""},
		{"wired carrying nothing", withConnectivity(wired, network.ConnectivityNone), "cloud-off", shelllocale.T("bar-network-no-internet"), ""},
		{"wired limited", withConnectivity(wired, network.ConnectivityLimited), "cloud-off", shelllocale.T("bar-network-no-internet"), ""},
		{"wired portal", withConnectivity(wired, network.ConnectivityPortal), "globe", shelllocale.T("bar-network-sign-in"), ""},
		{"wifi full", withConnectivity(wifi, network.ConnectivityFull), strongest, "home", config.WifiFull},
		{"wifi site", withConnectivity(wifi, network.ConnectivitySite), strongest, "home", config.WifiFull},
		{"wifi connectivity unknown", withConnectivity(wifi, network.ConnectivityUnknown), strongest, "home", config.WifiFull},
		{"wired full", withConnectivity(wired, network.ConnectivityFull), "wired-connected", shelllocale.T("bar-network-wired"), config.WiredConnected},
		{"connecting wifi at no connectivity", withConnectivity(connecting, network.ConnectivityNone), "wifi-acquiring", shelllocale.T("bar-network-connecting"), config.WifiAcquiring},
		{"disconnected wifi at a portal", withConnectivity(network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true}, network.ConnectivityPortal), "wifi-offline", shelllocale.T("bar-network-disconnected"), config.WifiOffline},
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
	m := newNetworkModule(ctx, src)
	strongest := cfg.Network.WifiSignalIcons[len(cfg.Network.WifiSignalIcons)-1]
	painted := func(what, icon, label string) {
		t.Helper()
		onHeadlessLoop(m.ctx.loop, func() struct{} { m.apply(networkRead{snap: snap}); return struct{}{} })
		onHeadlessLoop(m.ctx.loop, func() struct{} {
			if got := m.shown.link.Name; got != icon {
				t.Errorf("%s: the link shows %q, want %q", what, got, icon)
			}
			if got := m.shown.label; got != label {
				t.Errorf("%s: the label reads %q, want %q", what, got, label)
			}
			return struct{}{}
		})
	}
	painted("the first read at no connectivity", "cloud-off", shelllocale.T("bar-network-no-internet"))
	snap = withConnectivity(snap, network.ConnectivityFull)
	painted("the read after the link came up", strongest, "home")
	snap = withConnectivity(snap, network.ConnectivityPortal)
	painted("the read after the portal appeared", "globe", shelllocale.T("bar-network-sign-in"))
	snap = withConnectivity(snap, network.ConnectivityNone)
	painted("the read after the link went local again", "cloud-off", shelllocale.T("bar-network-no-internet"))
}

// iconsIn are the icons in a widget tree.
func iconsIn(w widget.Widget) []*widget.Icon {
	if icon, ok := w.(*widget.Icon); ok {
		return []*widget.Icon{icon}
	}
	var out []*widget.Icon
	if box, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, kid := range box.Children() {
			out = append(out, iconsIn(kid)...)
		}
	}
	return out
}

// Whatever a VPN does, the module shows one icon, the link's, the same
// widget all along: no second icon joins it.
func TestNetworkModuleShowsOneIconWhateverTheVPN(t *testing.T) {
	for name, cfg := range map[string]*config.Config{"bundled": config.Defaults(), "plain": plainIcons()} {
		wired := network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected}
		m := newTestNetworkModule(t, cfg, wired)
		link := m.icon
		for _, vpn := range []network.VPNState{network.VPNDisconnected, network.VPNConnecting, network.VPNConnected, network.VPNFailed, network.VPNConnected, network.VPNDisconnected} {
			m.apply(networkRead{snap: wired, vpn: vpn})
			if shownIcon(m.btn) != link || link.Name() != cfg.Network.WiredConnectedIcon {
				t.Errorf("%s, VPN %d: the button shows %v, want the wired icon kept", name, vpn, shownIcon(m.btn))
			}
			if got := iconsIn(&m.btn.BarButton.Button); len(got) != 1 {
				t.Errorf("%s, VPN %d: the button holds %d icons, want the link's alone", name, vpn, len(got))
			}
		}
	}
}

// icon-show off builds no icon, a VPN or not.
func TestNetworkModuleWithoutAnIcon(t *testing.T) {
	wired := network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected}
	bare := config.Defaults()
	bare.Network.IconShow = false
	m := newTestNetworkModule(t, bare, wired)
	m.apply(networkRead{snap: wired, vpn: network.VPNConnected})
	if m.icon != nil || shownIcon(m.btn) != nil || len(iconsIn(&m.btn.BarButton.Button)) != 0 {
		t.Error("icon-show off: the module built an icon")
	}
}

func TestNewNetworkRequiresSource(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Network = nil
	if _, err := createOnHeadlessLoop(config.ModuleNetwork, ctx); err == nil {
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
