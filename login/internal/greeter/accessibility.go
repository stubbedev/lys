package greeter

import (
	"fmt"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// a11yFeature is one option: its label, whether the greeter
// can offer it, and how it is turned on or off.
type a11yFeature struct {
	label   string
	offered func(a11yDeps) bool
	enact   func(s *screen, on bool)
}

var a11yFeatures = [greeterstate.A11yOptions]a11yFeature{
	greeterstate.ScreenReader: {
		label:   "greeter-screen-reader",
		offered: func(d a11yDeps) bool { return d.readerFound },
		enact:   (*screen).screenReader,
	},
	greeterstate.LargeText: {
		label:   "greeter-large-text",
		offered: always,
		enact:   func(s *screen, on bool) { s.d.a11y.textScale(largeTextScale(on)) },
	},
	greeterstate.HighContrast: {
		label:   "greeter-high-contrast",
		offered: always,
		enact:   func(s *screen, on bool) { s.d.a11y.highContrast(on) },
	},
	greeterstate.StickyKeys: {
		label:   "greeter-sticky-keys",
		offered: wmDispatches,
		enact:   dispatching(stickyKeysAction),
	},
	greeterstate.SlowKeys: {
		label:   "greeter-slow-keys",
		offered: wmDispatches,
		enact:   dispatching(slowKeysAction),
	},
}

func always(a11yDeps) bool { return true }

func wmDispatches(d a11yDeps) bool { return d.dispatch != nil }

// dispatching enacts an option through the lys-wm action it names.
func dispatching(action func(on bool) string) func(s *screen, on bool) {
	return func(s *screen, on bool) { s.d.a11y.dispatch(action(on)) }
}

func largeTextScale(large bool) float64 {
	if large {
		return LargeTextScale
	}
	return 1
}

func stickyKeysAction(on bool) string { return "stickykeys " + onOff(on) }

func slowKeysAction(on bool) string {
	if on {
		return fmt.Sprintf("slowkeys %d", greeterstate.SlowKeysDelay.Milliseconds())
	}
	return "slowkeys 0"
}

const LargeTextScale = 1.5

type a11yDeps struct {
	readerFound  bool
	startReader  func() (stop func())
	textScale    func(scale float64)
	highContrast func(on bool)
	dispatch     func(action string)
	popover      func(from *widget.Button, content, focus widget.Widget, onClosed func()) (close func())
}

type a11yMenu struct {
	button    *widget.Button
	rows      [greeterstate.A11yOptions]*widget.SwitchRow
	content   *widget.Box
	close     func()
	stopRead  func()
	state     greeterstate.Accessibility
	applying  bool
	available [greeterstate.A11yOptions]bool
	saveSeq   uint64
	saveMu    sync.Mutex
	savedSeq  uint64
}

func (s *screen) a11yButton(font render.Font) *widget.Box {
	th := widget.Current()
	m := &s.a11y
	for o, f := range a11yFeatures {
		m.available[o] = f.offered(s.d.a11y)
	}
	m.button = widget.NewButton(widget.NewThemeIcon(accessibilityIcon, lockview.PowerIconPx), 0, 0)
	m.button.AddClass("lock-a11y-button", css.Ghost, css.Icon, css.Large)
	m.button.SetAccessibleName(t("greeter-accessibility"))
	m.button.SetCursorName(xcursor.ShapePointer)
	m.button.OnClick = s.toggleA11yMenu
	px := widgets.TextPx(styling.Body, 1)
	m.content = widget.NewBox(widget.Column, th.Spacing/2, 0)
	m.content.AddClass("lock-a11y-menu")
	for o := range greeterstate.A11yOptions {
		row := widget.NewSwitchRow(widget.TextFace{Font: font, Px: px}, t(a11yFeatures[o].label), "", func(on bool) { s.setA11y(o, on) })
		row.SetAccessibleName(t(a11yFeatures[o].label))
		row.Switch().SetAccessibleName(t(a11yFeatures[o].label))
		row.SetVisible(m.available[o])
		m.rows[o] = row
		m.content.Append(row, false)
	}
	name := widget.NewLabel(widget.TextFace{Font: font, Px: widgets.TextPx(styling.Caption, 1)}, t("greeter-accessibility"), 0)
	name.AddClass("lock-power-name")
	name.SetAlignment(render.AlignCenter)
	col := widget.NewBox(widget.Column, th.Spacing/2, 0)
	col.AppendAligned(m.button, false, widget.AlignCenter).Append(name, false)
	return col
}

func (s *screen) toggleA11yMenu() {
	m := &s.a11y
	if m.close != nil {
		m.close()
		return
	}
	var first widget.Widget
	for o := range greeterstate.A11yOptions {
		if m.available[o] {
			first = m.rows[o].Switch()
			break
		}
	}
	m.close = s.d.a11y.popover(m.button, m.content, first, func() { m.close = nil })
}

func (s *screen) applyA11y(a greeterstate.Accessibility) {
	m := &s.a11y
	m.applying = true
	for o := range greeterstate.A11yOptions {
		if a[o] && m.available[o] {
			m.rows[o].Set(true)
		}
	}
	m.applying = false
	for o := range greeterstate.A11yOptions {
		if m.state[o] {
			s.enactA11y(o, true)
		}
	}
}

func (s *screen) setA11y(o greeterstate.A11yOption, on bool) {
	m := &s.a11y
	if m.state[o] == on {
		return
	}
	m.state[o] = on
	log.Printf("greeter: accessibility: %s %s", o, onOff(on))
	if m.applying {
		return
	}
	s.enactA11y(o, on)
	state := m.state
	m.saveSeq++
	seq := m.saveSeq
	s.saving.Go(func() {
		m.saveMu.Lock()
		defer m.saveMu.Unlock()
		if seq < m.savedSeq {
			return
		}
		m.savedSeq = seq
		if err := s.d.saveLast(greeterstate.AccessibilityPath(s.init.StatePath), state.String()); err != nil {
			log.Printf("greeter: remember the accessibility settings: %v", err)
		}
	})
}

func (s *screen) enactA11y(o greeterstate.A11yOption, on bool) { a11yFeatures[o].enact(s, on) }

func (s *screen) screenReader(on bool) {
	m := &s.a11y
	if !on {
		if m.stopRead != nil {
			m.stopRead()
			m.stopRead = nil
		}
		return
	}
	if m.stopRead == nil {
		m.stopRead = s.d.a11y.startReader()
	}
}

func (s *screen) toggleScreenReader() {
	if !s.a11y.available[greeterstate.ScreenReader] {
		return
	}
	s.a11y.rows[greeterstate.ScreenReader].Set(!s.a11y.state[greeterstate.ScreenReader])
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

const chordMods = app.ModShift | app.ModCtrl | app.ModAlt | app.ModSuper

func (s *screen) captureKey(a app.Accel) bool {
	if a.Sym != xkb.Keys || a.Mods&chordMods != app.ModSuper|app.ModAlt {
		return false
	}
	s.toggleScreenReader()
	return true
}
