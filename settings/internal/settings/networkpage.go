package settings

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	networkPageID   = "wifi"
	networkScanWait = 4 * time.Second
	networkCallWait = network.ConnectTimeout + 5*time.Second
)

const (
	wifiIcon     = symbolic.Wifi
	wiredIcon    = symbolic.EthernetPort
	airplaneIcon = symbolic.Plane
)

func wifiPage(*config.Config) pageSpec {
	return pageSpec{
		id: networkPageID, navKey: "settings-nav-wifi", icon: symbolic.Wifi,
		header: "settings-page-wifi",
		footer: func(k *kit) widget.Widget { return newNetworkPanel(k).widget() },
	}
}

type networkPanel struct {
	onBox
	k        *kit
	ctl      netControl
	stop     context.CancelFunc
	state    netState
	problem  *inlineState
	status   *stateBox
	nets     *widget.Box
	netsSec  *widget.Box
	vpn      *widget.Box
	vpnSec   *widget.Box
	vpnForm  *vpnForm
	eap      *eapForm
	saved    *widget.Box
	savedSec *widget.Box
	proxy    *proxyForm
	proxySec *widget.Box
	details  *widget.Box
	detSec   *widget.Box
	pending  string
	asking   string
	password *widget.Entry
	closed   bool
}

func newNetworkPanel(k *kit) *networkPanel {
	p := &networkPanel{k: k, status: k.stateBox(), nets: gapBox(widget.Column)}
	p.root = rootBox{sectionStack(), owned{p}}
	p.root.AddClass("network-panel")
	p.problem = k.inlineState()
	p.root.Append(p.problem.widget(), false)
	p.root.Append(newSection(k, "settings-wifi-section-status", p.status.widget()), false)
	p.eap = newEAPForm(p)
	p.netsSec = newSection(k, "settings-wifi-networks", p.nets)
	p.netsSec.SetVisible(false)
	p.root.Append(p.netsSec, false)
	p.saved = gapBox(widget.Column)
	p.savedSec = newSection(k, "settings-wifi-saved-section", p.saved)
	p.savedSec.SetVisible(false)
	p.root.Append(p.savedSec, false)
	p.vpn = gapBox(widget.Column)
	p.vpnForm = newVPNForm(p)
	vpnBody := gapBox(widget.Column)
	vpnBody.Append(p.vpn, false)
	addVPN := k.listAddButton("settings-vpn-add", func() { p.vpnForm.open("", "", vpnProfile{}) })
	vpnBody.Append(newInsetAction(addVPN).widget(), false)
	vpnBody.Append(p.vpnForm.row.widget(), false)
	p.vpnSec = newSection(k, "settings-vpn-section", vpnBody)
	p.vpnSec.SetVisible(false)
	p.root.Append(p.vpnSec, false)
	p.proxy = newProxyForm(p)
	p.proxySec = newSection(k, "settings-proxy-section", p.proxy.widget())
	p.proxySec.SetVisible(false)
	p.root.Append(p.proxySec, false)
	p.details = gapBox(widget.Column)
	p.detSec = newSection(k, "settings-wifi-section-details", p.details)
	p.detSec.SetVisible(false)
	p.root.Append(p.detSec, false)
	p.status.state.Loading(locale.T().Get("settings-wifi-loading"))
	type opened struct {
		ctl   netControl
		state netState
		err   error
	}
	asyncAlways(k, func() opened {
		ctl, err := k.network()
		if err != nil {
			return opened{err: err}
		}
		st, err := callWithin(networkCallWait, ctl.read)
		if err != nil {
			return opened{err: errors.Join(err, ctl.close())}
		}
		return opened{ctl: ctl, state: st}
	}, func(o opened) {
		if p.closed {
			if o.ctl != nil {
				_ = o.ctl.close()
			}
			return
		}
		if o.err != nil {
			p.unavailable(o.err)
			return
		}
		p.ctl, p.state = o.ctl, o.state
		p.follow()
		p.show()
		p.run(func(ctx context.Context) error { return p.ctl.scan(ctx) })
	})
	return p
}

