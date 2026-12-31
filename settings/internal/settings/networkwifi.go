package settings

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

var hiddenProblems = map[error]string{
	network.ErrHiddenNameEmpty:   "settings-wifi-hidden-name-empty",
	network.ErrHiddenNameTooLong: "settings-wifi-hidden-name-long",
	network.ErrPasswordNeeded:    "settings-wifi-hidden-password-needed",
}

var hiddenSecurities = []network.SecurityType{network.SecurityNone, network.SecurityWPA2, network.SecurityWPA3, network.SecurityWEP, network.SecurityEnterprise}

// activeAccessPoint is the strongest access point of the network
// Wi-Fi is connected to; false while it is connected to none in range.
func activeAccessPoint(st netState) (network.AccessPoint, bool) {
	if !st.wifiOn || st.active == "" {
		return network.AccessPoint{}, false
	}
	i := slices.IndexFunc(visibleNetworks(st.aps), func(ap network.AccessPoint) bool { return ap.Name() == st.active })
	if i < 0 {
		return network.AccessPoint{}, false
	}
	return visibleNetworks(st.aps)[i], true
}

// signalArcs is how many arcs of the Wi-Fi fan a signal can light over
// its dot: four strengths, each drawn apart.
const signalArcs = 3

// signalFan draws a strength as the Wi-Fi fan, its dot and the arcs it
// reaches lit and the rest faint, so every strength keeps the glyph's
// shape and reads apart from the next; its percentage is its name.
type signalFan struct {
	area *widget.DrawingArea
	lit  int
}

func newSignalFan(strength uint8) *signalFan {
	px := widget.Current().Px(appIconPx)
	fan := &signalFan{area: widget.NewDrawingArea(px, px)}
	fan.area.OnDraw = func(cv *render.Canvas, r render.Rect) {
		th := widget.Current()
		unit := float64(r.W) / 24
		cx, cy := float64(r.X)+float64(12*unit), float64(r.Y)+float64(20*unit)
		half := math.Asin(0.7)
		cv.Arc(cx, cy, unit/2, unit, 0, 2*math.Pi, th.Text)
		for arc := 1; arc <= signalArcs; arc++ {
			col := th.Border
			if arc <= fan.lit {
				col = th.Text
			}
			cv.Arc(cx, cy, float64(5*arc)*unit, 2*unit, -math.Pi/2-half, 2*half, col)
		}
	}
	fan.show(strength)
	return fan
}

func (f *signalFan) show(strength uint8) {
	f.area.SetAccessibleName(locale.T().Get("settings-wifi-signal", i18n.Int("percent", int64(strength))))
	if lit := config.SignalIndex(strength, signalArcs+1); lit != f.lit {
		f.lit = lit
		f.area.Invalidate()
	}
}

// signalMedia leads a row with the signal of its network.
type signalMedia struct {
	row *settingRow
	fan *signalFan
}

func (m *signalMedia) show(strength uint8) {
	if m.fan != nil {
		m.fan.show(strength)
		return
	}
	m.fan = newSignalFan(strength)
	m.row.SetMedia(m.fan.area, widget.MediaBare)
}

// savedNet is a saved Wi-Fi network and what its row says of it.
type savedNet struct {
	profile network.Profile
	detail  string
}

// showSaved lists the saved Wi-Fi networks, in range or not, each with
// whether it joins by itself and Forget.
func (p *networkPanel) showSaved() {
	t := locale.T()
	st := p.state
	p.savedSec.SetVisible(st.wifi && len(st.saved) > 0)
	inRange := map[string]bool{}
	for _, ap := range st.aps {
		inRange[ap.Name()] = true
	}
	saved := make([]savedNet, len(st.saved))
	for i, prof := range st.saved {
		name := string(prof.SSID)
		detail := t.Get("settings-wifi-out-of-range")
		switch {
		case name == st.active:
			detail = t.Get("settings-wifi-connected")
		case inRange[name]:
			detail = t.Get("settings-wifi-in-range")
		}
		saved[i] = savedNet{prof, detail}
	}
	p.savedNets.SetItems(p.savedRows.Of(saved)...)
}

