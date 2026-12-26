package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

var repaintView = render.Rect{W: 400, H: 300}

// containers are the kit's containers that keep their arrangement, each
// around one child.
var containers = []struct {
	name string
	of   func(t *testing.T, child Widget) Widget
}{
	{"box", func(_ *testing.T, w Widget) Widget { return NewBox(Column, 0, 0).Append(w, false) }},
	{"clamp", func(_ *testing.T, w Widget) Widget { return NewClamp(300, w) }},
	{"button", func(_ *testing.T, w Widget) Widget { return NewButton(w, 4, 4) }},
	{"center box", func(_ *testing.T, w Widget) Widget { return NewCenterBox(nil, w, nil) }},
	{"stack", func(_ *testing.T, w Widget) Widget { return NewStack().Add("page", w) }},
	{"overlay", func(_ *testing.T, w Widget) Widget { return NewOverlay().Append(w) }},
	{"scroll", func(_ *testing.T, w Widget) Widget { return NewScroll(w) }},
	{"crossfade", func(_ *testing.T, w Widget) Widget { return NewCrossfade(w) }},
	{"fader", func(_ *testing.T, w Widget) Widget { return NewFader(w) }},
	{"fixed", func(_ *testing.T, w Widget) Widget { return NewFixed().Put(w, 5, 5) }},
	{"flow box", func(_ *testing.T, w Widget) Widget { f := NewFlowBox(0, 0); f.Append(w); return f }},
	{"grid", func(_ *testing.T, w Widget) Widget { return NewGrid(0, 0).Attach(w, 0, 0, 1, 1) }},
	{"list box", func(_ *testing.T, w Widget) Widget { l := NewListBox(); l.Append(w); return l }},
	{"paned", func(_ *testing.T, w Widget) Widget { return NewPaned(Row, w, NewSpacer(10, 10)) }},
	{"pile", func(_ *testing.T, w Widget) Widget { p := NewPile(); p.Append(w); return p }},
	{"elevation", func(_ *testing.T, w Widget) Widget { return NewElevation(w) }},
	{"swipe dismiss", func(_ *testing.T, w Widget) Widget { return NewSwipeDismiss(w) }},
	{"morph", func(_ *testing.T, w Widget) Widget { return NewMorph(w) }},
	{"aspect frame", func(_ *testing.T, w Widget) Widget { return NewAspectFrame(w, 1) }},
	{"tab view", func(_ *testing.T, w Widget) Widget { v := NewTabView(); v.Append(w, "page"); return v }},
	{"revealer", func(_ *testing.T, w Widget) Widget { r := NewRevealer(w); r.SetRevealed(true); return r }},
	{"expander", func(t *testing.T, w Widget) Widget {
		e := NewExpander(goldenFace(t), "more", w)
		e.SetOpen(true)
		return e
	}},
	{"notebook", func(t *testing.T, w Widget) Widget {
		n := NewNotebook(goldenFace(t))
		n.AppendTab("tab", w)
		return n
	}},
	{"carousel", func(t *testing.T, w Widget) Widget {
		c := NewCarousel(TextFace{Font: goldenFace(t), Px: 14})
		c.Append(w)
		return c
	}},
	{"item", func(t *testing.T, w Widget) Widget {
		it := NewItem(goldenFace(t), "title", "text")
		it.AddAction(w)
		return it
	}},
}

func layOut(root Widget) {
	SizeWithin(root, Size{W: repaintView.W, H: repaintView.H})
	ArrangeOwn(root, repaintView)
}

// settled hosts root on c and runs frames until nothing in it moves.
func settled(t *testing.T, c *animClock, root Widget) {
	t.Helper()
	c.host(t, root)
	for range 4 {
		layOut(root)
		AttachAnimations(c.clock)
		CollectDamage(root)
		c.clock.Tick(c.cur)
	}
	for c.step() {
		layOut(root)
		CollectDamage(root)
	}
}

