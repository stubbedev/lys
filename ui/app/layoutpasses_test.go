package app

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget"
)

// arrangeCounter is a window root counting the times the window arranges
// it.
type arrangeCounter struct {
	*widget.Box
	arranges int
}

func (c *arrangeCounter) Arrange(r render.Rect) {
	c.arranges++
	c.Box.Arrange(r)
}

// A window arranges its tree once a frame: its first frame, which
// styles and lays out a fresh tree, and a frame that brings new widgets
// into it. Only a frame whose arranging left layout pending (a subtree
// styled under ancestors it lacked when measured) arranges again. It
// counts work, never time.
func TestAWindowArrangesItsTreeOnceAFrame(t *testing.T) {
	inner := widget.NewBox(widget.Column, 4, 4)
	root := &arrangeCounter{Box: widget.NewBox(widget.Column, 0, 0)}
	root.Append(inner, true)
	for range 8 {
		inner.Append(widget.NewLabel(widget.TextFace{Font: testFace(t), Px: 13}, "row", 0), false)
	}
	h := newPaintHarness(root, 320, 200)
	h.frame()
	if root.arranges != 1 {
		t.Errorf("the first frame arranged the tree %d times, want once", root.arranges)
	}
	root.arranges = 0
	inner.Append(widget.NewLabel(widget.TextFace{Font: testFace(t), Px: 13}, "new", 0), false)
	h.frame()
	if root.arranges != 1 {
		t.Errorf("a frame bringing a new label arranged the tree %d times, want once", root.arranges)
	}
}
