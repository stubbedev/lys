package bar

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const netScanTimeout = 30 * time.Second

type netListState int

const (
	netNormal netListState = iota
	netPasswordEntry
	netConnecting
	netScanning
	netHiddenEntry
	netEnterpriseEntry
)

// netState is one read of NetworkManager for the dropdown.
type netState struct {
	snap  network.Snapshot
	aps   []network.AccessPoint
	known map[string]bool
	// request is the credential the agent asks for, nil for none.
	request *secrets.Request
	// offer is the sign-in the agent offers to keep, nil for none.
	offer *network.SaveOffer
	vpns  []network.VPN
}

// netProgress is the network being joined, its
// current step, and the failure that ended it.
type netProgress struct {
	ssid, step, err string
}

// networkView is the network dropdown: the header (wifi or wired icon,
// scan, the wifi switch), the active connections, NetworkManager's
// pending credential prompt, the VPNs, and the available networks with
// their password form.
type networkView struct {
	ctx  ModuleContext
	font render.Font
	px   float64
	popoverHook

	*widget.Box
	headerIcon   *widget.Icon
	scanBtn      *widget.Button
	wifiSwitch   *widget.Switch
	syncing      bool
	actionFailed *widget.Alert
	active       *netActive
	secret       *netSecretForm
	saveOffer    *netSaveOffer
	vpns         *netVPNs
	vpnForm      *netVPNForm
	body         *widget.Stack
	availSection *widget.Box
	password     *netPasswordForm
	hidden       *netHiddenForm
	enterprise   *netEnterpriseForm
	hiddenCard   *widget.Box
	listCard     *widget.Box
	list         *widget.ItemGroup
	noNetworks   *widget.StatusPage
	noAdapter    *widget.StatusPage
	state        netListState
	cur          netState
	cache        []apSnapshot
	rows         *widgets.KeptRows[apRowKey, apSnapshot]
	selection    *apSnapshot
	signIn       eapTarget
	pendingSSID  string
	progress     netProgress
	// typing is the box of a showing form that holds the keyboard
	// (takeKeys, settleKeys), nil with none.
	typing widget.Widget

	netDeps

	// reads is the view's one reader: NetworkManager ticks, the other
	// feeds, and every re-read after a write go through it.
	reads *refresher[netState]

	*openFollow
	scanDue bool
}

// wifiControl is the wireless device the dropdown drives
// (*network.Wifi).
type wifiControl interface {
	AccessPoints(ctx context.Context) ([]network.AccessPoint, error)
	KnownSSIDs() map[string]bool
	ScanAndWait(ctx context.Context, timeout time.Duration)
	ConnectAndWait(ctx context.Context, ap dbus.ObjectPath, password string, progress func(network.DeviceState)) error
	JoinHiddenAndWait(ctx context.Context, net network.HiddenNetwork, password string, progress func(network.DeviceState)) error
	JoinHiddenEnterpriseAndWait(ctx context.Context, net network.HiddenNetwork, eap network.EAPSettings, progress func(network.DeviceState)) error
	ConnectEnterpriseAndWait(ctx context.Context, ap dbus.ObjectPath, eap network.EAPSettings, progress func(network.DeviceState)) error
	Disconnect(ctx context.Context) error
	Forget(ctx context.Context, ssid string) error
	SetEnabled(ctx context.Context, on bool) error
}

// secretAgent is NetworkManager's pending credential prompt
// (*network.Agent).
type secretAgent interface {
	Request() (secrets.Request, bool)
	Submit(values map[string]string)
	Cancel()
	SaveOffer() (network.SaveOffer, bool)
	DismissSave(uuid string)
}

// netDeps are the services the dropdown drives beside the snapshot
// source; nil members are absent (no wifi device, no agent).
type netDeps struct {
	wifiCtl wifiControl
	agent   secretAgent
	vpn     vpnControl
	// vpnKinds lists the kinds the VPN editor offers
	// (network.AvailableKinds).
	vpnKinds func() []network.VPNKind
	// openFile is the file chooser a wg-quick import goes through.
	openFile fileOpener
	// changes are the extra feeds a re-read follows (saved profiles,
	// the agent, the VPNs).
	changes []func(context.Context) <-chan struct{}
	// saveLogin keeps a connection's typed sign-in in the vault; nil
	// without one.
	saveLogin func(ctx context.Context, name string, e network.VaultEntry) error
}

// networkDeps wires the dropdown to the live network service.
func networkDeps(n *network.Service) netDeps {
	d := netDeps{vpnKinds: network.AvailableKinds, openFile: openFileOnSessionBus}
	if n == nil {
		return d
	}
	if n.Wifi != nil {
		d.wifiCtl = n.Wifi
	}
	if n.Agent != nil {
		d.agent = n.Agent
		d.changes = append(d.changes, n.Agent.Changes)
	}
	if n.Settings != nil {
		d.changes = append(d.changes, n.Settings.Changes)
	}
	if n.VPN != nil {
		d.vpn = n.VPN
		d.changes = append(d.changes, n.VPN.Changes)
	}
	return d
}

func networkDropdown(ctx ModuleContext) widget.Widget {
	deps := networkDeps(ctx.Networking)
	if ctx.Bitwarden != nil {
		deps.saveLogin = ctx.Bitwarden.networkVault().Save
	}
	return newNetworkView(ctx, deps)
}

