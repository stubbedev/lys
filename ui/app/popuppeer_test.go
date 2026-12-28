package app_test

import (
	"cmp"
	"image"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
	"github.com/stubbedev/lys/lib/third_party/wayland/xdg"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	wmBaseCreatePositioner = 1
	positionerSetSize      = 1
	positionerAnchorRect   = 2
	positionerAnchor       = 3
	positionerGravity      = 4
	positionerAdjust       = 5
	positionerOffset       = 6
	positionerReactive     = 7
	popupReposition        = 2
	xdgSurfaceGeometry     = 3
	xdgDestroy             = 0
	seatGetPointer         = 0
	seatCapabilities       = 0
	seatPointer            = 1
	pointerEnter           = 0
	pointerLeave           = 1
	pointerMotion          = 2
	pointerButton          = 3
	pointerFrame           = 5
	popupDoneEvent         = 1
	fixedOne               = 256
)

type wirePositioner struct {
	size, offset image.Point
	rect         image.Rectangle
	anchor       uint32
	gravity      uint32
	adjust       uint32
	reactive     bool
}

// side is -1, 0 or 1 as the positioner's edge names the left, neither or
// the right side; anchors and gravities number their edges alike.
func side(edge uint32) int {
	switch edge {
	case xdg.PositionerAnchorLeft, xdg.PositionerAnchorTopLeft, xdg.PositionerAnchorBottomLeft:
		return -1
	case xdg.PositionerAnchorRight, xdg.PositionerAnchorTopRight, xdg.PositionerAnchorBottomRight:
		return 1
	}
	return 0
}

func level(edge uint32) int {
	switch edge {
	case xdg.PositionerAnchorTop, xdg.PositionerAnchorTopLeft, xdg.PositionerAnchorTopRight:
		return -1
	case xdg.PositionerAnchorBottom, xdg.PositionerAnchorBottomLeft, xdg.PositionerAnchorBottomRight:
		return 1
	}
	return 0
}

func along(start, extent, anchor, gravity, size, offset int) int {
	return start + (anchor+1)*extent/2 + (gravity-1)*size/2 + offset
}

// place is where the popup goes in a parent whose geometry stands at
// origin of a screen width wide, flipped across its anchor where it would
// leave the screen and may flip.
func (p wirePositioner) place(origin image.Point, width int) image.Rectangle {
	x := along(p.rect.Min.X, p.rect.Dx(), side(p.anchor), side(p.gravity), p.size.X, p.offset.X)
	y := along(p.rect.Min.Y, p.rect.Dy(), level(p.anchor), level(p.gravity), p.size.Y, p.offset.Y)
	if out := origin.X+x < 0 || origin.X+x+p.size.X > width; out && p.adjust&xdg.PositionerConstraintAdjustmentFlipX != 0 {
		x = along(p.rect.Min.X, p.rect.Dx(), -side(p.anchor), -side(p.gravity), p.size.X, -p.offset.X)
	}
	at := image.Pt(x, y)
	return image.Rectangle{Min: at, Max: at.Add(p.size)}
}

// wirePopup is a popup the client opened: its surface, and its window
// geometry in its surface and on the screen.
type wirePopup struct {
	id      uint32
	surface uint32
	// origin is its parent's corner on the screen.
	origin   image.Point
	reactive bool
	geometry image.Rectangle
	screen   image.Rectangle
	shown    bool
	gone     bool
}

// onScreen is r of the popup's surface on the screen.
func (p wirePopup) onScreen(r image.Rectangle) image.Rectangle {
	return r.Sub(p.geometry.Min).Add(p.screen.Min)
}

// popupScreenConfig is a screen width wide with a toplevel of size
// showing content, its corner at window, under an xdg_wm_base of version shell, 3 when
// zero.
type popupScreenConfig struct {
	width   int
	window  image.Point
	content widget.Widget
	size    widget.Size
	shell   uint32
}

// popupScreen is a fake compositor that places popups on the screen of its
// configuration and holds a pointer.
type popupScreen struct {
	popupScreenConfig
	f   *fakeCompositor
	a   *app.Application
	win *app.Window
	// wanted is since when the application wants every next frame, and
	// animated the longest it did since the last reset; the loop samples
	// them.
	wanted   time.Time
	animated time.Duration

	mu          sync.Mutex
	surfaces    map[uint32]uint32
	positioners map[uint32]*wirePositioner
	byXdg       map[uint32]*wirePopup
	order       []*wirePopup
	pointer     uint32
	root        uint32
	serial      uint32
	// frame is the callback the toplevel waits for and buffer the one it
	// shows, let go of as it attaches the next.
	frame, buffer uint32
}

