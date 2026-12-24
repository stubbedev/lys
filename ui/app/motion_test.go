package app

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// motionFrame plays a pointer motion and the frame that follows it.
func motionFrame(in *surfaceInput, x, y float64) {
	in.HandlePointerMotion(x, y)
	in.flushMotion()
}

// hoverCell is a 20x20 cell that counts its hit tests and the times it
// turned hovered.
type hoverCell struct {
	*widget.Box
	hits, hovered int
}

func (c *hoverCell) HitTest(p widget.Point) widget.Widget {
	c.hits++
	if c.Bounds().Contains(p.X, p.Y) {
		return c
	}
	return nil
}

func (c *hoverCell) SetHovered(on bool) {
	if on {
		c.hovered++
	}
}

// cellRow is a surface input over a row of three 20x20 cells, and its
// press handler's record of the cell each press landed on.
func cellRow(t *testing.T) (*surfaceInput, []*hoverCell, *[]widget.Widget) {
	t.Helper()
	root := widget.NewBox(widget.Row, 0, 0)
	cells := make([]*hoverCell, 3)
	for i := range cells {
		cells[i] = &hoverCell{Box: widget.NewBox(widget.Column, 0, 0)}
		cells[i].SetSizeRequest(20, 20)
		root.Append(cells[i], false)
	}
	widget.SizeWithin(root, widget.Size{W: 60, H: 20})
	root.Arrange(render.Rect{W: 60, H: 20})
	var pressed []widget.Widget
	in := &surfaceInput{
		router:  &widget.Router{Root: root},
		request: func() {},
		onPress: func(_ uint32, over widget.Widget) { pressed = append(pressed, over) },
	}
	return in, cells, &pressed
}

func hits(cells []*hoverCell) int {
	n := 0
	for _, c := range cells {
		n += c.hits
	}
	return n
}

// The motions a frame gathers route once, at the last position: the
// tree is hit tested once, and the cells the pointer only crossed
// never turn hovered.
func TestPointerMotionRoutesOncePerFrame(t *testing.T) {
	in, cells, _ := cellRow(t)
	for i := range 10 {
		in.HandlePointerMotion(float64(5+5*i), 10)
	}
	if n := hits(cells); n != 0 {
		t.Errorf("10 motions before the frame hit tested %d times, want none yet", n)
	}
	in.flushMotion()
	if got := cells[2].hits; got != 1 {
		t.Errorf("the frame hit tested the last cell %d times, want once", got)
	}
	if cells[0].hovered != 0 || cells[1].hovered != 0 || cells[2].hovered != 1 {
		t.Errorf("hovered counts %d, %d, %d, want only the cell the pointer rests on, once", cells[0].hovered, cells[1].hovered, cells[2].hovered)
	}
	in.flushMotion()
	if got := cells[2].hits; got != 1 {
		t.Errorf("a frame with no motion hit tested %d times, want none", got-1)
	}
}

// A press right after a motion lands where that motion put the
// pointer, not where the last frame left it.
func TestAPressRoutesAtTheMotionBeforeIt(t *testing.T) {
	in, cells, pressed := cellRow(t)
	motionFrame(in, 5, 10)
	in.HandlePointerMotion(45, 10)
	in.HandlePointerButton(evdev.BTNLeft, 1, 1, 0)
	if len(*pressed) != 1 || (*pressed)[0] != cells[2] {
		t.Errorf("the press landed on %v, want the third cell", *pressed)
	}
}

// A motion a modal dialog came to own before the frame routes nowhere.
func TestABlockedHeldMotionRoutesNowhere(t *testing.T) {
	in, cells, _ := cellRow(t)
	blocked := false
	in.blocked = func() bool { return blocked }
	in.HandlePointerMotion(45, 10)
	blocked = true
	in.flushMotion()
	if n := hits(cells); n != 0 {
		t.Errorf("a blocked frame hit tested %d times, want none", n)
	}
	if in.x != 45 || in.y != 10 {
		t.Errorf("the pointer is at (%v,%v), want the motion's (45,10)", in.x, in.y)
	}
}
