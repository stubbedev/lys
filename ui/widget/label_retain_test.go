package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// A scrolled row's text is shaped once, not once a frame: a label holds
// the line it shaped, and the process-wide shape cache serves the same
// text at the same face and size to every label that shows it, so a row
// coming back into view paints the line it shaped before (#471's
// retained text).
func TestAScrolledLabelKeepsItsShapedLine(t *testing.T) {
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	labels := make([]*Label, 0, 60)
	for i := range 60 {
		l := NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d of the page", i), 0)
		labels = append(labels, l)
		col.Append(l, false)
	}
	sc := NewScroll(col)
	SizeWithin(sc, Size{W: 400, H: 200})
	sc.Arrange(render.Rect{W: 400, H: 200})
	CollectDamage(sc)
	cv := render.New(make([]byte, render.Stride(400)*200), render.Stride(400), 400, 200)
	sc.Paint(cv)

	row := labels[2]
	shaped := row.run()
	for step := range 4 {
		sc.SetOffset(0, (step+1)*40)
		sc.Arrange(render.Rect{W: 400, H: 200})
		CollectDamage(sc)
		sc.Paint(cv)
	}
	sc.SetOffset(0, 0)
	sc.Arrange(render.Rect{W: 400, H: 200})
	CollectDamage(sc)
	sc.Paint(cv)
	if got := row.run(); got != shaped {
		t.Error("the row reshaped its text when it came back into view, want the line it shaped before")
	}
	// The same text at the same face and size is one shaped line, however
	// many rows show it: the cache, not the widget, holds it.
	same := NewLabel(TextFace{Font: face, Px: 14}, "row 2 of the page", 0)
	col.Append(same, false)
	SizeWithin(sc, Size{W: 400, H: 200})
	if same.run() != shaped {
		t.Error("a second label of the same text shaped its own line, want the cached one")
	}
}
