package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
)

// panedFrame measures and arranges a paned into w x h and returns it.
func panedFrame(p *Paned, w, h int) *Paned {
	SizeWithin(p, Size{W: w, H: h})
	p.Arrange(render.Rect{X: 0, Y: 0, W: w, H: h})
	return p
}

// TestPanedDragMovesDividerAndClamps pins the pointer half of #71: a
// drag inside the handle's hit zone (slop included) moves the divider
// live, the panes relayout around it, and the minimums clamp
// both ends — never starving a pane past its declared minimum.
func TestPanedDragMovesDividerAndClamps(t *testing.T) {
	start := &flooredStub{floor: Size{W: 40, H: 0}}
	start.nat = Size{W: 120, H: 30}
	end := &flooredStub{floor: Size{W: 50, H: 0}}
	end.nat = Size{W: 120, H: 30}
	var positions []int
	p := NewPaned(Row, start, end)
	p.OnPositionChanged = func(pos int) { positions = append(positions, pos) }
	panedFrame(p, 300, 60)

	// The handle sits at the initial (clamped) position with room on
	// both sides; a press in the slop zone grabs it.
	if got := p.Position(); got != 120 {
		t.Fatalf("initial position = %d, want the natural 120", got)
	}
	handleX := 120 + panedHandleW/2
	if p.HitTest(Point{X: handleX - panedHandleSlop, Y: 30}) != Widget(p) {
		t.Fatal("a press in the slop zone missed the handle")
	}

	// Dragging to the middle moves the divider and both panes.
	p.SetPressed(true)
	p.DragMove(Point{X: 150, Y: 30})
	if got := p.Position(); got != 150-panedHandleW/2 {
		t.Fatalf("position after drag = %d, want pointer-centered %d", got, 150-panedHandleW/2)
	}
	if start.Bounds().W != p.Position() || end.Bounds().X != p.Position()+panedHandleW {
		t.Errorf("panes = %+v %+v, want them relaid around the divider", start.Bounds(), end.Bounds())
	}

	// The end pane's floor clamps the far end.
	p.DragMove(Point{X: 299, Y: 30})
	if got := p.Position(); got != 300-panedHandleW-50 {
		t.Fatalf("position past the end floor = %d, want the clamp %d", got, 300-panedHandleW-50)
	}
	// The start pane's floor clamps the near end.
	p.DragMove(Point{X: 0, Y: 30})
	if got := p.Position(); got != 40 {
		t.Fatalf("position past the start floor = %d, want the clamp 40", got)
	}
	// A disabled pane never drags.
	p.SetEnabled(false)
	p.DragMove(Point{X: 150, Y: 30})
	if got := p.Position(); got != 40 {
		t.Fatalf("disabled drag moved the divider to %d", got)
	}
	p.SetEnabled(true)

	// The hook fired once per applied change, always with the clamped
	// truth.
	if len(positions) < 3 {
		t.Errorf("position changes = %v, want one per applied drag", positions)
	}
	for _, pos := range positions {
		if pos < 40 || pos > 300-panedHandleW-50 {
			t.Errorf("a change reported %d, outside the clamps", pos)
		}
	}
}

// TestPanedKeyboardNudges pins the keyboard half: arrows step along
// the axis (a twentieth of the span), Home and End pin to the
// extremes, the cross-axis arrows do nothing, and the floors own the
// extremes when they must.
func TestPanedKeyboardNudges(t *testing.T) {
	start := &flooredStub{floor: Size{W: 40, H: 0}}
	start.nat = Size{W: 100, H: 30}
	end := &flooredStub{floor: Size{W: 50, H: 0}}
	end.nat = Size{W: 100, H: 30}
	p := NewPaned(Row, start, end)
	panedFrame(p, 306, 60)
	step := (306 - panedHandleW) / 20

	p.KeyAction(KeyRight, 0)
	if got := p.Position(); got != 100+step {
		t.Fatalf("nudge = %d, want %d (one step from the natural)", got, step+100)
	}
	p.KeyAction(KeyLeft, 0)
	if got := p.Position(); got != 100 {
		t.Fatalf("back nudge = %d, want the natural 100 back", got)
	}
	// The cross-axis arrows are not the handle's.
	p.KeyAction(KeyDown, 0)
	p.KeyAction(KeyUp, 0)
	if got := p.Position(); got != 100 {
		t.Fatalf("cross-axis arrows moved the divider: %d", got)
	}
	p.KeyAction(KeyEnd, 0)
	if got := p.Position(); got != 306-panedHandleW-50 {
		t.Fatalf("end = %d, want the clamped extreme", got)
	}
	p.KeyAction(KeyHome, 0)
	if got := p.Position(); got != 40 {
		t.Fatalf("home = %d, want the start floor", got)
	}
}