func (p *networkPanel) configChanged() { p.proxy.configChanged() }

func (p *networkPanel) unavailable(err error) {
	p.status.content.Clear()
	p.netsSec.SetVisible(false)
	p.savedSec.SetVisible(false)
	p.vpnSec.SetVisible(false)
	p.proxySec.SetVisible(false)
	p.status.state.Unavailable(symbolic.WifiOff, locale.T().Get("settings-wifi-unavailable"), err)
}

func (p *networkPanel) follow() {
	ctx, cancel := context.WithCancel(context.Background())
	p.stop = cancel
	ticks, err := p.ctl.changes(ctx)
	if err != nil {
		p.fail(err)
		return
	}
	followTicks(p.k, ticks, p.reload)
}

func (p *networkPanel) reload() {
	if p.closed || p.ctl == nil {
		return
	}
	ctl := p.ctl
	async(p.k, func() netReadResult {
		st, err := callWithin(networkCallWait, ctl.read)
		return netReadResult{st, err}
	}, func(r netReadResult) {
		if p.closed {
			return
		}
		if r.err != nil {
			p.fail(r.err)
			return
		}
		p.state = r.state
		p.show()
	})
}

type netReadResult struct {
	state netState
	err   error
}

func (p *networkPanel) run(work func(ctx context.Context) error) {
	ctl := p.ctl
	if ctl == nil {
		return
	}
	async(p.k, func() error {
		return doWithin(networkCallWait, work)
	}, func(err error) {
		p.pending = ""
		p.fail(err)
		p.reload()
	})
}

func (p *networkPanel) fail(err error) {
	if err == nil {
		p.problem.Clear()
		return
	}
	t := locale.T()
	for sentinel, key := range hiddenProblems {
		if errors.Is(err, sentinel) {
			p.problem.Error(t.Get(key, i18n.Int("max", network.MaxSSIDBytes)), nil, nil)
			return
		}
	}
	if ce, ok := errors.AsType[*network.ConnectError](err); ok {
		if ce.Failure == network.FailureSuperseded {
			p.problem.Clear()
			return
		}
		p.problem.Error(t.Get("settings-wifi-failed-"+connectFailureKey(ce.Failure)), err, nil)
		return
	}
	p.problem.Error(t.Get("settings-network-failed"), err, nil)
}

func connectFailureKey(f network.ConnectFailure) string {
	switch f {
	case network.FailureAuth:
		return "auth"
	case network.FailureTimeout:
		return "timeout"
	case network.FailureNotFound:
		return "not-found"
	case network.FailureIPConfig:
		return "ip"
	case network.FailureGeneric, network.FailureSuperseded:
	}
	return "generic"
}

func (p *networkPanel) close() {
	p.closed = true
	if p.stop != nil {
		p.stop()
	}
	if p.ctl != nil {
		_ = p.ctl.close()
		p.ctl = nil
	}
}

