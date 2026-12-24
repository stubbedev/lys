package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

type networkLinkState struct {
	name  string
	snap  network.Snapshot
	label string
}

// networkLinkStates are the link states linkDisplay names, each with
// the label it gives.
func networkLinkStates() []networkLinkState {
	return []networkLinkState{
		{"wifi", network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90}, "home"},
		{"long ssid", network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "a network name far past fifteen", WifiStrength: 40}, "a network name far past fifteen"},
		{"hidden ssid", network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnected}, shelllocale.T("bar-network-wifi-fallback")},
		{"wifi connecting", network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true, Wifi: network.StatusConnecting}, shelllocale.T("bar-network-connecting")},
		{"wifi disconnected", network.Snapshot{Primary: network.ConnectionWifi, WifiEnabled: true, HasWifi: true}, shelllocale.T("bar-network-disconnected")},
		{"no wifi card", network.Snapshot{Primary: network.ConnectionWifi}, shelllocale.T("bar-network-no-wifi")},
		{"wired", network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnected}, shelllocale.T("bar-network-wired")},
		{"wired connecting", network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: network.StatusConnecting}, shelllocale.T("bar-network-connecting")},
		{"wired disconnected", network.Snapshot{Primary: network.ConnectionWired, HasWired: true}, shelllocale.T("bar-network-disconnected")},
		{"no ethernet port", network.Snapshot{Primary: network.ConnectionWired}, shelllocale.T("bar-network-no-ethernet")},
		{"offline", network.Snapshot{Primary: network.ConnectionNone}, shelllocale.T("bar-network-offline")},
	}
}

// configuredNetworkModule is the module over snap with cfg's button
// config applied, as appendModule applies it, after one read.
func configuredNetworkModule(t *testing.T, cfg *config.Config, snap network.Snapshot) *networkModule {
	t.Helper()
	m := newTestNetworkModule(t, cfg, snap)
	m.btn.configure(barview.ModuleTitle(config.ModuleNetwork, cfg), barview.ModuleButton(config.ModuleNetwork, cfg), config.ClickConfig{}, nil)
	if err := readAndApply(m.read, m.apply); err != nil {
		t.Fatal(err)
	}
	return m
}

// By default the module shows its icon alone at rest, holding the
// connection's label for the pointer to grow out, and its tooltip and
// accessible name still name the connection at every state: the SSID on
// wifi, wired on ethernet, offline without a connection.
func TestNetworkDefaultHidesTheLabelAndTheTooltipNamesTheConnection(t *testing.T) {
	cfg := config.Defaults()
	if cfg.Network.Label != config.LabelHover {
		t.Fatalf("label defaults to %q, want hover", cfg.Network.Label)
	}
	for _, tc := range networkLinkStates() {
		m := configuredNetworkModule(t, cfg, tc.snap)
		if got := m.btn.Label().Text(); got != tc.label || m.btn.LabelShown() {
			t.Errorf("%s: default label %q shown %v, want %q held hidden at rest", tc.name, got, m.btn.LabelShown(), tc.label)
		}
		want := shelllocale.T("bar-module-network") + ", " + tc.label
		if got := m.btn.TooltipText(); got != want {
			t.Errorf("%s: tooltip %q, want %q", tc.name, got, want)
		}
		if got := m.btn.AccessibleName(); got != want {
			t.Errorf("%s: accessible name %q, want %q", tc.name, got, want)
		}
	}
	cfg.Network.Tooltip = false
	if got := configuredNetworkModule(t, cfg, networkLinkStates()[0].snap).btn.TooltipText(); got != "" {
		t.Errorf("tooltip off: %q, want none", got)
	}
}

// With the label always shown, the label is linkDisplay's at every state, in the
// stylesheet's ink, capped at label-max-length with an ellipsis.
func TestNetworkLabelAlwaysShowsTheLinkLabel(t *testing.T) {
	cfg := config.Defaults()
	cfg.Network.Label = config.LabelAlways
	for _, tc := range networkLinkStates() {
		m := configuredNetworkModule(t, cfg, tc.snap)
		l := m.btn.Label()
		if l.Text() != tc.label || l.Color() != 0 {
			t.Errorf("%s: label %q ink %#08x, want %q in the stylesheet's ink", tc.name, l.Text(), uint32(l.Color()), tc.label)
		}
		if l.MaxWidthChars() != int(cfg.Network.LabelMaxLength) || l.Ellipsize() != widget.EllipsizeEnd {
			t.Errorf("%s: label capped at %d chars, ellipsize %v, want %d with an ellipsis", tc.name, l.MaxWidthChars(), l.Ellipsize(), cfg.Network.LabelMaxLength)
		}
	}
}