// TestPanedResizeKeepsTheRequest pins that a resize never changes the
// request: shrinking clamps the divider, and growing again brings it
// back to where it was asked to stand.
func TestPanedResizeKeepsTheRequest(t *testing.T) {
	start := squeezable(100, 30)
	end := squeezable(100, 30)
	p := NewPaned(Row, start, end)
	panedFrame(p, 400, 60)

	p.SetPosition(150)
	p.Arrange(render.Rect{X: 0, Y: 0, W: 400, H: 60})
	if got := p.Position(); got != 150 {
		t.Fatalf("position = %d, want the request 150", got)
	}

	// Shrinking below the request: the position clamps, and the
	// request returns when the window grows again.
	p.Arrange(render.Rect{X: 0, Y: 0, W: 120, H: 60})
	if got := p.Position(); got != 120-panedHandleW {
		t.Fatalf("position in a 120 rect = %d, want the clamp %d", got, 120-panedHandleW)
	}
	p.Arrange(render.Rect{X: 0, Y: 0, W: 400, H: 60})
	if got := p.Position(); got != 150 {
		t.Fatalf("position regrown = %d, want the request 150 back", got)
	}
}

// TestPanedNestingAndNilPanes pins the sizing model: a paned inside a
// paned lays out through the same arrangement, and a missing pane
// collapses to the other taking everything.
func TestPanedNestingAndNilPanes(t *testing.T) {
	inner := NewPaned(Column, squeezable(50, 40), squeezable(50, 40))
	outer := NewPaned(Row, inner, squeezable(80, 100))
	panedFrame(outer, 300, 100)

	innerRect := inner.Bounds()
	if innerRect.W != outer.Position() || innerRect.H != 100 {
		t.Fatalf("inner paned = %+v, want the start share of 300x100", innerRect)
	}
	innerStart := inner.Children()[0].(interface{ Bounds() render.Rect }).Bounds()
	if innerStart.H != inner.Position() || innerStart.W != innerRect.W {
		t.Fatalf("inner start pane = %+v, want the column split", innerStart)
	}

	only := NewPaned(Row, squeezable(30, 30), nil)
	panedFrame(only, 200, 50)
	if got := only.Children()[0].(interface{ Bounds() render.Rect }).Bounds(); got != (render.Rect{W: 200, H: 50}) {
		t.Errorf("lone pane = %+v, want the whole 200x50", got)
	}
	if got := only.Position(); got != 0 {
		t.Errorf("a missing pane still positions at %d", got)
	}
}

// A hidden pane lays out as a missing one: the other takes the whole
// rect, the divider neither shows nor grabs, the request is not
// measured with it, and the divider returns to its request once the
// pane shows again; a shown pane splits as before.
func TestPanedHiddenPaneGivesItsRoomToTheOther(t *testing.T) {
	start := squeezable(80, 30)
	end := squeezable(100, 30)
	p := NewPaned(Row, start, end)
	panedFrame(p, 400, 60)
	p.SetPosition(150)
	p.Arrange(render.Rect{W: 400, H: 60})
	if got := end.Bounds(); got.X != 150+panedHandleW || got.W != 400-150-panedHandleW {
		t.Fatalf("shown, the end pane = %+v, want the split at 150", got)
	}

	start.SetVisible(false)
	panedFrame(p, 400, 60)
	if got := end.Bounds(); got != (render.Rect{W: 400, H: 60}) {
		t.Errorf("the start pane hidden, the end pane = %+v, want the whole 400x60", got)
	}
	if got := p.Position(); got != 0 {
		t.Errorf("the start pane hidden, the divider stands at %d", got)
	}
	if hit := p.HitTest(Point{X: 1, Y: 30}); hit == Widget(p) {
		t.Error("the divider grabs a press with the start pane hidden")
	}
	if got, want := p.Measure(Row, Unknown).Nat, 100; got != want {
		t.Errorf("the start pane hidden, the paned wants %d, want the end pane's %d", got, want)
	}

	start.SetVisible(true)
	panedFrame(p, 400, 60)
	if got := p.Position(); got != 150 {
		t.Errorf("the start pane shown again, the divider stands at %d, want its request 150", got)
	}
	if got, want := p.Measure(Row, Unknown).Nat, 80+100+panedHandleW; got != want {
		t.Errorf("both panes shown, the paned wants %d, want %d", got, want)
	}

	end.SetVisible(false)
	panedFrame(p, 400, 60)
	if got := start.Bounds(); got != (render.Rect{W: 400, H: 60}) {
		t.Errorf("the end pane hidden, the start pane = %+v, want the whole 400x60", got)
	}
}