func (p *networkPanel) savedNetRow(n savedNet) widgets.KeptRow[savedNet] {
	t := locale.T()
	path := n.profile.Path
	auto := widget.NewSwitch(false)
	auto.OnChanged = func(on bool) {
		p.run(func(ctx context.Context) error { return p.ctl.setAutoconnect(ctx, path, on) })
	}
	forget := p.k.destructiveButton(t.Get("settings-wifi-forget"), func() {
		p.run(func(ctx context.Context) error { return p.ctl.remove(ctx, path) })
	})
	row := p.k.row("", "").withActions(forget).withControl(auto)
	return widgets.KeptRow[savedNet]{Root: row, Show: func(n savedNet) {
		row.SetTitle(n.profile.ID)
		row.SetDescription(n.detail)
		auto.SetAccessibleName(t.Get("settings-wifi-autojoin", i18n.Str("name", n.profile.ID)))
		showOn(auto, n.profile.Autoconnect)
	}}
}

func visibleNetworks(aps []network.AccessPoint) []network.AccessPoint {
	best := map[string]network.AccessPoint{}
	for _, ap := range aps {
		name := ap.Name()
		if name == "" {
			continue
		}
		if cur, ok := best[name]; !ok || ap.Strength > cur.Strength {
			best[name] = ap
		}
	}
	out := make([]network.AccessPoint, 0, len(best))
	for _, ap := range best {
		out = append(out, ap)
	}
	slices.SortFunc(out, func(a, b network.AccessPoint) int {
		return cmp.Or(cmp.Compare(b.Strength, a.Strength), cmp.Compare(a.Name(), b.Name()))
	})
	return out
}

// netRowShape is what the row of a network in range is built of.
type netRowShape struct {
	name                                         string
	secured, known, connected, asking, signingIn bool
}

// netRow is a network in range as its row shows it.
type netRow struct {
	netRowShape
	ap     network.AccessPoint
	detail string
}

func (r netRow) shape() netRowShape { return r.netRowShape }

// showNetworks lists the networks in range, the sign-in under the row of
// the one it is for, and after them the hidden network's form.
func (p *networkPanel) showNetworks() {
	visible := visibleNetworks(p.state.aps)
	rows := make([]netRow, len(visible))
	signIn := -1
	for i, ap := range visible {
		rows[i] = p.netRow(ap)
		if rows[i].signingIn {
			signIn = i + 1
		}
	}
	items := append(p.netRows.Of(rows), p.hidden.widget())
	switch {
	case signIn >= 0:
		items = slices.Insert(items, signIn, p.eap.row.widget())
	case p.eap.target != nil:
		items = append(items, p.eap.row.widget())
	}
	p.nets.SetItems(items...)
}

func (p *networkPanel) netRow(ap network.AccessPoint) netRow {
	t := locale.T()
	name := ap.Name()
	r := netRow{
		ap: ap, detail: ap.Security.String(),
		name: name, secured: ap.Security != network.SecurityNone, known: p.state.known[name],
		connected: name == p.state.active, asking: p.asking == name, signingIn: p.signingIn(name),
	}
	switch {
	case p.pending == name:
		r.detail = t.Get("settings-wifi-connecting")
	case r.connected:
		r.detail = t.Get("settings-wifi-connected")
	case r.known:
		r.detail = t.Get("settings-wifi-saved")
	}
	return r
}

func (p *networkPanel) networkRow(r netRow) widgets.KeptRow[netRow] {
	t := locale.T()
	ap := r.ap
	var controls []widget.Widget
	if r.secured {
		controls = append(controls, widget.NewThemeIcon(symbolic.Lock, p.k.px(appIconPx)))
	}
	if r.known {
		controls = append(controls, p.k.destructiveButton(t.Get("settings-wifi-forget"), func() {
			p.run(func(ctx context.Context) error { return p.ctl.forget(ctx, r.name) })
		}))
	}
	if r.connected {
		controls = append(controls, p.k.secondaryButton(t.Get("settings-wifi-disconnect"), func() {
			p.run(func(ctx context.Context) error { return p.ctl.disconnect(ctx) })
		}))
	}
	row := p.k.row(r.name, "")
	switch {
	case r.asking:
		row.AddDetail(p.passwordRow(func(password string) { p.connect(ap, password) }))
	case !r.connected && !r.signingIn:
		controls = append(controls, p.k.primaryButton(t.Get("settings-wifi-connect"), func() { p.join(ap, r.known) }))
	}
	row.withControls(controls...)
	signal := signalMedia{row: row}
	return widgets.KeptRow[netRow]{Root: row, Show: func(now netRow) {
		ap = now.ap
		row.SetDescription(now.detail)
		signal.show(ap.Strength)
	}}
}

