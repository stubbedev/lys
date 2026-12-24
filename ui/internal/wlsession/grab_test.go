package wlsession

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/xcursor"
)

func (h *recordingHandler) heard() int {
	return h.enters + h.motions + h.presses + h.releases + h.axes + h.leaves
}

type grabRig struct {
	s      *Session
	a, b   *wl.Surface
	ha, hb *recordingHandler
	held   recordingHandler
	over   *wl.Surface
}

func newGrabRig(t *testing.T) *grabRig {
	t.Helper()
	r := &grabRig{s: newRoutingSession(), a: &wl.Surface{}, b: &wl.Surface{}, ha: &recordingHandler{}, hb: &recordingHandler{}}
	r.s.SetSurfaceInput(r.a, r.ha)
	r.s.SetSurfaceInput(r.b, r.hb)
	r.s.HandlePointerEnter(wl.PointerEnterEvent{Surface: r.a, SurfaceX: 1, SurfaceY: 2})
	return r
}

func (r *grabRig) grab(t *testing.T) {
	t.Helper()
	err := r.s.GrabInput(xcursor.ShapeCrosshair, func(surf *wl.Surface) SurfacePointerHandler {
		r.over = surf
		return &r.held
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (r *grabRig) release(t *testing.T) {
	t.Helper()
	if err := r.s.ReleaseInput(); err != nil {
		t.Fatal(err)
	}
}

func TestAnInputGrabTakesEveryEventFromTheSurfaces(t *testing.T) {
	r := newGrabRig(t)
	r.grab(t)
	if r.held.enters != 1 || r.held.lastX != 1 || r.over != r.a {
		t.Errorf("the grab begins with %+v, want the pointer entering where it is", r.held)
	}
	before := r.ha.heard() + r.hb.heard()
	r.s.HandlePointerMotion(wl.PointerMotionEvent{SurfaceX: 3, SurfaceY: 4})
	r.s.HandlePointerButton(wl.PointerButtonEvent{Button: evdev.BTNLeft, State: 1})
	r.s.HandlePointerButton(wl.PointerButtonEvent{Button: evdev.BTNLeft, State: 0})
	r.s.HandlePointerLeave(wl.PointerLeaveEvent{Surface: r.a})
	r.s.HandlePointerEnter(wl.PointerEnterEvent{Surface: r.b, SurfaceX: 5, SurfaceY: 6})
	if got := r.ha.heard() + r.hb.heard(); got != before {
		t.Errorf("the surfaces heard %d events under a grab", got-before)
	}
	if r.held.motions != 1 || r.held.presses != 1 || r.held.releases != 1 || r.held.leaves != 1 || r.held.enters != 2 {
		t.Errorf("the grab heard %+v, want each event once more", r.held)
	}
	if r.over != r.b {
		t.Error("the grab is not told the surface the pointer entered")
	}
}

func TestAReleasedGrabTellsTheSurfacesWhereThePointerIs(t *testing.T) {
	r := newGrabRig(t)
	r.grab(t)
	r.s.HandlePointerMotion(wl.PointerMotionEvent{SurfaceX: 7, SurfaceY: 8})
	r.release(t)
	if r.ha.leaves != 0 || r.ha.enters != 2 || r.ha.lastX != 7 || r.ha.lastY != 8 {
		t.Errorf("the surface the pointer stayed on heard %+v, want it entered again at 7,8", r.ha)
	}

	r.grab(t)
	r.s.HandlePointerLeave(wl.PointerLeaveEvent{Surface: r.a})
	r.s.HandlePointerEnter(wl.PointerEnterEvent{Surface: r.b, SurfaceX: 5, SurfaceY: 6})
	r.release(t)
	if r.ha.leaves != 1 || r.hb.enters != 1 || r.hb.lastX != 5 {
		t.Errorf("left surface %+v, entered one %+v: want one leave and one enter at 5", r.ha, r.hb)
	}
	r.s.HandlePointerMotion(wl.PointerMotionEvent{SurfaceX: 9, SurfaceY: 9})
	if r.hb.motions != 1 {
		t.Error("the surface hears no motion after the grab")
	}
}

func TestAGrabEndsAPressUnderWay(t *testing.T) {
	r := newGrabRig(t)
	r.s.HandlePointerButton(wl.PointerButtonEvent{Button: evdev.BTNLeft, State: 1})
	r.grab(t)
	if r.ha.leaves != 1 {
		t.Errorf("the pressed surface heard %d leaves, want the one that ends its press", r.ha.leaves)
	}
	r.s.HandlePointerButton(wl.PointerButtonEvent{Button: evdev.BTNLeft, State: 0})
	if r.ha.releases != 0 {
		t.Error("the release reached the surface")
	}
}

func TestAGrabShowsItsCursorWhateverIsAskedFor(t *testing.T) {
	h := newCursorHarness(t, map[string]*themedCursor{
		xcursor.ShapeCrosshair: fakeCursor(0), xcursor.ShapeText: fakeCursor(0),
	})
	if err := h.s.GrabInput(xcursor.ShapeCrosshair, func(*wl.Surface) SurfacePointerHandler { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := h.s.SetCursor(xcursor.ShapeText); err != nil {
		t.Fatal(err)
	}
	if got := h.s.crs.shown; got != xcursor.ShapeCrosshair {
		t.Errorf("the grab shows %q, want its crosshair", got)
	}
	if err := h.s.ReleaseInput(); err != nil {
		t.Fatal(err)
	}
	if got := h.s.crs.shown; got != xcursor.ShapeText {
		t.Errorf("after the grab %q shows, want the shape asked for meanwhile", got)
	}
}