func arrangedBy(root Widget, act func()) int {
	before := ArrangeCount(root)
	act()
	layOut(root)
	return ArrangeCount(root) - before
}

func TestARepaintUnderAContainerArrangesNothing(t *testing.T) {
	for _, tc := range containers {
		t.Run(tc.name, func(t *testing.T) {
			leaf := newStub(40, 20)
			root := NewBox(Column, 0, 0).Append(tc.of(t, leaf), true)
			settled(t, pinAnimClock(t).still(), root)
			for name, repaint := range map[string]func(){
				"Invalidate":     leaf.Invalidate,
				"InvalidateRect": func() { leaf.InvalidateRect(leaf.Bounds()) },
			} {
				if n := arrangedBy(root, repaint); n != 0 {
					t.Errorf("%s arranged %d widgets, want none", name, n)
				}
				if rects, _ := CollectDamage(root); !render.UnionAll(rects).Contains(leaf.bounds.X, leaf.bounds.Y) {
					t.Errorf("%s owes %v, want the leaf's %v", name, rects, leaf.bounds)
				}
			}
		})
	}
}

func TestALayoutChangeUnderAContainerStillArranges(t *testing.T) {
	for _, tc := range containers {
		t.Run(tc.name, func(t *testing.T) {
			leaf := newStub(40, 20)
			child := tc.of(t, leaf)
			root := NewBox(Column, 0, 0).Append(child, true)
			settled(t, pinAnimClock(t).still(), root)
			for name, change := range map[string]func(){
				"InvalidateLayout": leaf.InvalidateLayout,
				"Rearrange":        func() { Rearrange(leaf) },
			} {
				before := leaf.arranges
				if arrangedBy(root, change); leaf.arranges == before {
					t.Errorf("%s left the widget unarranged", name)
				}
				CollectDamage(root)
			}
		})
	}
}

// deepUnder stands leaf under every container in turn, one in the
// other, each given room for it.
func deepUnder(t *testing.T, leaf Widget) Widget {
	t.Helper()
	w := leaf
	for _, tc := range containers {
		w = tc.of(t, w)
		if roomy, ok := w.(interface{ SetSizeRequest(w, h int) }); ok {
			roomy.SetSizeRequest(40, 40)
		}
	}
	return NewBox(Column, 0, 0).Append(w, true)
}

func TestAnAnimatedWidgetArrangesNothingAtAnyDepth(t *testing.T) {
	const fade = `.fades { background-color: #000000; transition: background-color 200ms linear; } .fades:hover { background-color: #ffffff; }`
	for name, animated := range map[string]func(t *testing.T) (w Widget, start func(root Widget)){
		"caret": func(t *testing.T) (Widget, func(Widget)) {
			e := NewEntry(TextFace{Font: goldenFace(t), Px: 14}, 0)
			return e, func(root Widget) {
				if err := (&Router{Root: root}).SetFocus(e); err != nil {
					t.Fatal(err)
				}
			}
		},
		"spinner": func(*testing.T) (Widget, func(Widget)) {
			s := NewSpinner(16)
			return s, func(Widget) { s.SetSpinning(true) }
		},
		"hover fade": func(*testing.T) (Widget, func(Widget)) {
			b := NewButton(NewSpacer(20, 20), 0, 0)
			b.AddClass("fades")
			return b, func(Widget) { b.SetHovered(true) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			loadCSS(t, fade)
			c := pinAnimClock(t)
			w, start := animated(t)
			root := deepUnder(t, w)
			settled(t, c, root)
			start(root)
			layOut(root)
			AttachAnimations(c.clock)
			CollectDamage(root)
			layOut(root)
			before, painted := ArrangeCount(root), 0
			for range 10 {
				if !c.step() {
					break
				}
				layOut(root)
				if _, any := CollectDamage(root); any {
					painted++
				}
			}
			if painted < 3 {
				t.Fatalf("%d frames repainted, want the animation to run", painted)
			}
			if n := ArrangeCount(root) - before; n != 0 {
				t.Errorf("%d frames arranged %d widgets, want none", painted, n)
			}
		})
	}
}

