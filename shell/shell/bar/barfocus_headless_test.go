package bar

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// walkKeymap numbers the keys a bar walk uses as evdev does.
const walkKeymap = `xkb_keymap {
xkb_keycodes "walk" { minimum = 8; maximum = 255; <ESC> = 9; <RTRN> = 36; <SPCE> = 65; <LEFT> = 113; <RGHT> = 114; };
xkb_types "walk" { type "ONE_LEVEL" { modifiers = none; level_name[Level1] = "Any"; }; };
xkb_compat "walk" { };
xkb_symbols "walk" {
  key <ESC> { [ Escape ] };
  key <RTRN> { [ Return ] };
  key <SPCE> { [ space ] };
  key <LEFT> { [ Left ] };
  key <RGHT> { [ Right ] };
};
};
`

// `panel focus` on a real compositor: the bar takes the keyboard and
// rings its first module, Right, Right and Enter open the third
// module's dropdown with the keyboard inside it and the ring on its
// first control at once, the first Esc closes the dropdown back to the bar and the second
// gives the keyboard back.
func TestHeadlessPanelFocusWalksTheModules(t *testing.T) {
	swaytest.Start(t)
	clocks := config.BarLayout{Monitor: "*", Left: []config.BarItem{{Module: config.ModuleClock}, {Module: config.ModuleClock}, {Module: config.ModuleClock}}}
	h := openHeadlessBar(t, config.Defaults(), clocks)
	buttons := h.buttons(3)
	ringed := func(want int) func() error {
		return func() error {
			var at []int
			doOn(h.app, func() {
				for i, b := range buttons {
					if widget.FocusVisible(b) {
						at = append(at, i)
					}
				}
			})
			if want < 0 && len(at) == 0 || len(at) == 1 && at[0] == want {
				return nil
			}
			return fmt.Errorf("the ring is on modules %v, want %d", at, want)
		}
	}
	kb, err := vinput.Dial("", vinput.Options{Keyboard: true, FallbackKeymap: []byte(walkKeymap)})
	if err != nil {
		t.Fatal(err)
	}
	defer kb.Close()
	tap := func(code uint32) {
		t.Helper()
		for _, step := range []error{kb.Key(code, true), kb.Key(code, false), kb.Roundtrip()} {
			if step != nil {
				t.Fatal(step)
			}
		}
	}

	if err := answerOnLoop(h.app, "focus the bar", func() error { return h.set.walk("", h.output.Name) }); err != nil {
		t.Fatal(err)
	}
	untilNil(h.t, "the first module ringed", ringed(0))
	untilNil(h.t, "the bar holding the keyboard", func() error {
		var held bool
		doOn(h.app, func() { held = h.holdsKeyboard() })
		if !held {
			return errors.New("the compositor focuses another surface")
		}
		return nil
	})
	tap(evdev.KeyRight)
	untilNil(h.t, "Right on the second module", ringed(1))
	tap(evdev.KeyRight)
	untilNil(h.t, "Right again on the third", ringed(2))
	tap(evdev.KeyLeft)
	untilNil(h.t, "Left back on the second", ringed(1))
	tap(evdev.KeyRight)
	untilNil(h.t, "Right on the third once more", ringed(2))

	var inside widget.Widget
	focusedInside := make(chan bool, 4)
	doOn(h.app, func() {
		h.rt.ctx.Dropdowns.mu.Lock()
		build := h.rt.ctx.Dropdowns.builders[config.DropdownCalendar]
		h.rt.ctx.Dropdowns.mu.Unlock()
		inst, _ := h.rt.ctx.Dropdowns.instance(config.DropdownCalendar, build)
		inside = widget.FirstFocusable(inst.content)
		if inside != nil {
			inside.(interface{ SetOnFocusChanged(func(bool)) }).SetOnFocusChanged(func(on bool) { focusedInside <- on })
		}
	})
	if inside == nil {
		t.Fatal("the calendar has nothing the keyboard can focus")
	}
	tap(evdev.KeyEnter)
	untilNil(h.t, "Enter opening the third module's calendar", func() error {
		var name config.Dropdown
		var checked []bool
		doOn(h.app, func() {
			h.rt.ctx.Dropdowns.mu.Lock()
			name = h.rt.ctx.Dropdowns.opened[h.output.Name].name
			h.rt.ctx.Dropdowns.mu.Unlock()
			for _, b := range buttons {
				checked = append(checked, b.HasState(widget.StateChecked))
			}
		})
		if name != config.DropdownCalendar || checked[0] || checked[1] || !checked[2] {
			return fmt.Errorf("open %q, buttons checked %v", name, checked)
		}
		return nil
	})
	if !waittest.For(t, focusedInside, "the keyboard inside the opened calendar") {
		t.Fatal("the calendar's first control lost the focus it never had")
	}
	untilNil(h.t, "the ring on the calendar's first control before any Tab", func() error {
		var ringed bool
		doOn(h.app, func() { ringed = widget.FocusVisible(inside) })
		if !ringed {
			return errors.New("the focused control shows no ring")
		}
		return nil
	})

	tap(evdev.KeyEsc)
	untilNil(h.t, "the first Esc closing the calendar", func() error {
		var open bool
		doOn(h.app, func() {
			h.rt.ctx.Dropdowns.mu.Lock()
			pop := h.rt.ctx.Dropdowns.opened[h.output.Name].pop
			h.rt.ctx.Dropdowns.mu.Unlock()
			open = pop != nil && !pop.Closed()
		})
		if open {
			return errors.New("the calendar is still open")
		}
		return nil
	})
	if err := ringed(2)(); err != nil {
		t.Errorf("back on the bar: %v", err)
	}
	tap(evdev.KeyEsc)
	untilNil(h.t, "the second Esc giving the keyboard back", func() error {
		var walking bool
		var mode app.KeyboardMode
		doOn(h.app, func() { walking, mode = h.bar.layer.Walking(), h.bar.layer.KeyboardMode() })
		if walking || mode != app.KeyboardNone {
			return fmt.Errorf("walking %v in keyboard mode %v", walking, mode)
		}
		return ringed(-1)()
	})
}