// TestPanedChildrenKeepTheirInput pins that the handle owns only its
// zone: hits in the panes reach the panes (their own interactive
// widgets), and the Paned joins focus traversal through Children.
func TestPanedChildrenKeepTheirInput(t *testing.T) {
	start := NewButton(squeezable(20, 20), 4, 4)
	end := squeezable(40, 40)
	p := NewPaned(Row, start, end)
	panedFrame(p, 300, 60)

	if hit := p.HitTest(Point{X: 10, Y: 30}); hit != start.HitTest(Point{X: 10, Y: 30}) {
		t.Errorf("hit in the start pane = %T, want the pane's own widget", hit)
	}
	if hit := p.HitTest(Point{X: 250, Y: 30}); hit != Widget(end) {
		t.Errorf("hit in the end pane = %T, want the end pane", hit)
	}
	if got := len(p.Children()); got != 2 {
		t.Errorf("Children = %d entries, want both panes", got)
	}
	if p.CursorName() != xcursor.ShapeColResize {
		t.Errorf("row cursor = %q, want col-resize", p.CursorName())
	}
	if v := NewPaned(Column, nil, nil).CursorName(); v != xcursor.ShapeRowResize {
		t.Errorf("column cursor = %q, want row-resize", v)
	}
}

// SetMaxPosition caps every way the divider moves, never under the
// start pane's floor; zero lifts the cap.
func TestPanedMaxPosition(t *testing.T) {
	start := &flooredStub{floor: Size{W: 40}}
	start.nat = Size{W: 120, H: 30}
	end := &flooredStub{}
	end.nat = Size{W: 120, H: 30}
	p := NewPaned(Row, start, end)
	p.SetMaxPosition(100)
	panedFrame(p, 400, 60)
	if got := p.Position(); got != 100 {
		t.Fatalf("natural split = %d, want capped at 100", got)
	}
	p.SetPosition(300)
	panedFrame(p, 400, 60)
	if got := p.Position(); got != 100 {
		t.Errorf("SetPosition past the cap = %d, want 100", got)
	}
	p.SetPressed(true)
	p.DragMove(Point{X: 350, Y: 30})
	if got := p.Position(); got != 100 {
		t.Errorf("drag past the cap = %d, want 100", got)
	}
	p.SetPressed(false)
	p.SetPosition(60)
	panedFrame(p, 400, 60)
	if got := p.Position(); got != 60 {
		t.Errorf("under the cap = %d, want 60 kept", got)
	}
	p.SetMaxPosition(10) // under the floor: the floor wins
	p.SetPosition(0)
	panedFrame(p, 400, 60)
	if got := p.Position(); got != 40 {
		t.Errorf("cap under the floor = %d, want the floor 40", got)
	}
	p.SetMaxPosition(0)
	p.SetPosition(300)
	panedFrame(p, 400, 60)
	if got := p.Position(); got != 300 {
		t.Errorf("uncapped = %d, want 300", got)
	}
}