func newNetworkView(ctx ModuleContext, deps netDeps) *networkView {
	font, px := dropdownFont(ctx)
	v := &networkView{ctx: ctx, font: font, px: px, netDeps: deps}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.reads = newRefresher(ctx, v.life, v.read, v.apply)
	v.reads.shown.moved = v.answered
	// The popover frame: the header strip full width over the content.
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "network-dropdown")

	v.scanBtn = iconButton(widget.NewThemeIcon(symbolic.RefreshCw, int(px)), shelllocale.T("dropdown-network-scan"), v.startScan, "network-scan-btn", css.Ghost, css.Icon)
	v.wifiSwitch = namedSwitch(shelllocale.T("dropdown-network-wifi"), false)
	v.wifiSwitch.OnChanged = v.wifiToggled
	header, icon, _ := dropdownHeaderParts(font, symbolic.Wifi, shelllocale.T("dropdown-network-title"), v.scanBtn, v.wifiSwitch)
	v.headerIcon = icon

	v.active = newNetActive(v)
	v.secret = newNetSecretForm(font, px, deps.agent, v)
	v.saveOffer = newNetSaveOffer(v)

	// The content wraps the active connections, the secret form, and
	// the body stack.
	content := dropdownContent("network-content")
	v.actionFailed = writeAlert(v.font, "network-action-error")
	content.Append(v.actionFailed, false)
	content.Append(v.active, false)
	content.Append(v.secret, false)
	content.Append(v.saveOffer, false)

	browse := widget.NewBox(widget.Column, 2*widget.Current().Spacing, 0)
	v.vpns = newNetVPNs(v)
	browse.Append(v.vpns, false)
	v.password = newNetPasswordForm(v)
	v.enterprise = newNetEnterpriseForm(v)
	v.list = widget.NewItemGroup()
	v.rows = widgets.NewKeptRows(apRowKeyOf, v.row)
	v.listCard = widget.NewBox(widget.Column, 0, 0)
	v.listCard.AddClass(css.Card, "network-list")
	v.listCard.Append(dropdownScroll(v.list, "network-list-scroll"), true)
	v.hidden = newNetHiddenForm(v)
	hiddenCard, hiddenGroup := itemCard()
	hiddenCard.AddClass("network-hidden-entry")
	hiddenRow := widget.NewItem(font, shelllocale.T("dropdown-network-hidden-join"), "")
	hiddenRow.SetSmall(true)
	hiddenRow.SetEllipsize(true)
	hiddenRow.AddClass("network-hidden-join")
	hiddenRow.SetMedia(widget.NewThemeIcon(symbolic.Conceal, itemIconPx), widget.MediaTile)
	hiddenRow.SetOnActivate(v.openHidden)
	hiddenGroup.Append(hiddenRow)
	v.hiddenCard = hiddenCard
	v.availSection = dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-network-available")), v.password, v.enterprise, v.hidden, v.listCard, v.hiddenCard)
	browse.Append(v.availSection, true)
	noNetworks := widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.WifiOff, shelllocale.T("dropdown-network-no-networks-title"), shelllocale.T("dropdown-network-no-networks-description"))
	v.noNetworks = noNetworks
	noAdapter := widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.WifiOff, shelllocale.T("dropdown-network-no-adapter-title"), shelllocale.T("dropdown-network-no-adapter-description"))
	v.noAdapter = noAdapter
	browse.AppendAligned(v.noNetworks, true, widget.AlignCenter)
	browse.AppendAligned(v.noAdapter, true, widget.AlignCenter)
	// Two pages rather than a form hiding the lists in place: the editor
	// is somewhere you go, and coming back is one button. Each page is its
	// own height and the card tweens between them.
	v.vpnForm = newNetVPNForm(v)
	v.body = pageStack()
	pageSlide(v.body, ctx.Config)
	v.body.Add(netPageBrowse, browse)
	v.body.Add(netPageEdit, v.vpnForm)
	content.Append(v.body, true)
	v.Append(header, false)
	v.Append(content, true)

	v.apply(netState{})
	return v
}

// wifi is the wireless device, nil without one.
func (v *networkView) wifi() wifiControl { return v.wifiCtl }

// read snapshots NetworkManager off the loop.
func (v *networkView) read(ctx context.Context) netState {
	var s netState
	if v.ctx.Network != nil {
		var err error
		if s.snap, err = v.ctx.Network.Read(ctx); err != nil && ctx.Err() == nil {
			log.Printf("network dropdown: %v", err)
		}
	}
	if w := v.wifi(); w != nil {
		var err error
		if s.aps, err = w.AccessPoints(ctx); err != nil && ctx.Err() == nil {
			log.Printf("network dropdown: %v", err)
		}
		s.known = w.KnownSSIDs()
	}
	if v.agent != nil {
		s.request = present(v.agent.Request())
		s.offer = present(v.agent.SaveOffer())
	}
	if v.vpn != nil {
		s.vpns = v.vpn.Entries()
	}
	return s
}

// answered reports a card the last read put up and the user has since
// closed: the agent asking the same again is to show again.
func (v *networkView) answered() bool {
	req, offer := v.cur.request, v.cur.offer
	return req != nil && v.secret.showing != secretRequestKey(*req) || offer != nil && v.saveLogin != nil && v.saveOffer.showing.UUID != offer.UUID
}

