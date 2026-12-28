package app

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeTranslator stands in for the session's keymap translation.
type fakeTranslator struct {
	text map[uint32]string
	syms map[uint32]xkb.Keysym
}

// KeyUTF8 implements keyTranslator.
func (f *fakeTranslator) KeyUTF8(code uint32) string { return f.text[code] }

// KeySym implements keyTranslator.
func (f *fakeTranslator) KeySym(code uint32) xkb.Keysym { return f.syms[code] }

func TestRouteKey(t *testing.T) {
	newRouter := func() (*widget.Router, *widget.Entry) {
		face, err := render.LoadFont(goregular.TTF)
		if err != nil {
			t.Fatal(err)
		}
		e := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
		e.Arrange(render.Rect{X: 0, Y: 0, W: 200, H: 30})
		r := &widget.Router{Root: e}
		r.Press(evdev.BTNLeft, widget.Point{X: 5, Y: 5}, 0, widget.NoInputTime)
		r.Release(evdev.BTNLeft, widget.Point{X: 5, Y: 5}, widget.NoInputTime)
		return r, e
	}

	t.Run("printable keys reach the focused widget as text", func(t *testing.T) {
		r, e := newRouter()
		tr := &fakeTranslator{text: map[uint32]string{30: "x"}}
		routeKey(tr, r, keyPress{code: 30}, keyBindings{})
		if got := e.Text(); got != "x" {
			t.Errorf("text = %q, want x", got)
		}
	})

	t.Run("editing keysyms become actions", func(t *testing.T) {
		r, e := newRouter()
		tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{14: xkb.KeyBackSpace}}
		e.SetText("abc")
		routeKey(tr, r, keyPress{code: 14}, keyBindings{})
		if got := e.Text(); got != "ab" {
			t.Errorf("text = %q, want ab", got)
		}
	})

	t.Run("ctrl+a selects all instead of typing", func(t *testing.T) {
		r, e := newRouter()
		tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{30: xkb.Keysym('a')}}
		e.SetText("abc")
		routeKey(tr, r, keyPress{code: 30}, keyBindings{})
		routeKey(tr, r, keyPress{code: 30, mods: wlsessionCtrl()}, keyBindings{})
		start, end, active := e.Selection()
		if !active || start != 0 || end != 3 {
			t.Errorf("selection = %d..%d active=%v, want 0..3 true", start, end, active)
		}
	})

	t.Run("alt never produces text", func(t *testing.T) {
		r, e := newRouter()
		tr := &fakeTranslator{text: map[uint32]string{30: "x"}}
		routeKey(tr, r, keyPress{code: 30, mods: wlsessionAlt()}, keyBindings{})
		if got := e.Text(); got != "" {
			t.Errorf("alt+key typed %q", got)
		}
	})

	t.Run("the app hook sees every key", func(t *testing.T) {
		r, _ := newRouter()
		tr := &fakeTranslator{}
		seen := 0
		routeKey(tr, r, keyPress{code: 1}, keyBindings{extra: func(*widget.Router, uint32, wlsession.Mods) { seen++ }})
		if seen != 1 {
			t.Errorf("hook calls = %d, want 1", seen)
		}
	})

	t.Run("shift+editing keys extend through to the action", func(t *testing.T) {
		r, e := newRouter()
		tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{106: xkb.KeyRight}}
		e.SetText("hello")
		e.MoveHome()
		routeKey(tr, r, keyPress{code: 106, mods: wlsessionShift()}, keyBindings{})
		start, end, active := e.Selection()
		if !active || start != 0 || end != 1 {
			t.Errorf("selection = %d..%d active=%v, want 0..1 true", start, end, active)
		}
	})
}

// wlsessionShift, wlsessionCtrl, and wlsessionAlt build modifier masks
// without importing the session package's unexported state.
func wlsessionShift() wlsession.Mods { return wlsession.ModShift }

func wlsessionCtrl() wlsession.Mods { return wlsession.ModCtrl }

func wlsessionAlt() wlsession.Mods { return wlsession.ModAlt }

// Super+Tab is a chord, never traversal: the plain Tab trap (indent in
// a tab-absorbing widget, focus movement everywhere else) takes plain,
// ctrl, and shift Tab only, so a bound <Super>Tab accelerator fires
// and an unbound one moves no focus.
func TestSuperTabSkipsTheTabTrap(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	first := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	first.Arrange(render.Rect{X: 0, Y: 0, W: 200, H: 30})
	second := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	second.Arrange(render.Rect{X: 0, Y: 30, W: 200, H: 30})
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(first, false)
	root.Append(second, false)
	r := &widget.Router{Root: root}
	r.Press(evdev.BTNLeft, widget.Point{X: 5, Y: 5}, 0, widget.NoInputTime)
	r.Release(evdev.BTNLeft, widget.Point{X: 5, Y: 5}, widget.NoInputTime)

	tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{24: xkb.KeyTab}}
	routeKey(tr, r, keyPress{code: 24}, keyBindings{})
	if r.Focused() != second {
		t.Fatal("plain Tab did not move focus")
	}
	routeKey(tr, r, keyPress{code: 24, mods: wlsession.ModSuper}, keyBindings{})
	if r.Focused() != second {
		t.Error("Super+Tab moved focus; it must reach accelerators, not traversal")
	}

	app := accelApp()
	fired := false
	if err := app.accels.bind(second, "<Super>Tab", testAction(func() { fired = true })); err != nil {
		t.Fatal(err)
	}
	routeKey(tr, r, keyPress{code: 24, mods: wlsession.ModSuper}, keyBindings{accels: app.accels})
	if !fired {
		t.Error("the bound <Super>Tab accelerator did not fire")
	}
}