func newPopupScreen(t *testing.T, cfg popupScreenConfig) *popupScreen {
	t.Helper()
	cfg.shell = cmp.Or(cfg.shell, 3)
	s := &popupScreen{
		popupScreenConfig: cfg, surfaces: map[uint32]uint32{},
		positioners: map[uint32]*wirePositioner{}, byXdg: map[uint32]*wirePopup{}, serial: 1000,
	}
	_, s.a = connectFakeWith(t, slices.Concat(coreGlobals, []fakeGlobal{{wlclient.WmBaseInterface, cfg.shell}, {"wl_seat", 5}}), func(f *fakeCompositor) {
		f.onRequest, f.onBind = s.request, func(iface string, id uint32) {
			if iface == "wl_seat" {
				f.send(id, seatCapabilities, seatPointer)
			}
		}
		s.f = f
	})
	win, err := s.a.NewWindow(app.WindowConfig{Title: "t", Width: uint32(cfg.size.W), Height: uint32(cfg.size.H), Root: cfg.content})
	if err != nil {
		t.Fatalf("NewWindow: %v", err)
	}
	s.win = win
	s.a.Every(time.Millisecond, s.sample)
	runUntilCleanup(t, s.a)
	s.f.awaitMapped(t, "the toplevel")
	s.until(t, "a pointer", func() bool { return s.pointer != 0 })
	return s
}

func (s *popupScreen) sample() {
	now := time.Now()
	if !s.a.WantsFrame() {
		s.wanted = time.Time{}
		return
	}
	if s.wanted.IsZero() {
		s.wanted = now
	}
	s.animated = max(s.animated, now.Sub(s.wanted))
}

func (s *popupScreen) request(iface string, obj, opcode uint32, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i32 := func(i int) int { return int(int32(word(body, i))) }
	switch {
	case iface == "wl_seat" && opcode == seatGetPointer:
		s.pointer = word(body, 0)
	case iface == wlclient.WmBaseInterface && opcode == wmBaseCreatePositioner:
		id := word(body, 0)
		s.f.objects[id], s.positioners[id] = "xdg_positioner", &wirePositioner{}
	case iface == "xdg_positioner":
		p := s.positioners[obj]
		switch opcode {
		case positionerSetSize:
			p.size = image.Pt(i32(0), i32(1))
		case positionerAnchorRect:
			p.rect = image.Rect(i32(0), i32(1), i32(0)+i32(2), i32(1)+i32(3))
		case positionerAnchor:
			p.anchor = word(body, 0)
		case positionerGravity:
			p.gravity = word(body, 0)
		case positionerAdjust:
			p.adjust = word(body, 0)
		case positionerOffset:
			p.offset = image.Pt(i32(0), i32(1))
		case positionerReactive:
			p.reactive = true
		}
	case iface == "xdg_popup" && opcode == popupReposition:
		for xdgSurface, p := range s.byXdg {
			if p.id == obj {
				s.configure(xdgSurface, p, *s.positioners[word(body, 0)])
			}
		}
	case iface == wlclient.WmBaseInterface && opcode == wmBaseGetXdgSurface:
		s.surfaces[word(body, 0)] = word(body, 1)
	case iface == "xdg_surface" && opcode == xdgSurfaceGetToplevel:
		s.toplevel(obj, word(body, 0))
	case iface == "xdg_surface" && opcode == xdgSurfaceGetPopup:
		s.popup(obj, word(body, 0), word(body, 1), *s.positioners[word(body, 2)])
	case iface == "xdg_surface" && opcode == xdgSurfaceGeometry:
		if p := s.byXdg[obj]; p != nil {
			p.geometry = image.Rect(i32(0), i32(1), i32(0)+i32(2), i32(1)+i32(3))
		}
	case iface == "wl_surface" && opcode == surfaceFrame && obj == s.root:
		s.frame = word(body, 0)
	case iface == "wl_surface" && opcode == surfaceCommit && obj == s.root && s.frame != 0:
		s.f.send(s.frame, callbackEventDone, 0)
		s.f.send(wlDisplayID, displayEventDeleteID, s.frame)
		s.frame = 0
	case iface == "wl_surface" && opcode == surfaceAttach && obj == s.root && word(body, 0) != 0:
		if s.buffer != 0 {
			s.f.send(s.buffer, bufferEventRelease)
		}
		s.buffer = word(body, 0)
	case iface == "wl_surface" && opcode == surfaceAttach && word(body, 0) != 0:
		for _, p := range s.order {
			p.shown = p.shown || p.surface == obj && !p.gone
		}
	case iface == "xdg_surface" && opcode == xdgDestroy:
		if p := s.byXdg[obj]; p != nil {
			p.gone = true
		}
	}
}