// apply pushes one read into every part.
func (v *networkView) apply(s netState) {
	v.cur = s
	wifiAvail := v.wifi() != nil
	if wifiAvail {
		v.headerIcon.SetThemeName(symbolic.Wifi)
	} else {
		v.headerIcon.SetThemeName(symbolic.EthernetPort)
	}
	v.syncing = true
	v.wifiSwitch.SetOn(s.snap.WifiEnabled)
	v.syncing = false
	v.wifiSwitch.SetVisible(wifiAvail)
	v.scanBtn.SetVisible(wifiAvail && s.snap.WifiEnabled)
	v.scanBtn.SetEnabled(v.state != netScanning)
	v.scanBtn.SetClass("scanning", v.state == netScanning)
	if s.snap.Wifi == network.StatusConnected {
		v.progress = netProgress{}
	}
	v.active.apply(s.snap, v.progress)
	v.secret.apply(s.request)
	v.saveOffer.apply(s.offer)
	v.vpns.apply(s.vpns)
	if !s.snap.WifiEnabled && wifiAvail {
		v.cache = nil
	}
	v.rebuildList()
	if v.scanDue {
		v.scanDue = false
		v.scanIfEmpty()
	}
}

func (v *networkView) rebuildList() {
	wifiAvail := v.wifi() != nil
	connected := ""
	if v.cur.snap.Wifi == network.StatusConnected {
		connected = v.cur.snap.WifiSSID
	}
	live := sortedUniqueAccessPoints(v.cur.aps, connected, v.cur.known)
	// NM can drop the whole list for a moment mid-scan; folding that in
	// would flash every row stale until the results land.
	if len(live) > 0 || len(v.cache) == 0 || v.state != netScanning {
		v.cache = mergeWithCache(live, v.cache, connected, v.cur.known)
	}
	v.list.SetItems(v.rows.Of(v.cache)...)
	v.availSection.SetVisible(wifiAvail)
	v.password.SetVisible(wifiAvail && v.state == netPasswordEntry)
	v.enterprise.SetVisible(wifiAvail && v.state == netEnterpriseEntry)
	v.hidden.SetVisible(wifiAvail && v.state == netHiddenEntry)
	v.hiddenCard.SetVisible(wifiAvail && v.cur.snap.WifiEnabled && v.state != netHiddenEntry)
	v.listCard.SetVisible(wifiAvail && len(v.cache) > 0)
	v.listCard.SetEnabled(v.state != netConnecting)
	v.hiddenCard.SetEnabled(v.state != netConnecting)
	v.noNetworks.SetVisible(wifiAvail && len(v.cache) == 0)
	v.noAdapter.SetVisible(!wifiAvail)
	v.settleKeys()
}

// formInputs are the first boxes of the forms showing, NetworkManager's
// prompt first: the boxes that take the keyboard.
func (v *networkView) formInputs() []widget.Widget {
	var inputs []widget.Widget
	if v.secret.Visible() && len(v.secret.entries) > 0 {
		inputs = append(inputs, v.secret.entries[0].entry)
	}
	switch {
	case v.body.Visible() == netPageEdit:
		inputs = append(inputs, v.vpnForm.name)
	case v.password.Visible():
		inputs = append(inputs, v.password.secret.entry)
	case v.enterprise.Visible():
		inputs = append(inputs, v.enterprise.identity)
	case v.hidden.Visible():
		inputs = append(inputs, v.hidden.name)
	}
	return inputs
}

// takeKeys focuses input, the first box of a form just shown: the
// dropdown takes the keyboard from the focused window wherever the
// pointer is, so typing reaches the form at once.
func (v *networkView) takeKeys(input widget.Widget) {
	v.typing = input
	v.focus(input)
}

// settleKeys follows the forms going: while the form holding the
// keyboard shows it keeps it; once it goes, the keyboard moves to the
// box of a form still showing, or back to the focused window with none.
func (v *networkView) settleKeys() {
	inputs := v.formInputs()
	if v.typing != nil && slices.Contains(inputs, v.typing) {
		return
	}
	var next widget.Widget
	if len(inputs) > 0 {
		next = inputs[0]
	}
	if next == v.typing {
		return
	}
	v.takeKeys(next)
}

// dropdownFocus implements dropdownFocuser: a form left showing when the
// dropdown closed takes the keyboard again as it reopens.
func (v *networkView) dropdownFocus() widget.Widget { return v.typing }

// apRowKey is what makes a row its network's: its signal is set in
// place.
type apRowKey struct {
	ssid         string
	security     network.SecurityType
	known, stale bool
}

func apRowKeyOf(ap apSnapshot) apRowKey {
	return apRowKey{ssid: ap.ssid, security: ap.security, known: ap.known, stale: ap.stale}
}

