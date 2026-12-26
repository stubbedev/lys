package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/popup"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	screenW, screenH = 1000, 800
	placeGap         = 4
)

// placedSurface is a popup's surface on a screen, its parent's origin the
// screen's. A placement asked for shows late passes after it, as one does
// a round trip to the compositor.
type placedSurface struct {
	fakePopSurface
	late             int
	queue            []func()
	placedW, placedH int
}

func (s *placedSurface) Size() (int, int) { return s.placedW, s.placedH }

func (s *placedSurface) Refit(anchor render.Rect, w, h int) bool {
	s.resizes = append(s.resizes, [2]int{w, h})
	s.anchor, s.w, s.h = anchor, w, h
	content := idealPlace(s.side, anchor, widget.Size{W: w - 2*s.Gutter(), H: h - 2*s.Gutter()})
	if n := len(s.holds); n > 0 && s.holds[n-1] == popup.HoldStart {
		content.X = s.x + s.Gutter()
	}
	s.queue = append(s.queue, func() {
		s.x, s.y, s.placedW, s.placedH = content.X-s.Gutter(), content.Y-s.Gutter(), w, h
	})
	if s.late == 0 {
		s.configure()
	}
	return true
}

func (s *placedSurface) configure() {
	for _, apply := range s.queue {
		apply()
	}
	s.queue = nil
}

// idealPlace is where a surface of size on side of anchor belongs: its
// middle on the anchor's, off it only by what the screen's edge forces.
func idealPlace(side Gravity, anchor render.Rect, size widget.Size) render.Rect {
	r := render.Rect{W: size.W, H: size.H}
	r.X = max(0, min(anchor.X+anchor.W/2-size.W/2, screenW-size.W))
	r.Y = max(0, min(anchor.Y+anchor.H/2-size.H/2, screenH-size.H))
	switch side {
	case GravityTop:
		r.Y = anchor.Y - placeGap - size.H
	case GravityLeft:
		r.X = anchor.X - placeGap - size.W
	case GravityRight:
		r.X = anchor.X + anchor.W + placeGap
	default:
		r.Y = anchor.Y + anchor.H + placeGap
	}
	return r
}

// yieldingContent gives way down to least across and to nothing down.
type yieldingContent struct {
	sizedContent
	least int
}

func (c *yieldingContent) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Column {
		return widget.Sizes{Nat: c.size.H}
	}
	return widget.Sizes{Min: c.least, Nat: max(c.least, c.size.W)}
}

type fixedAnchor struct{ at render.Rect }

func (a *fixedAnchor) Bounds() render.Rect { return a.at }

// placeRig is a popover beside an anchor on a screen, driven frame by
// frame.
type placeRig struct {
	t       *testing.T
	a       *Application
	op      *openPopover
	surf    *placedSurface
	content *yieldingContent
	card    *widget.Box
	anchor  *fixedAnchor
	clock   *anim.Clock
	now     time.Time
	cv      *render.Canvas
}

func newPlaceRig(t *testing.T, side Gravity, anchor render.Rect, motion widget.LayoutMotion, late int) *placeRig {
	t.Helper()
	r := &placeRig{t: t, now: time.Unix(1750000000, 0), anchor: &fixedAnchor{anchor}}
	r.clock = anim.NewClock(func() time.Time { return r.now })
	r.content = &yieldingContent{size: widget.Size{W: 200, H: 100}}
	r.card = widget.NewBox(widget.Column, 0, 0)
	r.card.SetLayoutMotion(motion)
	r.card.Append(r.content, true)
	op, _, painter, _ := newLoopPopover(widget.NewRevealer(r.card))
	r.op, painter.shown = op, true
	t.Cleanup(widget.Host(op.keyRoot.content, r.clock))
	rev, _ := op.keyRoot.content.(*widget.Revealer)
	rev.SetDuration(0)
	rev.SetRevealed(true)
	r.surf = &placedSurface{side: side}
	op.pop, op.anchor, op.at = r.surf, r.anchor, anchor
	op.host = &fakeHost{w: screenW, h: screenH}
	widget.SetLayoutPlacer(r.card, op.keyRoot)
	r.surf.Refit(anchor, 200+2*r.surf.Gutter(), 100+2*r.surf.Gutter())
	r.surf.resizes, r.surf.late = nil, late
	r.a = &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	r.a.popovers.openOrReplace(op.host, op.popover)
	stride := render.Stride(screenW)
	r.cv = render.New(make([]byte, stride*screenH), stride, screenW, screenH)
	r.next()
	r.next()
	return r
}

// frame runs one pass and paints it, and is where the card shows on the
// screen then.
func (r *placeRig) frame() render.Rect {
	r.t.Helper()
	if r.surf.late > 0 {
		defer r.surf.configure()
	}
	if err := r.a.drivePopovers(r.now); err != nil {
		r.t.Fatal(err)
	}
	g := r.surf.Gutter()
	r.op.keyRoot.Arrange(render.Rect{X: g, Y: g, W: r.surf.placedW - 2*g, H: r.surf.placedH - 2*g})
	widget.AttachAnimations(r.clock)
	widget.CollectDamage(r.op.keyRoot)
	r.op.keyRoot.Paint(r.cv)
	return widget.ShownRect(r.card).Shifted(r.surf.x, r.surf.y)
}

