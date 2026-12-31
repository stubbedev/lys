package settings

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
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
	k         *kit
	ctl       netControl
	stop      context.CancelFunc
	state     netState
	problem   *inlineState
	status    *stateBox
	links     *widget.ItemGroup
	linkRows  *widgets.KeptRows[netLinkRow, netLinkRow]
	nets      *widget.ItemGroup
	netRows   *widgets.KeptRows[netRowShape, netRow]
	hidden    *insetRow
	netsSec   *widget.Box
	vpn       *widget.Box
	vpns      *widget.ItemGroup
	vpnRows   *widgets.KeptRows[dbus.ObjectPath, vpnRow]
	vpnSec    *widget.Box
	vpnForm   *vpnForm
	eap       *eapForm
	saved     *widget.Box
	savedNets *widget.ItemGroup
	savedRows *widgets.KeptRows[dbus.ObjectPath, savedNet]
	savedSec  *widget.Box
	proxy     *proxyForm
	proxySec  *widget.Box
	details   *widget.Box
	detRows   *widgets.KeptRows[network.Link, linkDetail]
	detSec    *widget.Box
	pending   string
	asking    string
	password  *widget.Entry
	closed    bool
}

func newNetworkPanel(k *kit) *networkPanel {
	p := &networkPanel{k: k, status: k.stateBox(), links: widget.NewItemGroup(), nets: widget.NewItemGroup()}
	p.linkRows = widgets.NewKeptRows(func(r netLinkRow) netLinkRow { return r }, p.linkRow)
	p.netRows = widgets.NewKeptRows(netRow.shape, p.networkRow)
	p.vpnRows = widgets.NewKeptRows(func(v vpnRow) dbus.ObjectPath { return v.profile.Path }, p.vpnRow)
	p.savedRows = widgets.NewKeptRows(func(n savedNet) dbus.ObjectPath { return n.profile.Path }, p.savedNetRow)
	p.detRows = widgets.NewKeptRows(func(d linkDetail) network.Link { return d.link }, p.detailRows)
	p.root = rootBox{sectionStack(), owned{p}}
	p.root.AddClass("network-panel")
	p.problem = k.inlineState()
	p.root.Append(p.problem.widget(), false)
	p.root.Append(newSection(k, "settings-wifi-section-status", p.status.widget()), false)
	p.eap = newEAPForm(p)
	p.hidden = newInsetRow(p.hiddenForm())
	p.netsSec = newSection(k, "settings-wifi-networks", p.nets)
	p.netsSec.SetVisible(false)
	p.root.Append(p.netsSec, false)
	p.savedNets = widget.NewItemGroup()
	p.saved = gapBox(widget.Column)
	p.saved.Append(k.note(locale.T().Get("settings-wifi-autojoin-hint")), false)
	p.saved.Append(p.savedNets, false)
	p.savedSec = newSection(k, "settings-wifi-saved-section", p.saved)
	p.savedSec.SetVisible(false)
	p.root.Append(p.savedSec, false)
	p.vpns = widget.NewItemGroup()
	p.vpn = gapBox(widget.Column)
	p.vpn.Append(p.vpns, false)
	p.vpn.Append(newInsetRow(k.note(locale.T().Get("settings-vpn-secrets"))).widget(), false)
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

// netLinkRow is a row of the page's status card.
type netLinkRow int

const (
	netLinkWired netLinkRow = iota
	netLinkAirplane
	netLinkNoWifi
	netLinkWifi
)

func (p *networkPanel) show() {
	p.status.state.Clear()
	st := p.state
	p.netsSec.SetVisible(st.wifi && st.wifiOn)
	p.showVPNs()
	p.showSaved()
	p.proxySec.SetVisible(true)
	p.proxy.show(st.proxy)
	p.showDetails()
	var links []netLinkRow
	if st.snap.HasWired {
		links = append(links, netLinkWired)
	}
	if st.radios {
		links = append(links, netLinkAirplane)
	}
	if st.wifi {
		links = append(links, netLinkWifi)
	} else {
		links = append(links, netLinkNoWifi)
	}
	p.links.SetItems(p.linkRows.Of(links)...)
	p.status.content.SetChildren(p.links)
	if st.wifi && st.wifiOn {
		p.showNetworks()
	}
}

// linkRow is r's row, showing the panel's state.
func (p *networkPanel) linkRow(r netLinkRow) widgets.KeptRow[netLinkRow] {
	t := locale.T()
	picture := func(row *settingRow, icon string) *settingRow {
		row.SetMedia(widget.NewThemeIcon(icon, p.k.px(appIconPx)), widget.MediaBare)
		return row
	}
	switch r {
	case netLinkWired:
		row := picture(p.k.row(t.Get("settings-wifi-wired"), ""), wiredIcon)
		return widgets.KeptRow[netLinkRow]{Root: row, Show: func(netLinkRow) { row.SetDescription(wiredDetail(p.state.snap)) }}
	case netLinkAirplane:
		plane := widget.NewSwitch(false)
		plane.SetAccessibleName(t.Get("settings-wifi-airplane"))
		plane.OnChanged = func(on bool) { p.run(func(ctx context.Context) error { return p.ctl.setAirplane(ctx, on) }) }
		row := picture(p.k.row(t.Get("settings-wifi-airplane"), t.Get("settings-wifi-airplane-detail")).withControl(plane), airplaneIcon)
		return widgets.KeptRow[netLinkRow]{Root: row, Show: func(netLinkRow) { showOn(plane, p.state.airplane) }}
	case netLinkNoWifi:
		return widgets.KeptRow[netLinkRow]{Root: picture(p.k.row(t.Get("settings-wifi-title"), t.Get("settings-wifi-no-device")), wifiIcon)}
	case netLinkWifi:
	}
	wifiOn := widget.NewSwitch(false)
	wifiOn.SetAccessibleName(t.Get("settings-wifi-title"))
	wifiOn.OnChanged = func(on bool) { p.run(func(ctx context.Context) error { return p.ctl.setWifi(ctx, on) }) }
	rescan := p.k.reloadButton("settings-wifi-scan", func() {
		p.run(func(ctx context.Context) error { return p.ctl.scan(ctx) })
	})
	row := picture(p.k.row(t.Get("settings-wifi-title"), "").withActions(rescan).withControl(wifiOn), wifiIcon)
	signal := signalMedia{row: row}
	return widgets.KeptRow[netLinkRow]{Root: row, Show: func(netLinkRow) {
		row.SetDescription(wifiDetail(p.state))
		rescan.SetEnabled(p.state.wifiOn)
		showOn(wifiOn, p.state.wifiOn)
		if ap, ok := activeAccessPoint(p.state); ok {
			signal.show(ap.Strength)
		} else if signal.fan != nil {
			signal.fan = nil
			picture(row, wifiIcon)
		}
	}}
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
	p.detSec.SetVisible(len(p.state.details) > 0)
	p.details.SetChildren(p.detRows.Of(p.state.details)...)
}

// linkFact is something a connected link says of itself.
type linkFact struct{ key, value string }

func (p *networkPanel) detailRows(d linkDetail) widgets.KeptRow[linkDetail] {
	t := locale.T()
	title := p.k.row(t.Get(linkTitles[d.link]), "")
	facts := widgets.WholeRows(func(f linkFact) widget.Widget {
		return p.k.row(t.Get(f.key), "").withControl(p.k.label(f.value, css.Monospace))
	})
	group := widget.NewItemGroup()
	return widgets.KeptRow[linkDetail]{Root: group, Show: func(d linkDetail) {
		said := slices.DeleteFunc([]linkFact{
			{"settings-wifi-detail-hardware", d.details.HardwareAddress},
			{"settings-wifi-detail-gateway", d.details.Gateway},
			{"settings-wifi-detail-dns", strings.Join(d.details.DNS, ", ")},
			{"settings-wifi-detail-ip6", d.details.IP6},
		}, func(f linkFact) bool { return f.value == "" })
		group.SetItems(append([]widget.Widget{title}, facts.Of(said)...)...)
	}}
}