// A pane's subtree styles from the stylesheet above the Paned: the
// Paned arranges its panes before its own parent records it, and the
// descendants styled meanwhile restyle once the chain completes.
func TestPanedPanesTakeTheStylesheetAbove(t *testing.T) {
	root := NewBox(Column, 0, 0)
	hdr := NewBox(Row, 0, 0)
	hdr.AddClass("x")
	hdr.Append(squeezable(12, 17), false)
	side := NewBox(Column, 0, 0)
	side.Append(hdr, false)
	root.Append(NewPaned(Row, side, NewBox(Row, 0, 0)), true)
	attachSheet(t, root, NewStylesheet(".x { padding: 20px; }", StylePriorityUser))
	for range 2 {
		SizeWithin(root, Size{W: 900, H: 650})
		root.Arrange(render.Rect{W: 900, H: 650})
	}
	if got := SizeWithin(hdr, Size{W: 900, H: 650}); got != (Size{W: 52, H: 57}) {
		t.Errorf("styled pane child measures %v, want the 20px padding around 12x17", got)
	}
}

// The panes paint, each in its own rect, and a lone pane still does.
func TestPanedPaintsItsPanes(t *testing.T) {
	loadCSS(t, `.a { background-color: #ff0000; } .b { background-color: #0000ff; }`)
	a, b := NewBox(Row, 0, 0), NewBox(Row, 0, 0)
	a.AddClass("a")
	b.AddClass("b")
	p := panedFrame(NewPaned(Row, a, b), 100, 20)
	p.SetPosition(40)
	panedFrame(p, 100, 20)
	data := paintTree(p, 100, 20)
	if got := render.ColorFromBytes(data[10*render.Stride(100)+10*4:]); got != render.RGB(0xff, 0, 0) {
		t.Errorf("start pane pixel = %#08x, want red", uint32(got))
	}
	if got := render.ColorFromBytes(data[10*render.Stride(100)+90*4:]); got != render.RGB(0, 0, 0xff) {
		t.Errorf("end pane pixel = %#08x, want blue", uint32(got))
	}
	lone := panedFrame(NewPaned(Row, a, nil), 100, 20)
	if got := render.ColorFromBytes(paintTree(lone, 100, 20)[10*render.Stride(100)+90*4:]); got != render.RGB(0xff, 0, 0) {
		t.Errorf("lone pane pixel = %#08x, want red across", uint32(got))
	}
}

// A label inside a button under a Paned styles from the sheet above
// too, and follows the button's inherited color when it changes.
func TestButtonContentRestylesWithItsButton(t *testing.T) {
	loadCSS(t, `.b { color: #ff0000; } .b.hot { color: #00ff00; }`)
	face := testFace(t)
	label := NewLabel(TextFace{Font: face, Px: 12}, "x", 0)
	type wrapped struct{ *Button }
	btn := wrapped{NewButton(label, 0, 0)}
	btn.AddClass("b")
	side := NewBox(Column, 0, 0)
	side.Append(btn, false)
	root := NewBox(Column, 0, 0)
	root.Append(NewPaned(Row, side, NewBox(Row, 0, 0)), true)
	frame := func() {
		SizeWithin(root, Size{W: 200, H: 100})
		root.Arrange(render.Rect{W: 200, H: 100})
	}
	frame()
	frame()
	if got := label.style(label).Color; got != render.RGB(0xff, 0, 0) {
		t.Fatalf("label color %#08x, want the button's red", uint32(got))
	}
	btn.AddClass("hot")
	frame()
	if got := label.style(label).Color; got != render.RGB(0, 0xff, 0) {
		t.Errorf("label color %#08x after the button turned hot, want green", uint32(got))
	}
}

// The divider styles as `paned > separator`: its min size slots it
// between the panes, its start margin shifts it inside the slot, and
// its background paints it.
func TestPanedSeparatorNode(t *testing.T) {
	loadCSS(t, `paned > separator { min-width: 3; margin-left: -3; background-color: #010203; }`)
	p := NewPaned(Row, squeezable(30, 20), squeezable(30, 20))
	host := NewBox(Row, 0, 0)
	host.Append(p, true)
	frame(t, host, 100, 40)

	if got := SizeWithin(p, Size{W: 100, H: 40}); got.W != 60 {
		t.Errorf("paned width %d, want the panes' 60 (the negative margin emptied the slot)", got.W)
	}
	sv := p.sep.style(&p.sep)
	if got := sv.Background; got != render.RGB(0x01, 0x02, 0x03) {
		t.Errorf("separator background %v, want the rule", got)
	}
	if r := p.sepRect(); r.X != 27 || r.W != 3 {
		t.Errorf("separator rect %+v, want 3 wide at x 27 (60/2 - 3)", r)
	}
}

