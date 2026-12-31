package launcherview

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// A launcher list arranges the window once a frame, on a fresh page as
// in a frame that brings new rows or one at rest, and a frame after
// either paints nothing: making its rows leaves no layout pending for
// another pass. It counts work, never time.
func TestAListArrangesTheWindowOnceAFrame(t *testing.T) {
	st := rowStyle(t)
	text := "row"
	l := NewList(40, render.Insets{}, Rows{Visible: 8, Fixed: true}, func(i int) widget.Widget {
		return NewRow(Row{Text: fmt.Sprintf("%s %d", text, i)}, i == 0, st)
	}, nil)
	l.Reset(20)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(l, true)
	apptheme.New(config.Defaults()).Attach(root)
	d := treetest.NewFrames(treetest.DrawRaster)
	d.Start(t, root, 600, 400, 120, render.Color(0xff000000))
	if f := d.Frame(t); f.Arranges != 1 {
		t.Errorf("the first frame arranged the window %d times, want once", f.Arranges)
	}
	if got := len(l.Children()); got != 8 {
		t.Fatalf("the first frame shows %d rows, want 8", got)
	}
	if f := d.Frame(t); f.Arranges != 1 || f.Painted != 0 {
		t.Errorf("a frame at rest arranged the window %d times and painted %d px, want once and nothing", f.Arranges, f.Painted)
	}
	text = "fresh"
	l.Reset(20)
	if f := d.Frame(t); f.Arranges != 1 {
		t.Errorf("a frame of new rows arranged the window %d times, want once", f.Arranges)
	}
	if f := d.Frame(t); f.Painted != 0 {
		t.Errorf("the frame after new rows painted %d px, want nothing", f.Painted)
	}
}

// RowBounds is where a row in view lays out, before and after the
// selection drops its widget, and nothing for a row out of view.
func TestRowBoundsAreWhereTheRowsInViewLayOut(t *testing.T) {
	st := rowStyle(t)
	l := NewList(40, render.Insets{Left: 6, Top: 2, Right: 6, Bottom: 2}, Rows{Visible: 3, Fixed: true}, func(i int) widget.Widget {
		return NewRow(Row{Text: fmt.Sprintf("row %d", i)}, false, st)
	}, nil)
	l.Reset(10)
	l.SetSelected(4)
	widget.ArrangeOwn(l, render.Rect{X: 10, Y: 20, W: 300, H: 200})
	for i := 2; i <= 4; i++ {
		row, ok := l.Row(i)
		b, inView := l.RowBounds(i)
		if !ok || !inView || b != row.(widget.Boundser).Bounds() {
			t.Errorf("row %d: built %v, in view %v at %+v, want where it laid out", i, ok, inView, b)
		}
	}
	want, _ := l.RowBounds(3)
	l.SetSelected(3)
	if got, ok := l.RowBounds(3); !ok || got != want {
		t.Errorf("a newly selected row is at %+v (%v) before its next layout, want %+v", got, ok, want)
	}
	for _, i := range []int{1, 5, -1, 10} {
		if b, ok := l.RowBounds(i); ok {
			t.Errorf("row %d out of view is at %+v", i, b)
		}
	}
}
