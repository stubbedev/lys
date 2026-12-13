package app

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget"
)

// A flat box whose height changes, as a panel springing to its new size,
// repaints the band at its moving bottom edge with its corners, border
// and shadow, not its whole area, and shows what a whole paint shows; a
// box painting a gradient repaints whole. It counts work, never time.
func TestABoxWhoseHeightChangesRepaintsItsBottomBand(t *testing.T) {
	face, err := Font("sans", 14)
	if err != nil {
		t.Skip(err)
	}
	for _, c := range []struct {
		name, bg string
		flat     bool
	}{
		{"flat", "background-color: #303440;", true},
		{"gradient", "background-image: linear-gradient(#303440, #506070);", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			panel := widget.NewBox(widget.Column, 4, 8)
			panel.AddClass("panel")
			for i := range 6 {
				panel.Append(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0), false)
			}
			root := &placesPanel{panel: panel, h: 600}
			root.AttachStylesheet(widget.NewStylesheet(".panel { "+c.bg+" border: 1px solid #505868; border-radius: 16px; box-shadow: 0 4px 12px rgba(0,0,0,0.4); }", 0))
			h := newPaintHarness(root, 400, 800)
			h.frame()
			for step, height := range []int{610, 625, 640, 636, 638} {
				root.h = height
				widget.Rearrange(panel)
				painted, _ := h.frame()
				whole := 300 * height
				switch {
				case c.flat && painted > whole/3:
					t.Errorf("step %d to %d px painted %d px, want the bottom band, at most a third of the panel's %d", step, height, painted, whole)
				case !c.flat && painted < whole:
					t.Errorf("step %d of a gradient panel painted %d px, want the whole panel, %d", step, painted, whole)
				}
				assertShowsWholePaint(t, h, step)
			}
		})
	}
}

// placesPanel is a root placing its panel at a height of its own, as the
// launcher's root places its springing panel.
type placesPanel struct {
	widget.Base
	panel *widget.Box
	h     int
}

func (p *placesPanel) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }
func (p *placesPanel) Arrange(r render.Rect) {
	p.ArrangeSelf(r)
	widget.SetParents(p, p.panel)
	widget.MeasureAsChild(p.panel, widget.Column, 300)
	p.panel.Arrange(render.Rect{X: 50, Y: 50, W: 300, H: p.h})
}
func (p *placesPanel) Paint(cv *render.Canvas)              { widget.PaintChild(cv, p.panel) }
func (p *placesPanel) Children() []widget.Widget            { return []widget.Widget{p.panel} }
func (p *placesPanel) HitTest(q widget.Point) widget.Widget { return p.HitLeaf(p, q) }