// A stylesheet styles the separator by the pointer on its divider: :hover
// under it, :active while it drags, and neither while the pointer is over a
// pane, which has the Paned :hover alone.
func TestPanedSeparatorFollowsThePointer(t *testing.T) {
	const rest, hovered, pressed = 0x010203, 0x0a0b0c, 0x1a1b1c
	loadCSS(t, `paned > separator { background-color: #010203; }
		paned > separator:hover { background-color: #0a0b0c; }
		paned > separator:active { background-color: #1a1b1c; }`)
	const w, h = 100, 40
	p := NewPaned(Row, NewBox(Row, 0, 0), NewBox(Row, 0, 0))
	p.SetPosition(w / 2)
	host := NewBox(Row, 0, 0)
	host.Append(p, true)
	frame(t, host, w, h)
	line := p.sepRect()
	on, pane := Point{X: line.X, Y: h / 2}, Point{X: w / 4, Y: h / 2}
	r := &Router{Root: host}
	paints := func(when string, want uint32) {
		t.Helper()
		got := render.ColorFromBytes(paintTree(host, w, h)[on.Y*render.Stride(w)+on.X*4:])
		if want := render.RGB(uint8(want>>16), uint8(want>>8), uint8(want)); got != want {
			t.Errorf("%s the separator paints %#08x, want %#08x", when, uint32(got), uint32(want))
		}
	}
	paints("with the pointer away", rest)
	r.Move(pane)
	paints("with the pointer over a pane", rest)
	r.Move(on)
	paints("with the pointer on it", hovered)
	r.Press(evdev.BTNLeft, on, 0, NoInputTime)
	paints("while pressed", pressed)
	r.Release(evdev.BTNLeft, on, NoInputTime)
	paints("released", hovered)
	r.Move(pane)
	paints("with the pointer over a pane again", rest)
}

// Unstyled, the divider is the 6px theme handle it always was.
func TestPanedSeparatorDefaults(t *testing.T) {
	p := NewPaned(Column, squeezable(30, 20), squeezable(30, 20))
	host := NewBox(Column, 0, 0)
	host.Append(p, true)
	frame(t, host, 100, 100)
	if got := p.sepSlot(); got != panedHandleW {
		t.Errorf("slot %d, want the %dpx handle", got, panedHandleW)
	}
	if r := p.sepRect(); r.H != panedHandleW {
		t.Errorf("separator rect %+v, want %d tall", r, panedHandleW)
	}
}

// TestPanedDragReplacesTheRequest pins that a drag is a new request: a
// window grown again after it keeps the divider where it was dragged.
func TestPanedDragReplacesTheRequest(t *testing.T) {
	p := NewPaned(Row, squeezable(100, 30), squeezable(100, 30))
	panedFrame(p, 400, 60)
	p.SetPosition(150)
	p.Arrange(render.Rect{W: 200, H: 60})
	p.DragMove(Point{X: 60 + panedHandleW/2, Y: 30})
	p.Arrange(render.Rect{W: 400, H: 60})
	if got := p.Position(); got != 60 {
		t.Fatalf("position regrown after a drag to 60 = %d, want 60", got)
	}
}

// OnMoved tells of a divider the user moved once per drag or key, and of
// nothing a resize or SetPosition did.
func TestPanedTellsWhenTheUserMovedIt(t *testing.T) {
	p := NewPaned(Row, newStub(40, 20), newStub(40, 20))
	moved := 0
	p.OnMoved = func() { moved++ }
	panedFrame(p, 300, 60)
	p.SetPosition(100)
	panedFrame(p, 280, 60)
	if moved != 0 {
		t.Fatalf("OnMoved fired %d times before the user touched the divider", moved)
	}
	r := &Router{Root: p}
	at := Point{X: 100, Y: 30}
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Release(evdev.BTNLeft, at, NoInputTime)
	if moved != 0 {
		t.Error("a press that moved nothing fired OnMoved")
	}
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Move(Point{X: 120, Y: 30})
	r.Move(Point{X: 140, Y: 30})
	if moved != 0 {
		t.Error("OnMoved fired while the drag went on")
	}
	r.Release(evdev.BTNLeft, Point{X: 140, Y: 30}, NoInputTime)
	if moved != 1 || p.Position() != 140 {
		t.Errorf("after the drag OnMoved fired %d times at %d, want once at 140", moved, p.Position())
	}
	p.KeyAction(KeyLeft, 0)
	if moved != 2 {
		t.Errorf("a key left OnMoved at %d, want 2", moved)
	}
}

