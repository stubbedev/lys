package seat

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
)

type buttonEvents struct{ *pointerEvents }

func (p buttonEvents) Button(_ *cw.WlPointer, _, _, button uint32, state cw.WlPointerButtonState) error {
	p.log = append(p.log, fmt.Sprintf("button %#x %d", button, state))
	return nil
}

func (p buttonEvents) Leave(*cw.WlPointer, uint32, *cw.WlSurface) error {
	p.log = append(p.log, "leave")
	return nil
}

func (c *client) buttons() *pointerEvents {
	c.t.Helper()
	p := &pointerEvents{}
	if _, err := c.seat.GetPointer(buttonEvents{p}); err != nil {
		c.t.Fatal(err)
	}
	c.roundtrip()
	return p
}

func TestAPointerMadeWhileAButtonIsHeldSeesItReleased(t *testing.T) {
	e := setup(t)
	e.plug(sw.WlSeatCapabilityPointer)
	c := e.connect()
	first := c.buttons()
	c.surface()
	e.do(
		func() error { return e.seat.SetPointerFocus(e.surf.list[0], 1, 2) },
		e.seat.PointerFrame,
		func() error { return e.seat.PointerButton(time.Second, evdev.BTNLeft, true) },
		e.seat.PointerFrame,
	)
	late := c.buttons()
	e.do(func() error { return e.seat.PointerButton(2*time.Second, evdev.BTNLeft, false) }, e.seat.PointerFrame)
	c.roundtrip()

	if want := []string{"enter 1 2", "frame", "button 0x110 1", "frame", "button 0x110 0", "frame"}; !slices.Equal(first.log, want) {
		t.Errorf("the wl_pointer that saw the press saw %v, want %v", first.log, want)
	}
	if want := []string{"enter 1 2", "frame", "button 0x110 0", "frame"}; !slices.Equal(late.log, want) {
		t.Errorf("a wl_pointer made while a button is held saw %v, want %v: the button belongs to the seat, and every wl_pointer of the focused client is told when it is let go", late.log, want)
	}
}

func TestAReleaseReachesOnlyTheWindowThatSawThePress(t *testing.T) {
	const first, second = 0, 1
	focus := func(e *env, i int) func() error {
		return func() error { return e.seat.SetPointerFocus(e.surf.list[i], 1, 2) }
	}
	unfocus := func(e *env) func() error {
		return func() error { return e.seat.SetPointerFocus(nil, 0, 0) }
	}
	button := func(e *env, pressed bool) func() error {
		return func() error { return e.seat.PointerButton(time.Second, evdev.BTNLeft, pressed) }
	}
	for name, tc := range map[string]struct {
		steps func(*env) []func() error
		want  []string
	}{
		"the pointer never left": {
			func(e *env) []func() error {
				return []func() error{focus(e, first), button(e, true), button(e, false)}
			},
			[]string{"enter 1 2", "button 0x110 1", "button 0x110 0"},
		},
		"the focus was cleared and came back": {
			func(e *env) []func() error {
				return []func() error{focus(e, first), button(e, true), unfocus(e), focus(e, first), button(e, false)}
			},
			[]string{"enter 1 2", "button 0x110 1", "leave", "enter 1 2", "button 0x110 0"},
		},
		"the focus went through another window and came back": {
			func(e *env) []func() error {
				return []func() error{focus(e, first), button(e, true), focus(e, second), focus(e, first), button(e, false)}
			},
			[]string{"enter 1 2", "button 0x110 1", "leave", "enter 1 2", "leave", "enter 1 2", "button 0x110 0"},
		},
		"the focus was cleared and landed on another window": {
			func(e *env) []func() error {
				return []func() error{focus(e, first), button(e, true), unfocus(e), focus(e, second), button(e, false)}
			},
			[]string{"enter 1 2", "button 0x110 1", "leave", "enter 1 2"},
		},
		"the press had no window under it": {
			func(e *env) []func() error {
				return []func() error{button(e, true), focus(e, first), button(e, false)}
			},
			[]string{"enter 1 2"},
		},
		"the release went by before the focus came back": {
			func(e *env) []func() error {
				return []func() error{focus(e, first), button(e, true), unfocus(e), button(e, false), focus(e, first), button(e, false)}
			},
			[]string{"enter 1 2", "button 0x110 1", "leave", "enter 1 2"},
		},
		"the next click is whole": {
			func(e *env) []func() error {
				return []func() error{focus(e, first), button(e, true), focus(e, second), button(e, false), button(e, true), button(e, false)}
			},
			[]string{"enter 1 2", "button 0x110 1", "leave", "enter 1 2", "button 0x110 1", "button 0x110 0"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			e.plug(sw.WlSeatCapabilityPointer)
			c := e.connect()
			p := c.buttons()
			c.surface()
			c.surface()
			e.do(tc.steps(e)...)
			c.roundtrip()
			if !slices.Equal(p.log, tc.want) {
				t.Errorf("the client saw %q, want %q", p.log, tc.want)
			}
			e.on(func() {
				if e.seat.PointerGrabbed() {
					t.Error("the seat still counts the button as held")
				}
			})
		})
	}
}

func TestADestroyedWindowsPressIsForgotten(t *testing.T) {
	e := setup(t)
	e.plug(sw.WlSeatCapabilityPointer)
	c := e.connect()
	p := c.buttons()
	pressed := c.surface()
	c.surface()
	e.do(
		func() error { return e.seat.SetPointerFocus(e.surf.list[0], 1, 2) },
		func() error { return e.seat.PointerButton(time.Second, evdev.BTNLeft, true) },
	)
	if err := pressed.Destroy(); err != nil {
		t.Fatal(err)
	}
	c.roundtrip()
	e.do(
		func() error { return e.seat.SetPointerFocus(e.surf.list[1], 1, 2) },
		func() error { return e.seat.PointerButton(time.Second, evdev.BTNLeft, false) },
	)
	c.roundtrip()
	if want := []string{"enter 1 2", "button 0x110 1", "enter 1 2"}; !slices.Equal(p.log, want) {
		t.Errorf("the client saw %q, want %q", p.log, want)
	}
	e.on(func() {
		if n := len(e.seat.pointer.lost); n != 0 {
			t.Errorf("the seat keeps %d presses of windows that are gone", n)
		}
	})
}
