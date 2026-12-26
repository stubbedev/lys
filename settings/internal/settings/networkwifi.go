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

// signalIcon draws strength as the Wi-Fi fan, its dot and the arcs it
// reaches lit and the rest faint, so every strength keeps the glyph's
// shape and reads apart from the next; its percentage is its name.
func signalIcon(strength uint8) *widget.DrawingArea {
	lit := config.SignalIndex(strength, signalArcs+1)
	px := widget.Current().Px(appIconPx)
	fan := widget.NewDrawingArea(px, px)
	fan.SetAccessibleName(locale.T().Get("settings-wifi-signal", i18n.Int("percent", int64(strength))))
	fan.OnDraw = func(cv *render.Canvas, r render.Rect) {
		th := widget.Current()
		unit := float64(r.W) / 24
		cx, cy := float64(r.X)+float64(12*unit), float64(r.Y)+float64(20*unit)
		half := math.Asin(0.7)
		cv.Arc(cx, cy, unit/2, unit, 0, 2*math.Pi, th.Text)
		for arc := 1; arc <= signalArcs; arc++ {
			col := th.Border
			if arc <= lit {
				col = th.Text
			}
			cv.Arc(cx, cy, float64(5*arc)*unit, 2*unit, -math.Pi/2-half, 2*half, col)
		}
	}
	return fan
}

// showSaved lists the saved Wi-Fi networks, in range or not, each with
// whether it joins by itself and Forget.
func (p *networkPanel) showSaved() {
	p.saved.Clear()
	t := locale.T()
	st := p.state
	p.savedSec.SetVisible(st.wifi && len(st.saved) > 0)
	if len(st.saved) == 0 {
		return
	}
	inRange := map[string]bool{}
	for _, ap := range st.aps {
		inRange[ap.Name()] = true
	}
	list := widget.NewItemGroup()
	for _, prof := range st.saved {
		name := string(prof.SSID)
		detail := t.Get("settings-wifi-out-of-range")
		switch {
		case name == st.active:
			detail = t.Get("settings-wifi-connected")
		case inRange[name]:
			detail = t.Get("settings-wifi-in-range")
		}
		auto := widget.NewSwitch(prof.Autoconnect)
		auto.SetAccessibleName(t.Get("settings-wifi-autojoin", i18n.Str("name", prof.ID)))
		auto.OnChanged = func(on bool) {
			p.run(func(ctx context.Context) error { return p.ctl.setAutoconnect(ctx, prof.Path, on) })
		}
		forget := p.k.destructiveButton(t.Get("settings-wifi-forget"), func() {
			p.run(func(ctx context.Context) error { return p.ctl.remove(ctx, prof.Path) })
		})
		list.Append(p.k.row(prof.ID, detail).withActions(forget).withControl(auto))
	}
	p.saved.Append(p.k.note(t.Get("settings-wifi-autojoin-hint")), false)
	p.saved.Append(list, false)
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

func (p *networkPanel) networkRow(ap network.AccessPoint) widget.Widget {
	t := locale.T()
	name := ap.Name()
	connected := name == p.state.active
	known := p.state.known[name]
	detail := ap.Security.String()
	switch {
	case p.pending == name:
		detail = t.Get("settings-wifi-connecting")
	case connected:
		detail = t.Get("settings-wifi-connected")
	case known:
		detail = t.Get("settings-wifi-saved")
	}
	signal := signalIcon(ap.Strength)
	var controls []widget.Widget
	if ap.Security != network.SecurityNone {
		controls = append(controls, widget.NewThemeIcon(symbolic.Lock, p.k.px(appIconPx)))
	}
	if known {
		controls = append(controls, p.k.destructiveButton(t.Get("settings-wifi-forget"), func() {
			p.run(func(ctx context.Context) error { return p.ctl.forget(ctx, name) })
		}))
	}
	if connected {
		controls = append(controls, p.k.secondaryButton(t.Get("settings-wifi-disconnect"), func() {
			p.run(func(ctx context.Context) error { return p.ctl.disconnect(ctx) })
		}))
	}
	row := p.k.row(name, detail)
	row.SetMedia(signal, widget.MediaBare)
	if p.asking == name {
		row.withControls(controls...)
		row.AddDetail(p.passwordRow(func(password string) { p.connect(ap, password) }))
		return row
	}
	if !connected && !p.signingIn(name) {
		controls = append(controls, p.k.primaryButton(t.Get("settings-wifi-connect"), func() { p.join(ap, known) }))
	}
	return row.withControls(controls...)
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