func (r *placeRig) next() render.Rect {
	r.now = r.now.Add(anim.FrameInterval)
	r.clock.Tick(r.now)
	return r.frame()
}

// A popover's card stands on its anchor's middle in every frame, off it
// only by what the screen's edge forces, its side facing the anchor kept
// where it is, while its content grows and shrinks and its anchor moves:
// on every side, with the card springing to its size or taking it at
// once, and however late the compositor places the surface.
func TestAPopoverStaysOnItsAnchorInEveryFrame(t *testing.T) {
	icon := func(x, y int) render.Rect { return render.Rect{X: x, Y: y, W: 30, H: 30} }
	type step struct {
		name   string
		size   widget.Size
		dx, dy int
	}
	steps := []step{
		{name: "wider", size: widget.Size{W: 340, H: 100}},
		{name: "narrower", size: widget.Size{W: 120, H: 100}},
		{name: "taller", size: widget.Size{W: 120, H: 260}},
		{name: "shorter", size: widget.Size{W: 120, H: 80}},
		{name: "wider and shorter", size: widget.Size{W: 300, H: 40}},
		{name: "the anchor aside", size: widget.Size{W: 300, H: 40}, dx: 40, dy: 40},
		{name: "narrower and the anchor back", size: widget.Size{W: 140, H: 90}, dx: -40, dy: -40},
	}
	for _, side := range []struct {
		name    string
		gravity Gravity
		anchors []render.Rect
	}{
		{"below", GravityBottom, []render.Rect{icon(485, 0), icon(20, 0), icon(910, 0)}},
		{"above", GravityTop, []render.Rect{icon(485, 770), icon(20, 770), icon(910, 770)}},
		{"right", GravityRight, []render.Rect{icon(0, 385), icon(0, 20), icon(0, 710)}},
		{"left", GravityLeft, []render.Rect{icon(970, 385), icon(970, 20), icon(970, 710)}},
	} {
		for _, anchor := range side.anchors {
			for _, motion := range []widget.LayoutMotion{widget.LayoutMotionNone, widget.LayoutMotionSmooth} {
				for _, late := range []int{0, 1} {
					t.Run(fmt.Sprintf("%s %d,%d motion %d late %d", side.name, anchor.X, anchor.Y, motion, late), func(t *testing.T) {
						r := newPlaceRig(t, side.gravity, anchor, motion, late)
						for _, s := range steps {
							before := r.anchor.at
							at := before
							if side.gravity == GravityBottom || side.gravity == GravityTop {
								at.X += s.dx
							} else {
								at.Y += s.dy
							}
							r.anchor.at, r.content.size = at, s.size
							r.content.InvalidateLayout()
							sprung := false
							check := func(frame int, shown render.Rect) {
								size := widget.Size{W: shown.W, H: shown.H}
								want := idealPlace(side.gravity, at, size)
								waiting := late > 0 && frame == 0 && shown == idealPlace(side.gravity, before, size)
								if shown != want && !waiting {
									t.Fatalf("%s, frame %d: the card shows at %v, want %v", s.name, frame, shown, want)
								}
								sprung = sprung || frame > 1 && size != s.size
							}
							check(0, r.frame())
							for i := 1; i < 90; i++ {
								check(i, r.next())
							}
							if shown := r.frame(); (widget.Size{W: shown.W, H: shown.H}) != s.size {
								t.Fatalf("%s: the card rests at %v, want %v", s.name, shown, s.size)
							}
							g := 2 * r.surf.Gutter()
							if got := (widget.Size{W: r.surf.w - g, H: r.surf.h - g}); got != s.size {
								t.Fatalf("%s: the surface rests at %v, want the content's %v", s.name, got, s.size)
							}
							if resized := s.dx == 0; resized && sprung != (motion != widget.LayoutMotionNone) {
								t.Errorf("%s: the card sprang to its size: %v", s.name, sprung)
							}
						}
					})
				}
			}
		}
	}
}

// Content wider than its ceiling, for a minimum that then goes, leaves no
// surface behind that is wider than what it settles at: the card and the
// surface are measured against the one ceiling.
func TestAPopoverComesBackWithinItsCeiling(t *testing.T) {
	for _, motion := range []widget.LayoutMotion{widget.LayoutMotionNone, widget.LayoutMotionSmooth} {
		r := newPlaceRig(t, GravityBottom, render.Rect{X: 485, W: 30, H: 30}, motion, 1)
		r.op.keyRoot.maxW = 198
		r.content.InvalidateLayout()
		settle := func(what string, want int) {
			t.Helper()
			var shown render.Rect
			for range 90 {
				shown = r.next()
			}
			if shown != idealPlace(GravityBottom, r.anchor.at, widget.Size{W: want, H: 100}) || r.surf.w != want+2*r.surf.Gutter() {
				t.Errorf("motion %d, %s: the card rests at %v in a surface %d wide, want it %d wide on its anchor", motion, what, shown, r.surf.w, want)
			}
		}
		settle("held to its ceiling", 198)
		r.content.least = 300
		r.content.InvalidateLayout()
		settle("with a minimum past it", 300)
		r.content.least = 0
		r.content.InvalidateLayout()
		r.next()
		if got := r.card.Bounds().W; got != 198 {
			t.Errorf("motion %d, without the minimum: the card makes for a width of %d in the surface still wide for the last, want its ceiling, 198", motion, got)
		}
		settle("without the minimum", 198)
	}
}