func TestAllocBudgetDeepRepaint(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	leaf := newStub(40, 20)
	root := deepUnder(t, leaf)
	settled(t, pinAnimClock(t).still(), root)
	var damage DamageCollector
	frame := func() {
		leaf.Invalidate()
		leaf.InvalidateRect(leaf.bounds)
		layOut(root)
		damage.Collect(root)
	}
	frame()
	if allocs := testbuild.AllocsPerRun(50, frame); allocs > 0 {
		t.Errorf("a repaint allocates %v allocs/op, want none", allocs)
	}
}

// Each change moves a widget by state its container's Arrange alone
// reads, so nothing but the mark it owes has the next frame place it.
func TestAChangeOnlyArrangeReadsPlacesAnew(t *testing.T) {
	face := goldenFace(t)
	for name, build := range map[string]func() (root, moves Widget, change func()){
		"carousel swipe": func() (Widget, Widget, func()) {
			c := NewCarousel(TextFace{Font: face, Px: 14})
			second := newStub(40, 20)
			c.Append(newStub(40, 20))
			c.Append(second)
			return c, second, func() { c.Gesture(Gesture{Phase: GestureUpdate, DX: -40}) }
		},
		"split position": func() (Widget, Widget, func()) {
			end := newStub(40, 20)
			p := NewPaned(Row, newStub(40, 20), end)
			return p, end, func() { p.SetPosition(200) }
		},
		"grid alignment": func() (Widget, Widget, func()) {
			w := newStub(40, 20)
			w.SetHExpand(true)
			g := NewGrid(0, 0).Attach(w, 0, 0, 1, 1)
			return g, w, func() { g.SetAlign(w, AlignEnd, AlignEnd) }
		},
		"notebook tab": func() (Widget, Widget, func()) {
			n := NewNotebook(face)
			second := newStub(40, 20)
			n.AppendTab("one", newStub(40, 20))
			n.AppendTab("two", second)
			return n, second, func() { n.selectIndex(1) }
		},
		"plate inset": func() (Widget, Widget, func()) {
			w := newStub(40, 20)
			m := NewMorph(w)
			return m, w, func() { m.SetPlate(8, nil) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, moves, change := build()
			root := NewBox(Column, 0, 0).Append(w, true)
			settled(t, pinAnimClock(t).still(), root)
			was := nodeOf(moves).bounds
			change()
			layOut(root)
			if at := nodeOf(moves).bounds; at == was {
				t.Errorf("the next frame left it at %v", at)
			}
		})
	}
}

func TestTheActiveSegmentsDropFollowsUnderASettledBox(t *testing.T) {
	s := NewSegmentIndicator(3)
	drop := s.EnableDrop()
	s.SetActive(0)
	root := NewBox(Column, 0, 0).Append(s, false)
	settled(t, pinAnimClock(t).still(), root)
	was := drop.bounds
	s.SetActive(2)
	settled(t, pinAnimClock(t).still(), root)
	if drop.bounds.X <= was.X {
		t.Errorf("the drop stands at %v, where the first segment had it at %v", drop.bounds, was)
	}
}

func TestADeviceScaleReachesIconsOnHiddenPages(t *testing.T) {
	shown, hidden := newStub(10, 10), newStub(10, 10)
	stack := NewStack().Add("shown", shown).Add("hidden", hidden)
	root := NewBox(Column, 0, 0).Append(stack, true)
	SetDeviceScale(root, render.DeviceScale{Num: 1, Denom: 1})
	settled(t, pinAnimClock(t).still(), root)
	counts := [2]int{shown.arranges, hidden.arranges}
	layOut(root)
	if got := [2]int{shown.arranges, hidden.arranges}; got != counts {
		t.Fatalf("a settled tree arranged its pages %v times, want %v", got, counts)
	}
	SetDeviceScale(root, render.DeviceScale{Num: 2, Denom: 1})
	layOut(root)
	if shown.arranges == counts[0] || hidden.arranges == counts[1] {
		t.Errorf("a new device scale left a page unarranged: %d then %d shown, %d then %d hidden", counts[0], shown.arranges, counts[1], hidden.arranges)
	}
}

