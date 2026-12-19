package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func edgeScrolled(t *testing.T, c *animClock) (*Scroll, *DrawingArea) {
	t.Helper()
	area := NewDrawingArea(100, 1000)
	s := NewScroll(area)
	c.host(t, s)
	SizeWithin(s, Size{W: 100, H: 100})
	s.Arrange(render.Rect{W: 100, H: 100})
	return s, area
}

func TestADragRestingAtAScrollsEdgeScrollsItToTheEnd(t *testing.T) {
	c := pinAnimClock(t)
	s, area := edgeScrolled(t, c)
	var e EdgeScroll
	e.Drag(area, Point{X: 50, Y: 50})
	if c.scheduled() {
		t.Fatal("a drag in the middle of the view scheduled a scroll")
	}
	e.Drag(area, Point{X: 50, Y: 95})
	c.drive()
	_, maxY := s.scrollMax()
	if _, y := s.Offset(); y != maxY || maxY == 0 {
		t.Errorf("a drag resting at the bottom edge scrolled to %d, want the end %d", y, maxY)
	}
	e.Drag(area, Point{X: 50, Y: 2})
	e.Stop()
	if c.scheduled() {
		t.Error("a stopped edge scroll kept scheduling")
	}
	if _, y := s.Offset(); y != maxY {
		t.Errorf("a stopped edge scroll moved on to %d", y)
	}
}

func TestADragAtAScrollsEdgeStepsOncePerMoveWithoutMotion(t *testing.T) {
	c := pinAnimClock(t).still()
	s, area := edgeScrolled(t, c)
	var e EdgeScroll
	e.Drag(area, Point{X: 50, Y: 95})
	e.Drag(area, Point{X: 50, Y: 96})
	if _, y := s.Offset(); y != 2*scrollStep() {
		t.Errorf("two moves at the edge scrolled %d, want two steps of %d", y, scrollStep())
	}
	e.Drag(area, Point{X: 50, Y: 2})
	if _, y := s.Offset(); y != scrollStep() {
		t.Errorf("a move at the top edge left the offset at %d, want one step back at %d", y, scrollStep())
	}
	if c.scheduled() {
		t.Error("without motion the edge scroll scheduled a tween")
	}
}

func TestATextSelectionFillsWithTheAccentOrItsStyle(t *testing.T) {
	area := NewDrawingArea(10, 10)
	area.AddClass("edge-selection-test")
	sel := NewTextSelection(area)
	a := Current().Accent
	if fill, ink := sel.Colors(); fill != render.RGBA(a.R(), a.G(), a.B(), selectionAlpha) || ink != 0 {
		t.Errorf("unstyled, the selection is %#x on %#x, want the accent at %d and the text's own ink", uint32(fill), uint32(ink), selectionAlpha)
	}
	t.Cleanup(func() { LoadStylesheet("") })
	LoadStylesheet(`.edge-selection-test selection { background-color: #00ff00; color: #ff0000; }`)
	if fill, ink := sel.Colors(); fill != render.RGB(0, 0xff, 0) || ink != render.RGB(0xff, 0, 0) {
		t.Errorf("styled, the selection is %#x on %#x, want the stylesheet's", uint32(fill), uint32(ink))
	}
}