// row is a network on lys-ui's Item: the signal icon as the media,
// the name over the security, and on a saved network the forget
// button, shown while hovered or focused, as the action. Activating the
// row - any part of it but the forget button, which keeps its own
// click - selects the network.
func (v *networkView) row(ap apSnapshot) widgets.KeptRow[apSnapshot] {
	ssid := ap.ssid
	row := widget.NewItem(v.font, ap.ssid, rowSecurityLabel(ap))
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("network-ap")
	if ap.stale {
		row.AddClass("stale")
	}
	connect := widget.MenuItem{Label: shelllocale.T("dropdown-network-connect"), OnClick: func() { v.selectNetwork(ssid) }}
	row.SetOnActivate(connect.OnClick)
	ring := newGlyphRing(symbolic.Wifi, 0)
	row.SetMedia(ring, widget.MediaBare)
	set := func(ap apSnapshot) { ring.setPercent(signalStep(ap.strength)) }
	if !ap.known {
		return widgets.KeptRow[apSnapshot]{Root: widget.NewContextMenu(v.font, row, connect), Show: set}
	}
	forget := widget.MenuItem{Label: shelllocale.T("dropdown-network-forget"), OnClick: func() { v.askForget(ssid, v.forget) }}
	forgetBtn := v.ghostText(forget.Label, "network-item-forget", forget.OnClick)
	trailing := widget.NewStack()
	trailing.AddClass("network-item-trailing")
	crossfade(trailing, v.ctx.Config)
	trailing.Add("idle", widget.NewBox(widget.Row, 0, 0))
	trailing.Add("actions", forgetBtn)
	trailing.Show("idle")
	row.AddAction(trailing)
	return widgets.KeptRow[apSnapshot]{Root: widget.NewContextMenu(v.font, newRevealSlot(row, trailing, "idle", "actions"), connect, forget), Show: set}
}

// find is the cached entry for ssid.
func (v *networkView) find(ssid string) (apSnapshot, bool) {
	for _, ap := range v.cache {
		if ap.ssid == ssid {
			return ap, true
		}
	}
	return apSnapshot{}, false
}

// selectNetwork picks ssid: a stale row scans for its network first;
// an unsaved enterprise one asks for its sign-in, another secured
// unknown one for its password; anything else connects.
func (v *networkView) selectNetwork(ssid string) {
	ap, ok := v.find(ssid)
	if !ok {
		return
	}
	v.pendingSSID = ""
	if ap.stale {
		v.pendingSSID = ssid
		v.progress = netProgress{ssid: ssid, step: shelllocale.T("dropdown-network-step-searching")}
		v.active.apply(v.cur.snap, v.progress)
		if v.state != netScanning {
			v.startScan()
		}
		return
	}
	v.selection = &ap
	if ap.join() == search.WifiJoinDirect {
		v.connect("")
		return
	}
	v.askCredentials(ap, "")
}

// askCredentials opens the form ap signs in through: the enterprise
// sign-in for an enterprise network, the password otherwise.
func (v *networkView) askCredentials(ap apSnapshot, errMessage string) {
	if ap.security == network.SecurityEnterprise {
		v.askSignIn(listedEAP{path: ap.path, name: ap.ssid, strength: ap.strength}, errMessage)
		return
	}
	v.state = netPasswordEntry
	v.password.show(ap, errMessage)
	v.rebuildList()
}

// connect joins the selected network.
func (v *networkView) connect(password string) {
	w, sel := v.wifi(), v.selection
	if w == nil || sel == nil {
		return
	}
	path := sel.path
	v.watchConnect(sel.ssid, func(ctx context.Context, progress func(network.DeviceState)) error {
		return w.ConnectAndWait(ctx, path, password, progress)
	})
}

func (v *networkView) openHidden() {
	if v.wifi() == nil {
		return
	}
	v.state, v.selection = netHiddenEntry, nil
	v.hidden.show()
	v.rebuildList()
}

func (v *networkView) joinHidden(net network.HiddenNetwork, password string) {
	w := v.wifi()
	if w == nil {
		return
	}
	v.selection = nil
	v.watchConnect(net.Name(), func(ctx context.Context, progress func(network.DeviceState)) error {
		return w.JoinHiddenAndWait(ctx, net, password, progress)
	})
}

func (v *networkView) watchConnect(ssid string, join func(context.Context, func(network.DeviceState)) error) {
	v.state = netConnecting
	v.progress = netProgress{ssid: ssid}
	v.active.apply(v.cur.snap, v.progress)
	v.rebuildList()
	v.ctx.Go(func() {
		err := join(context.Background(), func(state network.DeviceState) {
			if step := connectionStep(state); step != "" {
				v.ctx.Invoke(func() {
					v.progress.step = step
					v.active.apply(v.cur.snap, v.progress)
				})
			}
		})
		v.ctx.Invoke(func() { v.connectDone(err) })
	})
}

// connectDone is the connection watcher's verdict.
func (v *networkView) connectDone(err error) {
	signIn := v.signIn
	v.signIn = nil
	var ce *network.ConnectError
	switch {
	case err == nil:
		v.state, v.selection = netNormal, nil
		v.progress = netProgress{}
	case errors.As(err, &ce) && ce.Failure == network.FailureAuth && signIn != nil:
		v.progress = netProgress{}
		v.askSignIn(signIn, authFailureMessage(network.SecurityEnterprise))
	case errors.As(err, &ce) && ce.Failure == network.FailureAuth && v.selection != nil:
		v.progress = netProgress{}
		v.askCredentials(*v.selection, authFailureMessage(v.selection.security))
	case errors.As(err, &ce) && ce.Failure == network.FailureSuperseded:
		v.state, v.selection = netNormal, nil
		v.progress = netProgress{}
	case errors.As(err, &ce):
		v.fail(connectFailureMessage(ce.Failure))
	default:
		log.Printf("network: connect: %v", err)
		v.fail(shelllocale.T("dropdown-network-error-generic"))
	}
	v.active.apply(v.cur.snap, v.progress)
	v.rebuildList()
	v.refresh()
}