// stopsTrapper is a focusable widget with Tab stops of its own, as a
// message body's links are: Tab and Shift+Tab step through them and
// leave it past either end.
type stopsTrapper struct {
	*widget.Entry
	stops, at int
}

// TrapTab implements widget.TabTrapper.
func (s *stopsTrapper) TrapTab(dir widget.FocusDirection) bool {
	if s.at == 0 && dir == widget.FocusBackward {
		s.at = s.stops + 1
	}
	s.at += int(dir)
	if s.at < 1 || s.at > s.stops {
		s.at = 0
		return false
	}
	return true
}

func TestTabAndShiftTabAskTheFocusedTrapperInTheirDirection(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	entry := func() *widget.Entry {
		return widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	}
	const tab = 23
	shiftTab := keyPress{code: tab, mods: wlsession.ModShift}
	isoLeftTab := keyPress{code: tab + 1, mods: wlsession.ModShift}
	tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{tab: xkb.KeyTab, tab + 1: xkb.KeyISOLeftTab}}
	type step struct {
		key   keyPress
		focus string
		at    int
	}
	cases := []struct {
		name  string
		steps []step
	}{
		{"Tab steps forward through the stops and leaves past the last", []step{
			{keyPress{code: tab}, "trapper", 1},
			{keyPress{code: tab}, "trapper", 2},
			{keyPress{code: tab}, "after", 0},
		}},
		{"Shift+Tab steps backward through the stops and leaves from the first", []step{
			{shiftTab, "trapper", 2},
			{shiftTab, "trapper", 1},
			{shiftTab, "before", 0},
		}},
		{"ISO_Left_Tab, as xkb gives Shift+Tab, steps backward", []step{
			{isoLeftTab, "trapper", 2},
			{isoLeftTab, "trapper", 1},
			{isoLeftTab, "before", 0},
		}},
		{"Shift+Tab turns back at the stop Tab reached", []step{
			{keyPress{code: tab}, "trapper", 1},
			{keyPress{code: tab}, "trapper", 2},
			{shiftTab, "trapper", 1},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before, trapper, after := entry(), &stopsTrapper{Entry: entry(), stops: 2}, entry()
			root := widget.NewBox(widget.Column, 0, 0)
			root.Append(before, false).Append(trapper, false).Append(after, false)
			widget.ArrangeOwn(root, render.Rect{W: 200, H: 90})
			r := &widget.Router{Root: root}
			if err := r.SetFocus(trapper); err != nil {
				t.Fatal(err)
			}
			named := map[string]widget.Widget{"before": before, "trapper": trapper, "after": after}
			for i, s := range c.steps {
				routeKey(tr, r, s.key, keyBindings{})
				if r.Focused() != named[s.focus] || trapper.at != s.at {
					t.Fatalf("press %d: focus on %T at stop %d, want the %s at stop %d", i+1, r.Focused(), trapper.at, s.focus, s.at)
				}
			}
		})
	}
}

func TestShiftTabWithoutATrapperMovesTheFocusBack(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	first := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	second := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(first, false).Append(second, false)
	widget.ArrangeOwn(root, render.Rect{W: 200, H: 60})
	r := &widget.Router{Root: root}
	if err := r.SetFocus(second); err != nil {
		t.Fatal(err)
	}
	fired := false
	app := accelApp()
	if err := app.accels.bind(nil, "<Shift>Tab", testAction(func() { fired = true })); err != nil {
		t.Fatal(err)
	}
	tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{23: xkb.KeyISOLeftTab}}
	routeKey(tr, r, keyPress{code: 23, mods: wlsession.ModShift}, keyBindings{accels: app.accels})
	if r.Focused() != first {
		t.Errorf("Shift+Tab moved the focus to %T, want the first entry", r.Focused())
	}
	if fired {
		t.Error("Shift+Tab moved the focus and also fired a <Shift>Tab accelerator")
	}
}

func TestAKeyTakerReadsAheadOfTheWindow(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		key       keyPress
		sym       xkb.Keysym
		sent      string
		fired     bool
		observers int
	}{
		{"a chord the window binds is the program's", keyPress{code: 1, mods: wlsession.ModCtrl}, 'w', "\x17", false, 0},
		{"Tab is the program's", keyPress{code: 1}, xkb.KeyTab, "\t", false, 0},
		{"a chord it leaves is the window's", keyPress{code: 1, mods: wlsession.ModCtrl | wlsession.ModShift}, 'W', "", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent string
			term := widget.NewTerminalView(widget.TextFace{Font: face, Px: 13}, widget.TerminalConfig{
				Input: func(b []byte) { sent += string(b) },
			})
			term.Arrange(render.Rect{W: 200, H: 60})
			r := &widget.Router{Root: term}
			if err := r.SetFocus(term.FocusTarget()); err != nil {
				t.Fatal(err)
			}
			fired, observed := false, 0
			app := accelApp()
			for _, accel := range []string{"<Ctrl>w", "<Ctrl><Shift>w"} {
				if err := app.accels.bind(nil, accel, testAction(func() { fired = true })); err != nil {
					t.Fatal(err)
				}
			}
			tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{1: tc.sym}}
			routeKey(tr, r, tc.key, keyBindings{accels: app.accels, extra: func(*widget.Router, uint32, wlsession.Mods) { observed++ }})
			if sent != tc.sent || fired != tc.fired || observed != tc.observers || r.Focused() != term.FocusTarget() {
				t.Errorf("sent %q, accelerator %v, observers %d, focus on %T; want %q, %v, %d and the focus kept",
					sent, fired, observed, r.Focused(), tc.sent, tc.fired, tc.observers)
			}
		})
	}
}