// An end pane given a size keeps it as the paned resizes, and after a drag
// keeps the size the drag gave it.
func TestPanedKeepsItsEndSize(t *testing.T) {
	end := newStub(40, 20)
	p := NewPaned(Row, newStub(40, 20), end)
	p.SetEndSize(80)
	for _, w := range []int{300, 500, 200} {
		panedFrame(p, w, 60)
		if end.Bounds().W != 80 || p.EndSize() != 80 {
			t.Errorf("%d wide, the end pane is %d (EndSize %d), want 80", w, end.Bounds().W, p.EndSize())
		}
	}
	p.DragMove(Point{X: 150, Y: 30})
	want := 200 - 150 - panedHandleW
	for _, w := range []int{200, 400} {
		panedFrame(p, w, 60)
		if end.Bounds().W != want {
			t.Errorf("dragged and %d wide, the end pane is %d, want %d", w, end.Bounds().W, want)
		}
	}
}

// The keyboard focus ring goes around the divider the keys move, on either
// axis, and follows it.
func TestPanedFocusRingGoesAroundTheDivider(t *testing.T) {
	for _, axis := range []Axis{Row, Column} {
		p := panedFrame(NewPaned(axis, NewSpacer(10, 10), NewSpacer(10, 10)), 200, 200)
		r := &Router{Root: p}
		r.FocusNext()
		ringed := func(when string) {
			t.Helper()
			if got, want := FocusRingRect(r.Focused()), render.UniformInsets(atScale(FocusRingWidth)).Grow(p.sepRect()); got != want {
				t.Errorf("axis %v, %s the ring covers %+v, want the divider's line grown, %+v", axis, when, got, want)
			}
		}
		ringed("focused")
		r.KeyAction(KeyEnd, 0)
		ringed("moved")
	}
}

// A Paned is a Tab stop and a splitter while it has a divider: with a pane
// missing or hidden it is neither, and the keys on a divider that goes move
// on to what is left.
func TestPanedWithoutADividerIsNoStop(t *testing.T) {
	button := func() *Button { return NewButton(NewSpacer(10, 10), 0, 0) }
	for _, tc := range []struct {
		name string
		lay  func() *Paned
		stop bool
	}{
		{"both panes", func() *Paned { return NewPaned(Row, button(), button()) }, true},
		{"no start pane", func() *Paned { return NewPaned(Row, nil, button()) }, false},
		{"no end pane", func() *Paned { return NewPaned(Row, button(), nil) }, false},
		{"start pane hidden", func() *Paned {
			start := button()
			start.SetVisible(false)
			return NewPaned(Row, start, button())
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := panedFrame(tc.lay(), 200, 60)
			st := Describe(p)
			if st.TabStop != tc.stop || st.Focusable != tc.stop || (st.Role == RoleSplitter) != tc.stop {
				t.Errorf("the paned is a Tab stop %v, focusable %v and a %s; want a splitter to stop at: %v", st.TabStop, st.Focusable, st.Role, tc.stop)
			}
		})
	}

	start, end := button(), button()
	p := panedFrame(NewPaned(Row, start, end), 200, 60)
	r := &Router{Root: p}
	if err := r.SetFocus(p); err != nil {
		t.Fatal(err)
	}
	start.SetVisible(false)
	panedFrame(p, 200, 60)
	if got := FocusRingRect(p); !got.Empty() {
		t.Errorf("a divider that is gone has a ring at %+v", got)
	}
	r.FocusNext()
	if r.Focused() != Widget(end) {
		t.Errorf("Tab from a divider that is gone reaches %T, want the pane that is left", r.Focused())
	}
	start.SetVisible(true)
	panedFrame(p, 200, 60)
	if err := r.SetFocus(p); err != nil {
		t.Errorf("the divider that came back takes no focus: %v", err)
	}
}