func (v *networkView) fail(message string) {
	v.state, v.selection = netNormal, nil
	v.progress = netProgress{err: message}
}

// dropdownOpened makes every open of the
// cached instance scans an empty list.
func (v *networkView) dropdownOpened() {
	v.openFollow.dropdownOpened()
	v.scanIfEmpty()
}

// scanIfEmpty scans an empty list, so an empty list is never the first
// thing seen.
func (v *networkView) scanIfEmpty() {
	if v.wifi() != nil && v.cur.snap.WifiEnabled && len(v.cache) == 0 && v.state == netNormal {
		v.startScan()
	}
}

// startScan runs the scan off the loop until NM bumps LastScan or
// netScanTimeout passes.
func (v *networkView) startScan() {
	w := v.wifi()
	if w == nil || v.state == netScanning {
		return
	}
	v.state = netScanning
	v.apply(v.cur)
	v.ctx.Go(func() {
		w.ScanAndWait(v.life, netScanTimeout)
		v.reads.requestThen(v.scanDone)
	})
}

// scanDone is ScanComplete, after the read that followed the scan was
// applied: a pending stale click connects if its network came back,
// else reports it not found.
func (v *networkView) scanDone() {
	if v.state == netScanning {
		v.state = netNormal
	}
	v.apply(v.cur)
	if v.pendingSSID == "" {
		return
	}
	ssid := v.pendingSSID
	v.pendingSSID = ""
	if ap, ok := v.find(ssid); ok && !ap.stale {
		v.progress = netProgress{}
		v.selectNetwork(ssid)
		return
	}
	v.fail(shelllocale.T("dropdown-network-error-not-found"))
	v.active.apply(v.cur.snap, v.progress)
}

func (v *networkView) askForget(ssid string, forget func(ssid string)) {
	v.ctx.showAlert(alertSpec{
		message: shelllocale.T("dropdown-network-forget-confirm", i18n.Str("name", ssid)),
		detail:  shelllocale.T("dropdown-network-forget-confirm-detail"),
		cancel:  shelllocale.T("dropdown-network-cancel"),
		accept:  shelllocale.T("dropdown-network-forget"),
	}, func(accepted bool) {
		if accepted {
			forget(ssid)
		}
	})
}

func (v *networkView) forget(ssid string) {
	v.forgetThen(ssid, nil)
}

func (v *networkView) forgetThen(ssid string, then func()) {
	w := v.wifi()
	if w == nil {
		return
	}
	v.act(func(ctx context.Context) error { return w.Forget(ctx, ssid) }, shelllocale.T("dropdown-network-error-forget", i18n.Str("name", ssid)), then)
}

// act runs write off the loop under the module's write bound, then
// re-reads: a failure shows over the list under failed with the error
// as its description, a write that goes through runs then on the loop
// (nil for nothing).
func (v *networkView) act(write func(context.Context) error, failed string, then func()) {
	v.actionFailed.SetVisible(false)
	serviceWrite(v.ctx, write, func(err error) {
		defer v.refresh()
		reportWrite(v.actionFailed, "network", failed, err)
		if err == nil && then != nil {
			then()
		}
	})
}

// refresh re-reads off the loop and applies, through the view's reader.
func (v *networkView) refresh() { v.reads.request() }

func (v *networkView) wifiToggled(on bool) {
	w := v.wifi()
	if v.syncing || w == nil {
		return
	}
	if !on {
		v.cache, v.pendingSSID, v.selection = nil, "", nil
		v.state = netNormal
	}
	id := "dropdown-network-error-wifi-off"
	if on {
		id = "dropdown-network-error-wifi-on"
	}
	v.act(func(ctx context.Context) error { return w.SetEnabled(ctx, on) }, shelllocale.T(id), nil)
}

// follow re-reads on NetworkManager, saved-profile, and agent changes
// until the dropdown closes.
func (v *networkView) follow(life context.Context) {
	v.scanDue = true
	if v.ctx.Network != nil {
		followInto(life, "network", v.ctx.Network.Subscribe, v.reads)
	} else {
		v.reads.first()
	}
	for _, feed := range v.changes {
		ch := feed(life)
		v.ctx.Go(func() {
			for range ch {
				v.reads.tick()
			}
		})
	}
}

// netActive is a section of the wired and the wifi
// rows, whose hover or keyboard focus swaps the wifi status for the
// disconnect/forget (or dismiss) actions.
type netActive struct {
	*widget.Box
	v                  *networkView
	label              *widget.Label
	wired              *widget.Item
	wifi               *revealItem
	wifiRow            *widget.ContextMenu
	wifiSignal         *glyphRing
	wifiStatus         *widget.Label
	badge              *widget.Badge
	trailing           *widget.Stack
	connected, wifiErr bool
	ssid               string
}