// signingIn reports whether the enterprise sign-in is open for the
// network in range named name, its form under that network's row
// holding the Connect.
func (p *networkPanel) signingIn(name string) bool {
	return p.eap.target != nil && p.eap.target.listedAs(name)
}

func (p *networkPanel) join(ap network.AccessPoint, known bool) {
	switch {
	case ap.Security == network.SecurityEnterprise && !known:
		p.asking = ""
		p.eap.open(listedEAP{ap})
		p.show()
	case ap.Security.RequiresPassword() && !known:
		p.asking = ap.Name()
		p.show()
	default:
		p.connect(ap, "")
	}
}

func (p *networkPanel) connect(ap network.AccessPoint, password string) {
	p.asking, p.pending = "", ap.Name()
	p.show()
	p.run(func(ctx context.Context) error { return p.ctl.connect(ctx, ap, password) })
}

// joinEnterprise signs in to target with eap; the form closes once it
// joined and stays, saying why, when it did not.
func (p *networkPanel) joinEnterprise(target eapTarget, eap network.EAPSettings) {
	ctl := p.ctl
	if ctl == nil {
		return
	}
	p.pending = target.ssid()
	p.show()
	async(p.k, func() error {
		return doWithin(networkCallWait, func(ctx context.Context) error { return target.join(ctx, ctl, eap) })
	}, func(err error) {
		if p.closed {
			return
		}
		p.pending = ""
		if err == nil {
			p.eap.target = nil
		}
		p.fail(err)
		p.reload()
	})
}

func (p *networkPanel) passwordRow(submit func(string)) widget.Widget {
	t := locale.T()
	p.password = p.k.entry()
	p.password.SetEcho(widget.EchoPassword)
	p.password.SetPlaceholder(t.Get("settings-wifi-password"))
	p.password.SetAccessibleName(t.Get("settings-wifi-password"))
	entry := p.password
	p.password.OnActivate = func(text string) { submit(text) }
	connectButton := p.k.primaryButton(t.Get("settings-wifi-connect"), func() { submit(entry.Text()) })
	cancel := p.k.cancelButton(func() {
		p.asking = ""
		p.show()
	})
	line := gapBox(widget.Row)
	line.Append(p.password, true)
	line.AppendAligned(cancel, false, widget.AlignCenter)
	line.AppendAligned(connectButton, false, widget.AlignCenter)
	return line
}

func (p *networkPanel) hiddenForm() widget.Widget {
	t := locale.T()
	box := gapBox(widget.Column)
	form := gapBox(widget.Column)
	form.SetVisible(false)
	open := p.k.modeToggle(t.Get("settings-wifi-hidden"), t.Get("settings-wifi-hidden"), form.SetVisible)
	name := p.k.entry()
	name.SetPlaceholder(t.Get("settings-wifi-hidden-name"))
	name.SetAccessibleName(t.Get("settings-wifi-hidden-name"))
	labels := make([]string, len(hiddenSecurities))
	for i, s := range hiddenSecurities {
		labels[i] = s.String()
		if s == network.SecurityNone {
			labels[i] = t.Get("settings-wifi-security-none")
		}
	}
	security := widget.NewDropdown(widget.TextFace{Font: p.k.face, Px: p.k.textPx()}, labels, 0)
	security.SetAccessibleName(t.Get("settings-wifi-security"))
	password := p.k.entry()
	password.SetEcho(widget.EchoPassword)
	password.SetPlaceholder(t.Get("settings-wifi-password"))
	password.SetAccessibleName(t.Get("settings-wifi-password"))
	join := p.k.primaryButton(t.Get("settings-wifi-join"), func() {
		net, err := network.NewHiddenNetwork(name.Text(), hiddenSecurities[security.Selected()])
		if err != nil {
			p.fail(err)
			return
		}
		if net.Security() == network.SecurityEnterprise {
			p.eap.open(hiddenEAP{net})
			p.show()
			return
		}
		pass := password.Text()
		if net.Security().RequiresPassword() && pass == "" {
			p.fail(network.ErrPasswordNeeded)
			return
		}
		password.SetText("")
		p.pending = net.Name()
		p.run(func(ctx context.Context) error { return p.ctl.joinHidden(ctx, net, pass) })
	})
	form.Append(name, false)
	form.AppendAligned(security, false, widget.AlignStart)
	form.Append(password, false)
	form.AppendAligned(join, false, widget.AlignStart)
	box.AppendAligned(open.widget(), false, widget.AlignStart)
	box.Append(form, false)
	return box
}