// An anchor out of sight - hidden, or scrolled off its window - and one of
// a popover not on screen yet leave the popover where it is.
func TestAPopoverStaysWhereItsAnchorLastWas(t *testing.T) {
	at := render.Rect{X: 485, W: 30, H: 30}
	for name, gone := range map[string]render.Rect{"hidden": {}, "scrolled away": {X: -200, W: 30, H: 30}, "below the window": {X: 485, Y: screenH, W: 30, H: 30}} {
		r := newPlaceRig(t, GravityBottom, at, widget.LayoutMotionNone, 0)
		r.anchor.at = gone
		r.content.size.W = 120
		r.content.InvalidateLayout()
		if shown, want := r.frame(), idealPlace(GravityBottom, at, widget.Size{W: 120, H: 100}); shown != want {
			t.Errorf("%s: the card shows at %v, want %v", name, shown, want)
		}
		if want := [][2]int{{124, 104}}; !slices.Equal(r.surf.resizes, want) {
			t.Errorf("%s: the surface was refitted %v, want %v", name, r.surf.resizes, want)
		}
	}
	r := newPlaceRig(t, GravityBottom, at, widget.LayoutMotionNone, 0)
	painter, _ := r.op.painter.(*fakePopPainter)
	painter.shown = false
	r.anchor.at.X += 50
	r.frame()
	if len(r.surf.resizes) != 0 {
		t.Errorf("before its first frame the surface was moved: %v", r.surf.resizes)
	}
}

// A still popover asks the compositor for nothing.
func TestAPopoverAtRestIsNotRefitted(t *testing.T) {
	r := newPlaceRig(t, GravityBottom, render.Rect{X: 485, W: 30, H: 30}, widget.LayoutMotionSmooth, 0)
	for range 5 {
		r.next()
	}
	if len(r.surf.resizes) != 0 {
		t.Errorf("at rest the surface was refitted %v", r.surf.resizes)
	}
}

// A corner drag leaves the popover where the drag put it: the release
// moves nothing. The next change of its size, or of its anchor's place,
// puts it back on its anchor.
func TestAPopoverReturnsToItsAnchorAfterADrag(t *testing.T) {
	for name, change := range map[string]func(r *placeRig){
		"narrower":         func(r *placeRig) { r.content.size.W -= 40 },
		"shorter":          func(r *placeRig) { r.content.size.H -= 40 },
		"the anchor moved": func(r *placeRig) { r.anchor.at.X += 12 },
	} {
		t.Run(name, func(t *testing.T) {
			r := newPlaceRig(t, GravityBottom, render.Rect{X: 485, W: 30, H: 30}, widget.LayoutMotionNone, 0)
			grip := newPopoverGrip(r.op, PopoverResize{
				Min: widget.Size{W: 50, H: 50}, Max: widget.Size{W: 900, H: 700},
				Resizing: func(s widget.Size) {
					r.content.size = s
					r.content.InvalidateLayout()
				},
			})
			r.op.keyRoot.grip = grip
			start := r.frame()
			from := widget.Point{X: 200, Y: 100}
			r.op.router.Move(from)
			r.op.router.Press(evdev.BTNLeft, from, 0, widget.NoInputTime)
			r.op.router.Move(widget.Point{X: 260, Y: 120})
			dragged := r.frame()
			if want := (render.Rect{X: start.X, Y: start.Y, W: 260, H: 120}); dragged != want {
				t.Fatalf("dragged by its right corner the card shows at %v, want %v, its left edge held", dragged, want)
			}
			r.op.router.Release(evdev.BTNLeft, widget.Point{X: 260, Y: 120}, widget.NoInputTime)
			for range 3 {
				if released := r.next(); released != dragged {
					t.Fatalf("the release moved the card from %v to %v", dragged, released)
				}
			}
			change(r)
			r.content.InvalidateLayout()
			if shown, want := r.frame(), idealPlace(GravityBottom, r.anchor.at, r.content.size); shown != want {
				t.Errorf("then the card shows at %v, want %v", shown, want)
			}
			if want := []popup.Hold{popup.HoldStart, popup.HoldNone}; !slices.Equal(r.surf.holds, want) {
				t.Errorf("the surface was held %v, want %v", r.surf.holds, want)
			}
		})
	}
}