func newNetActive(v *networkView) *netActive {
	a := &netActive{v: v}
	a.label = sectionLabel(v.font, "")
	card, group := itemCard()
	card.AddClass("network-connections-group")
	a.Box = dropdownSection(a.label, card)

	a.wired = widget.NewItem(v.font, shelllocale.T("dropdown-network-ethernet"), "")
	a.wired.SetSmall(true)
	a.wired.SetEllipsize(true)
	a.wired.AddClass("network-active", "ethernet")
	a.wired.SetMedia(widget.NewThemeIcon(symbolic.EthernetPort, itemIconPx), widget.MediaTile)
	a.wired.AddAction(v.statusLabel())
	group.Append(a.wired)

	a.wifi = newRevealItem(widget.NewItem(v.font, "", ""), a.syncTrailing)
	a.wifi.SetSmall(true)
	a.wifi.SetEllipsize(true)
	a.wifi.AddClass("network-active", "wifi")
	a.wifiSignal = newGlyphRing(symbolic.Wifi, 0)
	a.wifi.SetMedia(a.wifiSignal, widget.MediaBare)

	// Sized to the page it shows, so the status sits at the row's end
	// and the address keeps its room until hovering widens the row's
	// actions in.
	a.trailing = widget.NewStack()
	a.trailing.SetHomogeneous(false)
	a.trailing.SetInterpolateSize(true)
	crossfade(a.trailing, v.ctx.Config)
	status := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	a.wifiStatus = v.statusLabel()
	status.AppendAligned(a.wifiStatus, false, widget.AlignCenter)
	a.badge = widget.NewBadge(v.font, "")
	a.badge.SetVariant(widget.BadgeSecondary)
	a.badge.AddClass("network-connection-status")
	status.AppendAligned(a.badge, false, widget.AlignCenter)
	a.trailing.Add("status", status)
	connected := []widget.MenuItem{
		{Label: shelllocale.T("dropdown-network-disconnect"), OnClick: a.disconnect},
		{Label: shelllocale.T("dropdown-network-forget"), OnClick: a.forget},
	}
	failed := []widget.MenuItem{{Label: shelllocale.T("dropdown-network-dismiss"), OnClick: a.dismiss}}
	actions := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
	actions.Append(v.ghostText(connected[0].Label, "network-action-disconnect", connected[0].OnClick), false)
	actions.Append(v.ghostText(connected[1].Label, "network-action-forget", connected[1].OnClick), false)
	a.trailing.Add("actions", actions)
	a.trailing.Add("error-actions", v.ghostText(failed[0].Label, "network-action-dismiss", failed[0].OnClick))
	a.wifi.AddAction(a.trailing)
	a.wifiRow = widget.NewContextMenuFunc(v.font, a.wifi, func() []widget.MenuItem {
		switch {
		case a.connected:
			return connected
		case a.wifiErr:
			return failed
		}
		return nil
	})
	group.Append(a.wifiRow)
	return a
}

func (v *networkView) statusLabel() *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T("dropdown-network-connected"), 0)
	l.AddClass("network-connection-status", css.Caption, css.DimLabel)
	return l
}

// ghostText is a small ghost text button: a row's or a form's quiet
// action.
func (v *networkView) ghostText(text, class string, onClick func()) *widget.Button {
	return dropdownButton(v.buttonLabel(text), onClick, class, css.Ghost, css.Small)
}

// outlineText is a form's dismissing action, lys-ui's outline button.
func (v *networkView) outlineText(text, class string, onClick func()) *widget.Button {
	return dropdownButton(v.buttonLabel(text), onClick, class, css.Outline)
}

// primaryText is a PrimaryButton: the accent-filled action of a form.
func (v *networkView) primaryText(text, class string, onClick func()) *widget.Button {
	return dropdownButton(v.buttonLabel(text), onClick, class, css.SuggestedAction)
}

func (v *networkView) buttonLabel(text string) *widget.Label {
	return widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, text, 0)
}

// errorLabel is a form's error line: wrapped, in lys-ui's error color,
// hidden until there is something to say.
func (v *networkView) errorLabel() *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	l.AddClass(css.Error)
	l.SetWrap(true)
	l.SetVisible(false)
	return l
}

// netBadgeClasses color the wifi row's badge.
var netBadgeClasses = []string{css.Error, css.Warning}