func (s *popupScreen) toplevel(xdgSurface, id uint32) {
	s.root = s.surfaces[xdgSurface]
	s.f.roles[s.root] = func() {
		s.f.send(id, configureEvent, uint32(s.size.W), uint32(s.size.H), 0)
		s.f.serial++
		s.f.send(xdgSurface, configureEvent, s.f.serial)
	}
}

func (s *popupScreen) popup(xdgSurface, id, parent uint32, at wirePositioner) {
	origin := s.window
	if p := s.byXdg[parent]; p != nil {
		origin = p.screen.Min
	}
	p := &wirePopup{id: id, surface: s.surfaces[xdgSurface], origin: origin}
	s.byXdg[xdgSurface], s.order = p, append(s.order, p)
	s.f.objects[id] = "xdg_popup"
	s.f.roles[p.surface] = func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.configure(xdgSurface, p, at)
	}
}

// configure places p by at.
func (s *popupScreen) configure(xdgSurface uint32, p *wirePopup, at wirePositioner) {
	placed := at.place(p.origin, s.width)
	p.screen, p.reactive = placed.Add(p.origin), at.reactive
	s.f.send(p.id, popupConfigureEvent, uint32(int32(placed.Min.X)), uint32(int32(placed.Min.Y)), uint32(placed.Dx()), uint32(placed.Dy()))
	s.f.serial++
	s.f.send(xdgSurface, configureEvent, s.f.serial)
}

// open is the popups standing, the outermost first.
func (s *popupScreen) open() []wirePopup {
	s.mu.Lock()
	defer s.mu.Unlock()
	var open []wirePopup
	for _, p := range s.order {
		if !p.gone {
			open = append(open, *p)
		}
	}
	return open
}

// shown reports whether n popups stand, each having drawn.
func (s *popupScreen) shown(n int) bool {
	open := s.open()
	return len(open) == n && !slices.ContainsFunc(open, func(p wirePopup) bool { return !p.shown })
}

// done ends the popups' grab, the compositor's way of closing them for a
// click elsewhere, innermost first.
func (s *popupScreen) done() {
	for _, p := range slices.Backward(s.open()) {
		s.f.send(p.id, popupDoneEvent)
	}
}

// until waits for cond, asked on the loop.
func (s *popupScreen) until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	waittest.Until(t, func() bool {
		got := make(chan bool, 1)
		s.a.Invoke(func() { got <- cond() })
		return <-got
	}, what)
}

// on runs fn on the loop.
func (s *popupScreen) on(fn func()) {
	done := make(chan struct{})
	s.a.Invoke(func() { fn(); close(done) })
	<-done
}

func (s *popupScreen) next() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serial++
	return s.serial
}

func (s *popupScreen) enter(surface uint32, at image.Point) {
	s.f.send(s.pointer, pointerEnter, s.next(), surface, uint32(at.X*fixedOne), uint32(at.Y*fixedOne))
	s.f.send(s.pointer, pointerFrame)
}

func (s *popupScreen) move(at image.Point) {
	s.f.send(s.pointer, pointerMotion, 0, uint32(at.X*fixedOne), uint32(at.Y*fixedOne))
	s.f.send(s.pointer, pointerFrame)
}

func (s *popupScreen) leave(surface uint32) {
	s.f.send(s.pointer, pointerLeave, s.next(), surface)
	s.f.send(s.pointer, pointerFrame)
}

func (s *popupScreen) click(button uint32) {
	for _, state := range []uint32{1, 0} {
		s.f.send(s.pointer, pointerButton, s.next(), 0, button, state)
		s.f.send(s.pointer, pointerFrame)
	}
}

// clickWindow clicks button over at in the window.
func (s *popupScreen) clickWindow(at image.Point, button uint32) {
	s.enter(s.root, at)
	s.click(button)
}
