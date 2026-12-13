package launcherview

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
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
	})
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