// apply updates the cards from the snapshot and the progress.
func (a *netActive) apply(s network.Snapshot, p netProgress) {
	connecting := p.ssid != "" || s.Wifi == network.StatusConnecting
	a.connected = s.Wifi == network.StatusConnected
	a.wifiErr = p.err != "" && s.Wifi != network.StatusConnected
	a.ssid = s.WifiSSID
	a.SetVisible(s.Wifi == network.StatusConnected || s.Wired == network.StatusConnected || connecting || p.err != "")
	if s.Wired == network.StatusConnected && s.Wifi == network.StatusConnected {
		a.label.SetText(shelllocale.T("dropdown-network-active-connections"))
	} else {
		a.label.SetText(shelllocale.T("dropdown-network-active-connection"))
	}

	a.wired.SetVisible(s.Wired == network.StatusConnected)
	speed := ""
	if s.WiredSpeed > 0 {
		speed = formatWiredSpeed(s.WiredSpeed)
		if s.WiredIP4 != "" {
			speed = s.WiredIP4 + " - " + speed
		}
	}
	a.wired.SetDescription(speed)

	a.wifiRow.SetVisible(s.Wifi == network.StatusConnected || connecting || p.err != "")
	if a.wifiErr {
		a.wifiSignal.glyph.SetThemeName(symbolic.WifiOff)
		a.wifiSignal.SetValue(0)
	} else {
		a.wifiSignal.glyph.SetThemeName(symbolic.Wifi)
		a.wifiSignal.setPercent(s.WifiStrength)
	}
	a.wifiSignal.SetClass(css.Error, a.wifiErr)
	a.wifi.SetClass(css.Error, a.wifiErr)
	a.wifi.SetClass("wifi", !a.wifiErr)
	switch {
	case s.WifiSSID != "":
		a.wifi.SetTitle(s.WifiSSID)
	case p.ssid != "":
		a.wifi.SetTitle(p.ssid)
	default:
		a.wifi.SetTitle(shelllocale.T("dropdown-network-wifi"))
	}
	detail := ""
	switch {
	case p.err != "":
		detail = p.err
	case p.step != "":
		detail = p.step
	default:
		band := frequencyBand(s.WifiFrequency)
		switch {
		case s.WifiIP4 != "" && band != "":
			detail = s.WifiIP4 + " - " + band
		case s.WifiIP4 != "":
			detail = s.WifiIP4
		default:
			detail = band
		}
	}
	a.wifi.SetDescription(detail)
	a.wifi.SetTooltip(p.err)

	a.wifiStatus.SetVisible(s.Wifi == network.StatusConnected && !connecting && p.err == "")
	switch {
	case p.err != "":
		a.badge.SetText(shelllocale.T("dropdown-network-error"))
		a.badge.SetOneClass(netBadgeClasses, css.Error)
	case connecting:
		a.badge.SetText(shelllocale.T("dropdown-network-connecting"))
		a.badge.SetOneClass(netBadgeClasses, css.Warning)
	}
	a.badge.SetVisible(connecting || p.err != "")
	a.syncTrailing()
}

// syncTrailing picks the hover stack's page; a row with actions takes
// the keyboard, and Enter on it moves the focus to its first action.
func (a *netActive) syncTrailing() {
	revealed := a.wifi.revealed()
	switch {
	case revealed && a.connected:
		a.trailing.Show("actions")
	case revealed && a.wifiErr:
		a.trailing.Show("error-actions")
	default:
		a.trailing.Show("status")
	}
	if a.connected || a.wifiErr {
		a.wifi.SetOnActivate(a.focusActions)
	} else {
		a.wifi.SetOnActivate(nil)
	}
}

func (a *netActive) focusActions() {
	if first := widget.FirstFocusable(a.trailing.Page(a.trailing.Visible())); first != nil {
		a.v.focus(first)
	}
}

func (a *netActive) disconnect() {
	w := a.v.wifi()
	if w == nil {
		return
	}
	ssid := a.ssid
	a.v.act(w.Disconnect, shelllocale.T("dropdown-network-error-disconnect", i18n.Str("name", ssid)), nil)
}

// forget is the saved profiles go, then the link.
func (a *netActive) forget() {
	if a.ssid == "" {
		return
	}
	a.v.askForget(a.ssid, func(ssid string) {
		a.v.forgetThen(ssid, a.disconnect)
	})
}

func (a *netActive) dismiss() {
	a.v.progress.err = ""
	a.apply(a.v.cur.snap, a.v.progress)
}

// netPasswordForm is the network as the form card's
// subject, the masked password box, the error from a refused attempt,
// Cancel and Connect.
type netPasswordForm struct {
	*formCard
	v          *networkView
	secret     *secretEntry
	errLabel   *widget.Label
	connectBtn *widget.Button
}

func newNetPasswordForm(v *networkView) *netPasswordForm {
	f := &netPasswordForm{v: v}
	f.formCard = newFormCard(v.font, v.px, signalStrengthIcon(0), cardAction{label: shelllocale.T("dropdown-network-cancel"), run: f.cancel}, "network-password-card")
	f.secret = newSecretEntry(v.font, v.px)
	f.secret.entry.AddClass("network-password-input")
	f.secret.entry.SetPlaceholder(shelllocale.T("dropdown-network-password-placeholder"))
	f.secret.entry.OnActivate = func(string) { f.connect() }
	f.secret.entry.OnChanged = func(password string) { f.connectBtn.SetEnabled(password != "") }
	f.body.Append(f.secret.entry, false)
	f.errLabel = v.errorLabel()
	f.body.Append(f.errLabel, false)
	f.connectBtn = v.primaryText(shelllocale.T("dropdown-network-connect"), "network-password-connect", f.connect)
	f.connectBtn.SetEnabled(false)
	f.body.Append(formActions(
		v.outlineText(shelllocale.T("dropdown-network-cancel"), "network-password-cancel", f.cancel),
		f.connectBtn,
	), false)
	f.SetVisible(false)
	return f
}

// show opens the form; the box takes the keyboard at once.
func (f *netPasswordForm) show(ap apSnapshot, errMessage string) {
	barview.ShowIcon(f.icon, signalStrengthIcon(ap.strength))
	f.head.SetTitle(ap.ssid)
	f.head.SetDescription(securityLabel(ap.security))
	f.secret.reset()
	f.showError(errMessage)
	f.SetVisible(true)
	f.v.takeKeys(f.secret.entry)
}

func (f *netPasswordForm) showError(message string) {
	f.errLabel.SetText(message)
	f.errLabel.SetVisible(message != "")
}

func (f *netPasswordForm) connect() {
	password := f.secret.entry.Text()
	if password == "" {
		f.showError(shelllocale.T("dropdown-network-hidden-error-password"))
		return
	}
	f.secret.reset()
	f.v.connect(password)
}

