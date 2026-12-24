package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// dragHandle is a window header's grab area: every press on it moves
// the window, and it counts the double presses it hears.
type dragHandle struct {
	widget.Base
	doubles int
}

func (h *dragHandle) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }
func (h *dragHandle) Arrange(r render.Rect)                 { h.ArrangeSelf(r) }
func (h *dragHandle) Paint(*render.Canvas)                  {}
func (h *dragHandle) HitTest(p widget.Point) widget.Widget  { return h.HitLeaf(h, p) }
func (h *dragHandle) WindowMoveGrab() bool                  { return true }
func (h *dragHandle) WindowDoubleClick()                    { h.doubles++ }

// A second press on a window header maximizes instead of moving when
// the presses' own event times are within the double-click window and
// it lands within the double-click slop of the first; past the window,
// beyond the slop, or without timestamps, each press moves the window.
func TestHeaderDoublePressIsTimedByItsEvents(t *testing.T) {
	const first = 10 * time.Second
	cases := []struct {
		name          string
		at1, at2      time.Duration
		dx            float64
		moves, double int
	}{
		{"within the window by event time", first, first + 100*time.Millisecond, 0, 1, 1},
		{"past the window by event time", first, first + time.Second, 0, 2, 0},
		{"within the window but beyond the slop", first, first + 100*time.Millisecond, widget.DoubleClickSlop, 2, 0},
		{"without timestamps", 0, 0, 0, 2, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handle := &dragHandle{}
			widget.SizeWithin(handle, widget.Size{W: 300, H: 40})
			handle.Arrange(render.Rect{W: 300, H: 40})
			var moves []uint32
			in := &surfaceInput{
				router:    &widget.Router{Root: handle},
				request:   func() {},
				startMove: func(serial uint32) { moves = append(moves, serial) },
			}
			motionFrame(in, 100, 20)
			in.HandlePointerButton(evdev.BTNLeft, 1, 1, c.at1)
			in.HandlePointerButton(evdev.BTNLeft, 0, 2, c.at1)
			motionFrame(in, 100+c.dx, 20)
			in.HandlePointerButton(evdev.BTNLeft, 1, 3, c.at2)
			in.HandlePointerButton(evdev.BTNLeft, 0, 4, c.at2)
			if len(moves) != c.moves || handle.doubles != c.double {
				t.Errorf("moves %v, double presses %d, want %d moves and %d double presses", moves, handle.doubles, c.moves, c.double)
			}
		})
	}
}
