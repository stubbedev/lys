package seat

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/wire"
)

type tapEvents struct {
	names   map[*cw.WlSurface]string
	log     []string
	entered []uint32
}

func (p *tapEvents) Enter(_ *cw.WlPointer, serial uint32, s *cw.WlSurface, x, y wire.Fixed) error {
	p.entered = append(p.entered, serial)
	p.log = append(p.log, fmt.Sprintf("enter %s %v %v", p.names[s], x.Float(), y.Float()))
	return nil
}

func (p *tapEvents) Leave(_ *cw.WlPointer, _ uint32, s *cw.WlSurface) error {
	p.log = append(p.log, "leave "+p.names[s])
	return nil
}

func (p *tapEvents) Motion(_ *cw.WlPointer, _ uint32, x, y wire.Fixed) error {
	p.log = append(p.log, fmt.Sprintf("motion %v %v", x.Float(), y.Float()))
	return nil
}

func (p *tapEvents) Button(_ *cw.WlPointer, _, _, button uint32, state cw.WlPointerButtonState) error {
	p.log = append(p.log, fmt.Sprintf("button %#x %d", button, state))
	return nil
}

func (p *tapEvents) Axis(_ *cw.WlPointer, _ uint32, axis cw.WlPointerAxis, value wire.Fixed) error {
	p.log = append(p.log, fmt.Sprintf("axis %d %v", axis, value.Float()))
	return nil
}

func (p *tapEvents) Frame(*cw.WlPointer) error {
	p.log = append(p.log, "frame")
	return nil
}

func (p *tapEvents) AxisSource(*cw.WlPointer, cw.WlPointerAxisSource) error { return nil }

func (p *tapEvents) AxisStop(*cw.WlPointer, uint32, cw.WlPointerAxis) error { return nil }

func (p *tapEvents) AxisDiscrete(*cw.WlPointer, cw.WlPointerAxis, int32) error { return nil }

func (p *tapEvents) AxisValue120(_ *cw.WlPointer, axis cw.WlPointerAxis, v int32) error {
	p.log = append(p.log, fmt.Sprintf("value120 %d %d", axis, v))
	return nil
}

func (p *tapEvents) AxisRelativeDirection(*cw.WlPointer, cw.WlPointerAxis, cw.WlPointerAxisRelativeDirection) error {
	return nil
}

func (p *tapEvents) Warp(*cw.WlPointer, wire.Fixed, wire.Fixed) error { return nil }

type tapClient struct {
	*client
	events *tapEvents
	server []*surface.Surface
}

func (e *env) tapClient(names ...string) *tapClient {
	e.t.Helper()
	c := &tapClient{client: e.connect(), events: &tapEvents{names: map[*cw.WlSurface]string{}}}
	if _, err := c.seat.GetPointer(c.events); err != nil {
		e.t.Fatal(err)
	}
	for _, name := range names {
		c.events.names[c.surface()] = name
		e.on(func() { c.server = append(c.server, e.surf.list[len(e.surf.list)-1]) })
	}
	c.roundtrip()
	return c
}

func (c *tapClient) took() []string {
	c.t.Helper()
	c.roundtrip()
	log := c.events.log
	c.events.log = nil
	return log
}

func (e *env) tapPointer(target *surface.Surface, tap PointerTap) error {
	e.t.Helper()
	var err error
	e.on(func() { err = e.seat.TapPointer(time.Second, SurfacePoint{Surface: target, X: 16, Y: 8}, tap) })
	return err
}

func tapPlugged(t *testing.T) *env {
	t.Helper()
	e := setup(t)
	e.plug(sw.WlSeatCapabilityPointer)
	return e
}

func (e *env) endTap() {
	e.t.Helper()
	e.do(e.seat.EndPointerTap)
}

func TestATapReachesOnlyItsSurfaceAndLeavesItOnlyWhenEnded(t *testing.T) {
	e := tapPlugged(t)
	bar := e.tapClient("bar")
	x := e.tapClient("icon")
	e.do(func() error { return e.seat.SetPointerFocus(bar.server[0], 3, 4) }, e.seat.PointerFrame)
	bar.took()
	x.took()
	if err := e.tapPointer(x.server[0], TapButton{Code: evdev.BTNLeft}); err != nil {
		t.Fatal(err)
	}
	if want, got := []string{"enter icon 16 8", "frame", "button 0x110 1", "frame", "button 0x110 0", "frame"}, x.took(); !slices.Equal(got, want) {
		t.Errorf("the tapped client saw %v, want %v and no leave before the tap is ended", got, want)
	}
	e.endTap()
	if want, got := []string{"leave icon", "frame"}, x.took(); !slices.Equal(got, want) {
		t.Errorf("ending the tap sent %v, want %v", got, want)
	}
	if got := bar.took(); len(got) != 0 {
		t.Errorf("the client under the pointer saw %v, want nothing", got)
	}
	var focus *surface.Surface
	e.on(func() { focus = e.seat.PointerFocus() })
	if focus != bar.server[0] {
		t.Errorf("the pointer focus is %v after the tap, want the bar's surface", focus)
	}
}