func TestDamageReachesTheWindowThroughAWidgetHidingItsChildren(t *testing.T) {
	leaf := newStub(10, 10)
	hides := &hidesContent{content: NewBox(Column, 0, 0).Append(leaf, false)}
	root := NewBox(Column, 0, 0).Append(NewOverlay().Append(hides), true)
	settled(t, pinAnimClock(t).still(), root)
	for name, repaint := range map[string]func(){
		"Invalidate":     leaf.Invalidate,
		"InvalidateRect": func() { leaf.InvalidateRect(leaf.bounds) },
	} {
		if _, any := CollectDamage(root); any {
			t.Fatalf("%s: a settled tree owes damage", name)
		}
		repaint()
		layOut(root)
		if rects, _ := CollectDamage(root); render.UnionAll(rects).Intersect(hides.bounds) != hides.bounds {
			t.Errorf("%s inside a widget naming no children owes %v, want the widget's %v", name, rects, hides.bounds)
		}
	}
}

// hidesContent names no children to the tree walks, as an app's widget
// placing its content itself may.
type hidesContent struct {
	node
	content Widget
}

func (h *hidesContent) Measure(axis Axis, forSize int) Sizes {
	return MeasureAsChild(h.content, axis, forSize)
}

func (h *hidesContent) Arrange(r render.Rect) {
	h.node.Arrange(r)
	SetParents(h, h.content)
	ArrangeAsChild(h.content, r)
}

func (h *hidesContent) Paint(cv *render.Canvas) { PaintChild(cv, h.content) }

func (h *hidesContent) HitTest(p Point) Widget { return HitChild(h.content, p) }

func TestAnEndedFadeBoundsTheInkAboveItAgain(t *testing.T) {
	loadCSS(t, `.fades { background-color: #000000; transition: background-color 200ms linear; } .fades:hover { background-color: #ffffff; }`)
	for _, shows := range []string{"fading", "other"} {
		t.Run(shows, func(t *testing.T) {
			c := pinAnimClock(t)
			b := NewButton(NewSpacer(20, 20), 0, 0)
			b.AddClass("fades")
			inner := NewBox(Column, 0, 0).Append(NewSpacer(10, 10), false).Append(b, false)
			stack := NewStack().Add("fading", inner).Add("other", NewSpacer(10, 10))
			root := NewBox(Column, 0, 0).Append(stack, true)
			settled(t, c, root)
			chain := []*node{&b.node, &inner.node, &stack.node, &root.node}
			open := func() (n int) {
				for _, k := range chain {
					if !k.inkClosed {
						n++
					}
				}
				return n
			}
			if n := open(); n != 0 {
				t.Fatalf("%d widgets of a settled chain are unbounded", n)
			}
			b.SetHovered(true)
			layOut(root)
			CollectDamage(root)
			if n := open(); n != len(chain) || !inner.span.open {
				t.Fatalf("a fade under way left %d of %d widgets unbounded, the box's span open %v", n, len(chain), inner.span.open)
			}
			stack.Show(shows)
			for c.step() {
				layOut(root)
				CollectDamage(root)
			}
			if n := open(); n != 0 || inner.span.open {
				t.Errorf("%d widgets are still unbounded after the fade, the box's span open %v", n, inner.span.open)
			}
		})
	}
}

