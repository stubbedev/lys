package bar

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/ui/widget"
)

// panelSwitch is one on/off control the dashboard's quick actions and
// the control center's tiles share: whether its device is there and on,
// as each refresh reads it, and the press that flips it.
type panelSwitch struct {
	labelID string
	// offIcon and onIcon are its glyph in each state.
	offIcon, onIcon string
	// radio is a transmitter's switch, which airplane mode holds.
	radio bool
	// can is whether a press acts at all.
	can func() bool
	// observe reads has and on from a refresh.
	observe func(r panelReadings)
	// write is the service write that turns it on or off, run off the
	// loop while the switch holds busy; failedID titles its failure.
	// toggle flips an in-memory switch in its place.
	write    func(on bool) func(context.Context) error
	failedID string
	toggle   func()

	has, on, busy, held bool
	// btn is the button that presses it, insensitive while it takes no
	// press.
	btn *widget.Button
}

// glyph is the switch's icon in its state.
func (s *panelSwitch) glyph() string { return dashboardGlyph(s.on, s.onIcon, s.offIcon) }

// menuItem is the switch as a context menu's check entry: named as its
// tile, checked while on, pressing it as its button does while that
// takes a press.
func (s *panelSwitch) menuItem() widget.MenuItem {
	return widget.MenuItem{Label: shelllocale.T(s.labelID), Kind: widget.ItemCheck, Checked: s.on, OnClick: s.btn.OnClick, Disabled: !widget.IsEnabled(s.btn)}
}

// refresh reads the switch from r, whether airplane mode holds it with
// the rest, and sets its button's sensitivity to match.
func (s *panelSwitch) refresh(r panelReadings) {
	s.observe(r)
	s.held = s.radio && r.radios.Airplane()
	s.btn.SetEnabled(s.sensitive())
}

// sensitive is whether the switch takes a press now: its device is
// there, no write of it runs, and airplane mode does not hold it.
func (s *panelSwitch) sensitive() bool {
	return s.has && !s.busy && !s.held
}

// press flips s: an in-memory switch at once, a service switch off the
// loop, its failure told in failed, the panel re-read after it.
func (p *livePanel) press(s *panelSwitch, failed *widget.Alert) {
	if !s.can() || !s.sensitive() {
		return
	}
	if s.write == nil {
		s.toggle()
		return
	}
	write := s.write(!s.on)
	s.busy = true
	s.btn.SetEnabled(false)
	serviceWrite(p.ctx, write, func(err error) {
		s.busy = false
		reportWrite(failed, p.name, shelllocale.T(s.failedID), err)
		p.refreshAll()
	})
}

func (p *livePanel) wifiSwitch() *panelSwitch {
	present := func() bool { return p.ctx.Networking != nil && p.ctx.Networking.Wifi != nil }
	s := &panelSwitch{labelID: "dropdown-dashboard-wifi", offIcon: symbolic.WifiOff, onIcon: symbolic.Wifi, radio: true, can: present, failedID: "dropdown-dashboard-wifi-failed"}
	s.write = func(on bool) func(context.Context) error {
		src := p.ctx.Networking.Wifi
		return func(c context.Context) error { return src.SetEnabled(c, on) }
	}
	s.observe = func(r panelReadings) {
		s.has = present()
		if r.networkOK {
			s.on = r.network.WifiEnabled
		}
	}
	return s
}

func (p *livePanel) bluetoothSwitch() *panelSwitch {
	s := &panelSwitch{labelID: "dropdown-dashboard-bluetooth", offIcon: symbolic.BluetoothOff, onIcon: symbolic.Bluetooth, radio: true, failedID: "dropdown-dashboard-bluetooth-failed"}
	s.can = func() bool { return p.ctx.Bluetooth != nil }
	s.write = func(on bool) func(context.Context) error {
		src := p.ctx.Bluetooth
		return func(c context.Context) error {
			if on {
				return src.Enable(c)
			}
			return src.Disable(c)
		}
	}
	s.observe = func(panelReadings) {
		if p.ctx.Bluetooth != nil {
			bs := p.ctx.Bluetooth.State()
			s.has, s.on = bs.Available, bs.Enabled
		}
	}
	return s
}

func (p *livePanel) airplaneSwitch() *panelSwitch {
	s := &panelSwitch{labelID: "dropdown-dashboard-airplane", offIcon: symbolic.Plane, onIcon: symbolic.Plane, failedID: "dropdown-dashboard-airplane-failed"}
	s.can = func() bool { return s.has }
	s.write = func(on bool) func(context.Context) error {
		src := p.radios
		return func(c context.Context) error { return src.SetAirplane(c, on) }
	}
	s.observe = func(r panelReadings) { s.has, s.on = r.radios.Available(), r.radios.Airplane() }
	return s
}

func (p *livePanel) dndSwitch() *panelSwitch {
	present := func() bool { return p.ctx.Notifications != nil }
	s := &panelSwitch{labelID: "dropdown-dashboard-dnd", offIcon: symbolic.Bell, onIcon: symbolic.BellOff, can: present}
	s.toggle = func() {
		n := p.ctx.Notifications
		n.SetDND(!n.DND())
	}
	s.observe = func(panelReadings) {
		s.has = present()
		if s.has {
			s.on = p.ctx.Notifications.DND()
		}
	}
	return s
}

func (p *livePanel) idleSwitch() *panelSwitch {
	s := &panelSwitch{labelID: "dropdown-dashboard-idle-inhibit", offIcon: symbolic.Eye, onIcon: symbolic.Eye, has: true}
	s.can = func() bool { return p.ctx.IdleInhibit != nil }
	s.toggle = func() { p.ctx.IdleInhibit.Toggle(p.ctx.IdleInhibit.Duration()) }
	s.observe = func(panelReadings) {
		if p.ctx.IdleInhibit != nil {
			s.on = p.ctx.IdleInhibit.Active()
		}
	}
	return s
}

func (p *livePanel) saverSwitch() *panelSwitch {
	s := &panelSwitch{labelID: "dropdown-dashboard-power-saver", offIcon: symbolic.Leaf, onIcon: symbolic.Leaf, failedID: "power-profiles-switch-failed"}
	s.can = func() bool { return p.ctx.PowerProfiles != nil }
	s.write = func(on bool) func(context.Context) error {
		target := powerprofiles.ProfileBalanced
		if on {
			target = powerprofiles.ProfilePowerSaver
		}
		src := p.ctx.PowerProfiles
		return func(c context.Context) error { return src.SetActive(c, target) }
	}
	s.observe = func(r panelReadings) {
		s.has = r.profiles.Available
		s.on = r.profiles.Available && r.profiles.Active == powerprofiles.ProfilePowerSaver
	}
	return s
}