func TestATapOnTheClientUnderThePointerHoldsItsInputAndReentersWithANewSerial(t *testing.T) {
	e := tapPlugged(t)
	x := e.tapClient("window", "icon")
	e.do(func() error { return e.seat.SetPointerFocus(x.server[0], 3, 4) }, e.seat.PointerFrame)
	x.took()
	if err := e.tapPointer(x.server[1], TapAxis{Axis: Axis{Orientation: sw.WlPointerAxisVerticalScroll, Source: sw.WlPointerAxisSourceWheel, Value: 15, Value120: 120}}); err != nil {
		t.Fatal(err)
	}
	if want, got := []string{"leave window", "frame", "enter icon 16 8", "frame", "value120 0 120", "axis 0 15", "frame"}, x.took(); !slices.Equal(got, want) {
		t.Errorf("the tap sent %v, want %v", got, want)
	}
	e.do(func() error { return e.seat.PointerMotion(2*time.Second, 5, 6) }, e.seat.PointerFrame)
	if got := x.took(); len(got) != 0 {
		t.Errorf("real motion during the tap reached the tapped client as %v, want it held", got)
	}
	if err := e.tapPointer(x.server[1], TapButton{Code: evdev.BTNLeft}); err == nil {
		t.Error("a second tap began while one was under way")
	}
	e.endTap()
	if want, got := []string{"leave icon", "frame", "enter window 5 6", "frame"}, x.took(); !slices.Equal(got, want) {
		t.Errorf("ending the tap sent %v, want %v", got, want)
	}
	serials := x.events.entered
	var focus *surface.Surface
	var tapSerial, backSerial bool
	e.on(func() {
		focus = e.seat.PointerFocus()
		c := x.server[0].Client()
		tapSerial = e.seat.PointerEntered(c, serials[len(serials)-2])
		backSerial = e.seat.PointerEntered(c, serials[len(serials)-1])
	})
	if focus != x.server[0] {
		t.Errorf("the pointer focus is %v after the tap, want the window it was on", focus)
	}
	if tapSerial || !backSerial {
		t.Errorf("set_cursor with the tap's enter serial allowed %v, with the re-entry's %v; want only the re-entry's", tapSerial, backSerial)
	}
}

func TestATapWhoseSurfaceIsDestroyedEndsWithoutALeaveForIt(t *testing.T) {
	e := tapPlugged(t)
	x := e.tapClient("window", "icon")
	e.do(func() error { return e.seat.SetPointerFocus(x.server[0], 3, 4) }, e.seat.PointerFrame)
	if err := e.tapPointer(x.server[1], TapButton{Code: evdev.BTNLeft}); err != nil {
		t.Fatal(err)
	}
	x.took()
	for s, name := range x.events.names {
		if name == "icon" {
			if err := s.Destroy(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if want, got := []string{"enter window 3 4", "frame"}, x.took(); !slices.Equal(got, want) {
		t.Errorf("destroying the tapped surface sent %v, want %v", got, want)
	}
	if err := e.tapPointer(x.server[0], TapButton{Code: evdev.BTNLeft}); err != nil {
		t.Errorf("a tap after the last one's surface went: %v", err)
	}
}

func TestATapIsRefusedWhileAButtonIsHeldOnItsClientOrItHasNoPointer(t *testing.T) {
	e := tapPlugged(t)
	x := e.tapClient("window", "icon")
	e.do(
		func() error { return e.seat.SetPointerFocus(x.server[0], 3, 4) }, e.seat.PointerFrame,
		func() error { return e.seat.PointerButton(time.Second, evdev.BTNLeft, true) }, e.seat.PointerFrame,
	)
	x.took()
	if err := e.tapPointer(x.server[1], TapButton{Code: evdev.BTNLeft}); err == nil {
		t.Error("a tap went through while a button was held on another surface of its client")
	}
	if got := x.took(); len(got) != 0 {
		t.Errorf("the refused tap sent %v", got)
	}
	bare := e.connect()
	bare.surface()
	var last *surface.Surface
	e.on(func() { last = e.surf.list[len(e.surf.list)-1] })
	if err := e.tapPointer(last, TapButton{Code: evdev.BTNLeft}); err == nil {
		t.Error("a tap on a client without a wl_pointer reported nothing")
	}
	var err error
	e.on(func() { err = e.seat.EndPointerTap() })
	if err == nil {
		t.Error("ending a tap that never began reported nothing")
	}
}