func (p *networkPanel) show() {
	p.status.content.Clear()
	p.nets.Clear()
	p.status.state.Clear()
	t := locale.T()
	st := p.state
	status := widget.NewItemGroup()
	p.status.content.Append(status, false)
	p.netsSec.SetVisible(st.wifi && st.wifiOn)
	p.showVPNs()
	p.showSaved()
	p.proxySec.SetVisible(true)
	p.proxy.show(st.proxy)
	p.showDetails()
	if st.snap.HasWired {
		wired := p.k.row(t.Get("settings-wifi-wired"), wiredDetail(st.snap))
		wired.SetMedia(widget.NewThemeIcon(wiredIcon, p.k.px(appIconPx)), widget.MediaBare)
		status.Append(wired)
	}
	if st.radios {
		plane := widget.NewSwitch(st.airplane)
		plane.SetAccessibleName(t.Get("settings-wifi-airplane"))
		plane.OnChanged = func(on bool) { p.run(func(ctx context.Context) error { return p.ctl.setAirplane(ctx, on) }) }
		row := p.k.row(t.Get("settings-wifi-airplane"), t.Get("settings-wifi-airplane-detail")).withControl(plane)
		row.SetMedia(widget.NewThemeIcon(airplaneIcon, p.k.px(appIconPx)), widget.MediaBare)
		status.Append(row)
	}
	if !st.wifi {
		none := p.k.row(t.Get("settings-wifi-title"), t.Get("settings-wifi-no-device"))
		none.SetMedia(widget.NewThemeIcon(wifiIcon, p.k.px(appIconPx)), widget.MediaBare)
		status.Append(none)
		return
	}
	wifiOn := widget.NewSwitch(st.wifiOn)
	wifiOn.SetAccessibleName(t.Get("settings-wifi-title"))
	wifiOn.OnChanged = func(on bool) { p.run(func(ctx context.Context) error { return p.ctl.setWifi(ctx, on) }) }
	rescan := p.k.reloadButton("settings-wifi-scan", func() {
		p.run(func(ctx context.Context) error { return p.ctl.scan(ctx) })
	})
	rescan.SetEnabled(st.wifiOn)
	wifiRow := p.k.row(t.Get("settings-wifi-title"), wifiDetail(st)).withActions(rescan).withControl(wifiOn)
	if ap, ok := activeAccessPoint(st); ok {
		wifiRow.SetMedia(signalIcon(ap.Strength), widget.MediaBare)
	} else {
		wifiRow.SetMedia(widget.NewThemeIcon(wifiIcon, p.k.px(appIconPx)), widget.MediaBare)
	}
	status.Append(wifiRow)
	if !st.wifiOn {
		return
	}
	list := widget.NewItemGroup()
	signIn := p.eap.target != nil
	for _, ap := range visibleNetworks(st.aps) {
		list.Append(p.networkRow(ap))
		if p.signingIn(ap.Name()) {
			list.Append(p.eap.row.widget())
			signIn = false
		}
	}
	list.Append(newInsetRow(p.hiddenForm()).widget())
	if signIn {
		list.Append(p.eap.row.widget())
	}
	p.nets.Append(list, false)
}

func wiredDetail(s network.Snapshot) string {
	t := locale.T()
	if s.Wired != network.StatusConnected {
		return t.Get("settings-wifi-wired-down")
	}
	return addressed(t, "settings-wifi-wired-up", s.WiredIP4, i18n.Str("speed", strconv.FormatUint(uint64(s.WiredSpeed), 10)))
}

func wifiDetail(st netState) string {
	t := locale.T()
	switch {
	case !st.wifiOn:
		return t.Get("settings-wifi-off")
	case st.active == "":
		return t.Get("settings-wifi-not-connected")
	}
	return addressed(t, "settings-wifi-connected-to", st.snap.WifiIP4, i18n.Str("name", st.active))
}

// addressed is the status message key with the connection's address,
// or its -unaddressed form while the connection has none yet.
func addressed(t *i18n.Loader, key, address string, args ...i18n.Arg) string {
	if address == "" {
		return t.Get(key+"-unaddressed", args...)
	}
	return t.Get(key, append(args, i18n.Str("address", address))...)
}

var linkTitles = map[network.Link]string{network.LinkWired: "settings-wifi-wired", network.LinkWifi: "settings-wifi-title"}

func (p *networkPanel) showDetails() {
	p.details.Clear()
	t := locale.T()
	p.detSec.SetVisible(len(p.state.details) > 0)
	for _, d := range p.state.details {
		rows := widget.NewItemGroup()
		rows.Append(p.k.row(t.Get(linkTitles[d.link]), ""))
		for _, f := range []struct{ key, value string }{
			{"settings-wifi-detail-hardware", d.details.HardwareAddress},
			{"settings-wifi-detail-gateway", d.details.Gateway},
			{"settings-wifi-detail-dns", strings.Join(d.details.DNS, ", ")},
			{"settings-wifi-detail-ip6", d.details.IP6},
		} {
			if f.value != "" {
				rows.Append(p.k.row(t.Get(f.key), "").withControl(p.k.label(f.value, css.Monospace)))
			}
		}
		p.details.Append(rows, false)
	}
}