func (f *netPasswordForm) cancel() {
	f.secret.reset()
	f.v.state, f.v.selection = netNormal, nil
	f.v.rebuildList()
}

// netSecretForm: NetworkManager's pending credential
// prompt (a VPN password, a 2FA code), answered through the agent: the
// connection as the form card's subject, the challenge, and a field per
// asked secret. The network dropdown and the standalone prompt
// (netPromptSurface) each show one, the keys moving as its host says.
type netSecretForm struct {
	*formCard
	font    render.Font
	px      float64
	agent   secretAgent
	keys    formKeys
	message *widget.Label
	fields  *widget.Box
	entries []netSecretField
	showing string
}

// formKeys is what a form's host does with the keyboard: take moves it
// to a box just shown, settle follows the form going.
type formKeys interface {
	takeKeys(input widget.Widget)
	settleKeys()
}

type netSecretField struct {
	key   string
	entry *widget.Entry
}

func newNetSecretForm(font render.Font, px float64, agent secretAgent, keys formKeys) *netSecretForm {
	f := &netSecretForm{font: font, px: px, agent: agent, keys: keys}
	f.formCard = newFormCard(font, px, config.IconChoice{Name: symbolic.Lock}, cardAction{label: shelllocale.T("dropdown-network-cancel"), run: f.cancel}, "network-password-card", "network-secret-card")
	f.head.SetDescription(shelllocale.T("dropdown-network-secret-title"))
	f.message = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	f.message.AddClass("network-secret-message", css.DimLabel)
	f.message.SetWrap(true)
	// The challenge must not drive the popover's width.
	f.message.SetMaxWidthChars(32)
	f.body.Append(f.message, false)
	f.fields = widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	f.body.Append(f.fields, false)
	f.body.Append(formActions(
		dropdownButton(widget.NewLabel(widget.TextFace{Font: font, Px: px}, shelllocale.T("dropdown-network-cancel"), 0), f.cancel, "network-password-cancel", css.Outline),
		dropdownButton(widget.NewLabel(widget.TextFace{Font: font, Px: px}, shelllocale.T("dropdown-network-secret-submit"), 0), f.submit, "network-password-connect", css.SuggestedAction),
	), false)
	f.SetVisible(false)
	return f
}

// secretRequestKey names one prompt NetworkManager put up: a new key is
// a new prompt, so its fields are built afresh.
func secretRequestKey(req secrets.Request) string {
	return req.UUID + "\x00" + req.Setting + "\x00" + req.Message
}

// secretFieldLabel is the dropdown's own wording for the
// common keys, else the service's label.
func secretFieldLabel(field secrets.Field) string {
	switch field.Key {
	case "password", "passwd", "psk", "leap-password", "secret":
		return shelllocale.T("dropdown-network-secret-password")
	case "user", "username", "user-name":
		return shelllocale.T("dropdown-network-secret-username")
	case "pin":
		return shelllocale.T("dropdown-network-secret-pin")
	case "usergroup":
		return shelllocale.T("dropdown-network-secret-group")
	case "domain":
		return shelllocale.T("dropdown-network-secret-domain")
	case "wep-key0", "wep-key1", "wep-key2", "wep-key3":
		return shelllocale.T("dropdown-network-secret-wep-key")
	case network.WireGuardPrivateKey:
		return shelllocale.T("dropdown-network-secret-private-key")
	case "private-key-password":
		return shelllocale.T("dropdown-network-secret-private-key-password")
	}
	return field.Label
}

// apply mirrors the agent's pending prompt: a new request rebuilds the
// fields and takes the keyboard; none hides the form, which, answered,
// cancelled or withdrawn, gives the keyboard back.
func (f *netSecretForm) apply(req *secrets.Request) {
	if req == nil {
		shown := f.showing != ""
		f.showing = ""
		f.entries = nil
		f.fields.Clear()
		f.SetVisible(false)
		if shown {
			f.keys.settleKeys()
		}
		return
	}
	key := secretRequestKey(*req)
	if key == f.showing {
		return
	}
	f.showing = key
	f.head.SetTitle(req.Name)
	f.message.SetText(req.Message)
	f.message.SetVisible(req.Message != "")
	f.fields.Clear()
	f.entries = nil
	for _, field := range req.Fields {
		var entry *widget.Entry
		if field.Secret {
			entry = newSecretEntry(f.font, f.px).entry
		} else {
			entry = widget.NewEntry(widget.TextFace{Font: f.font, Px: f.px}, 0)
		}
		entry.AddClass("network-password-input")
		f.fields.Append(widget.NewField(f.font, secretFieldLabel(field), entry), false)
		entry.OnActivate = func(string) { f.submit() }
		f.entries = append(f.entries, netSecretField{key: field.Key, entry: entry})
	}
	f.SetVisible(true)
	if len(f.entries) > 0 {
		f.keys.takeKeys(f.entries[0].entry)
	}
}

func (f *netSecretForm) submit() {
	if f.agent == nil {
		return
	}
	values := make(map[string]string, len(f.entries))
	for _, e := range f.entries {
		values[e.key] = e.entry.Text()
	}
	f.agent.Submit(values)
	f.apply(nil)
}

func (f *netSecretForm) cancel() {
	if f.agent != nil {
		f.agent.Cancel()
	}
	f.apply(nil)
}