// A label a restyle left without its shape is bounded again once its
// paint shaped it, by whatever repaints next, with nothing arranging it.
func TestALabelShapedByItsPaintIsBoundedByTheNextRepaint(t *testing.T) {
	label, other := NewLabel(TextFace{Font: goldenFace(t), Px: 14}, "shaped late", 0), NewSpacer(40, 20)
	label.SetEllipsize(EllipsizeEnd)
	root := NewBox(Column, 0, 0).Append(label, false).Append(other, false)
	settled(t, pinAnimClock(t).still(), root)
	label.retext()
	label.settleInk()
	CollectDamage(root)
	if label.inkClosed || root.inkClosed {
		t.Fatal("a label without a shape is bounded")
	}
	data := make([]byte, render.Stride(repaintView.W)*repaintView.H)
	root.Paint(render.New(data, render.Stride(repaintView.W), repaintView.W, repaintView.H))
	other.Invalidate()
	layOut(root)
	CollectDamage(root)
	if !label.inkClosed || !root.inkClosed {
		t.Errorf("after its paint and a repaint beside it the label is bounded %v, the box holding it %v", label.inkClosed, root.inkClosed)
	}
}

func TestInkSpillingPastItsWidgetIsCarriedUpWithoutAnArrange(t *testing.T) {
	loadCSS(t, `.spills { box-shadow: 0 0 0 30px #ff0000; }`)
	leaf := NewSpacer(20, 20)
	inner := NewBox(Column, 0, 0).Append(leaf, false)
	root := NewBox(Column, 0, 0).Append(inner, false).Append(newStub(200, 200), false)
	settled(t, pinAnimClock(t).still(), root)
	was := inner.inkBox
	leaf.AddClass("spills")
	CollectDamage(root)
	if inner.inkBox.H < was.H+20 || inner.inkBox.Union(leaf.inkBox) != inner.inkBox {
		t.Errorf("the box holds its ink at %v, was %v, want its child's %v in it", inner.inkBox, was, leaf.inkBox)
	}
}

func TestASpinnerParkedInOneWindowResumesInTheNext(t *testing.T) {
	s := NewSpinner(16)
	s.SetSpinning(true)
	page := NewBox(Column, 0, 0).Append(s, false)
	first, second := pinAnimClock(t), pinAnimClock(t)
	unhost := Host(page, first.clock)
	layOut(page)
	AttachAnimations(first.clock)
	page.SetVisible(false)
	first.step()
	if s.spin.cancel != nil {
		t.Fatal("the spinner kept running out of sight")
	}
	unhost()
	page.SetVisible(true)
	second.host(t, page)
	AttachAnimations(second.clock)
	if s.spin.cancel == nil || !second.active() || first.active() {
		t.Errorf("shown in its next window the spinner runs %v, on its clock %v, on the first's %v", s.spin.cancel != nil, second.active(), first.active())
	}
}

func TestAHiddenSpinnerStaysParked(t *testing.T) {
	c := pinAnimClock(t)
	s := NewSpinner(16)
	s.SetSpinning(true)
	page := NewBox(Column, 0, 0).Append(s, false)
	settledPage := NewBox(Column, 0, 0).Append(page, false)
	c.host(t, settledPage)
	page.SetVisible(false)
	layOut(settledPage)
	AttachAnimations(c.clock)
	if s.spin.cancel != nil || c.clock.Active() {
		t.Error("a hidden spinner schedules frames")
	}
}

func TestAHeldArrangementThatMovedPanics(t *testing.T) {
	if !debug.Enabled {
		t.Skip("the check is a lysdebug build's")
	}
	leaf := newStub(40, 20)
	p := NewPaned(Row, leaf, NewSpacer(10, 10))
	settled(t, pinAnimClock(t).still(), p)
	layOut(p)
	p.position, p.positionSet = 200, true
	p.Invalidate()
	defer func() {
		if recover() == nil {
			t.Error("a position set without marking the layout went unnoticed")
		}
	}()
	layOut(p)
}
