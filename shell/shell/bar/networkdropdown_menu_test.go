package bar

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

var netDropdownSize = widget.Size{W: 380, H: 600}

func TestNetworkRowsContextMenus(t *testing.T) {
	wifi := &fakeWifiCtl{
		aps:   []network.AccessPoint{netAP("cafe", 60, network.SecurityWPA2, "/ap/2"), netAP("saved", 70, network.SecurityWPA2, "/ap/3")},
		known: map[string]bool{"saved": true},
	}
	v, _, _ := newNetTestView(t, network.Snapshot{WifiEnabled: true}, netDeps{wifiCtl: wifi})
	rows := treetest.WithClass(v.list, "network-ap")
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want saved and cafe", len(rows))
	}
	var saved, cafe []widget.MenuItem
	doOnLoopOf(v.ctx, func() {
		saved = menutest.RightClick(t, v.list, rows[0].(widget.Boundser), netDropdownSize)
		cafe = menutest.RightClick(t, v.list, rows[1].(widget.Boundser), netDropdownSize)
	})
	connect, forget := shelllocale.T("dropdown-network-connect"), shelllocale.T("dropdown-network-forget")
	if got := menutest.Labels(saved); !slices.Equal(got, []string{connect, forget}) {
		t.Errorf("the saved network's menu = %q", got)
	}
	if got := menutest.Labels(cafe); !slices.Equal(got, []string{connect}) {
		t.Errorf("the unsaved network's menu = %q, want no Forget", got)
	}

	alerts := &fakeAlert{}
	doOnLoopOf(v.ctx, func() {
		v.ctx.Alert = alerts.ask
		menutest.Choose(t, saved, forget)
	})
	if len(alerts.specs) != 1 {
		t.Fatalf("alerts = %+v, want Forget to ask first", alerts.specs)
	}
	doOnLoopOf(v.ctx, func() { alerts.answers[0](true) })
	waitHeadless(t, v.ctx.loop, "the forget", func() bool { _, f, _, _, _ := wifi.calls(); return slices.Equal(f, []string{"saved"}) })

	doOnLoopOf(v.ctx, func() { menutest.Choose(t, cafe, connect) })
	if v.state != netPasswordEntry {
		t.Errorf("Connect on a secured network left state %d, want the password asked", v.state)
	}
}

func TestNetworkActiveWifiContextMenu(t *testing.T) {
	wifi := &fakeWifiCtl{}
	v, _, _ := newNetTestView(t, network.Snapshot{WifiEnabled: true, HasWired: true, Wired: network.StatusConnected, Wifi: network.StatusConnected, WifiSSID: "home"}, netDeps{wifiCtl: wifi})
	settleNetReads(t, v)
	var active, wired []widget.MenuItem
	doOnLoopOf(v.ctx, func() {
		active = menutest.RightClick(t, v, v.active.wifi, netDropdownSize)
		wired = menutest.RightClick(t, v, v.active.wired, netDropdownSize)
	})
	disconnect := shelllocale.T("dropdown-network-disconnect")
	if got, want := menutest.Labels(active), []string{disconnect, shelllocale.T("dropdown-network-forget")}; !slices.Equal(got, want) {
		t.Fatalf("the connection's menu = %q, want %q", got, want)
	}
	if wired != nil {
		t.Errorf("the wired row, which offers no action, opened %q", menutest.Labels(wired))
	}
	doOnLoopOf(v.ctx, func() { menutest.Choose(t, active, disconnect) })
	waitHeadless(t, v.ctx.loop, "the disconnect", func() bool { _, _, _, _, n := wifi.calls(); return n == 1 })
}

func TestVPNRowsContextMenus(t *testing.T) {
	vpn := &fakeVPN{entries: []network.VPN{
		{UUID: "u1", Name: "Work", State: network.VPNConnected},
		{UUID: "u2", Name: "Home", State: network.VPNFailed, Detail: "wrong username or password"},
	}}
	v, _ := newVPNTestView(t, vpn, nil)
	doOnLoopOf(v.ctx, func() { v.apply(v.read(context.Background())) })
	rows := vpnRows(v)
	var work, home, add []widget.MenuItem
	doOnLoopOf(v.ctx, func() {
		work = menutest.RightClick(t, v, rows[0], netDropdownSize)
		home = menutest.RightClick(t, v, rows[1], netDropdownSize)
		add = menutest.RightClick(t, v, v.vpns.add, netDropdownSize)
	})
	edit := shelllocale.T("dropdown-network-vpn-edit")
	if got, want := menutest.Labels(work), []string{shelllocale.T("dropdown-network-disconnect"), edit}; !slices.Equal(got, want) {
		t.Errorf("the connected profile's menu = %q, want %q", got, want)
	}
	connect := shelllocale.T("dropdown-network-connect")
	if got, want := menutest.Labels(home), []string{connect, edit}; !slices.Equal(got, want) {
		t.Errorf("the failed profile's menu = %q, want %q", got, want)
	}
	if add != nil {
		t.Errorf("the add row opened %q", menutest.Labels(add))
	}
	doOnLoopOf(v.ctx, func() { menutest.Choose(t, home, connect) })
	waitHeadless(t, v.ctx.loop, "the toggle", func() bool { _, _, _, tg := vpn.writes(); return slices.Equal(tg, []string{"u2"}) })
}
