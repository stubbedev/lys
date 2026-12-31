package filebrowser

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// dividerShade is what a divider's line paints with the pointer in one
// place.
type dividerShade struct {
	pointer string
	shade   render.Color
}

// dividerShades lays root out and paints it with the pointer away from
// d's divider, on it, pressing it, and beside its hit zone after the
// release, and returns what the divider's line paints each time.
func dividerShades(t *testing.T, root widget.Widget, d *widget.Paned) []dividerShade {
	t.Helper()
	lay(root, defaultW, defaultH)
	b := d.Bounds()
	on := widget.Point{X: b.X + d.Position(), Y: b.Y + b.H/2}
	if hit := root.HitTest(on); hit != widget.Widget(d) {
		t.Fatalf("the divider's line at %v hits %T, want the divider", on, hit)
	}
	beside := on
	for root.HitTest(beside) == widget.Widget(d) {
		beside.X++
	}
	if beside.X >= b.X+b.W {
		t.Fatalf("the divider's hit zone runs to the edge of its panes %v", b)
	}
	shade := func() render.Color { return painted(root, defaultW, defaultH)(on.X, on.Y) }
	r := &widget.Router{Root: root}
	shades := []dividerShade{{"away", shade()}}
	r.Move(on)
	shades = append(shades, dividerShade{"on it", shade()})
	r.Press(evdev.BTNLeft, on, 0, widget.NoInputTime)
	shades = append(shades, dividerShade{"pressing it", shade()})
	r.Release(evdev.BTNLeft, on, widget.NoInputTime)
	r.Move(beside)
	return append(shades, dividerShade{"beside its hit zone", shade()})
}

// The divider beside the sidebar and the one beside the preview pane
// paint as the divider of any other window does: at rest, under the
// pointer and while pressed, and at rest again with the pointer beside
// the hit zone.
func TestTheDividersPaintAsEveryDividerDoes(t *testing.T) {
	hs := newHarness(t, "")
	hs.open(t, openFile)
	hs.do(func() { hs.c.togglePreview(true) })
	var want []dividerShade
	hs.run(func() {
		plain := widget.NewPaned(widget.Row, widget.NewBox(widget.Row, 0, 0), widget.NewBox(widget.Row, 0, 0))
		plain.SetPosition(defaultW / 2)
		root := widget.NewBox(widget.Row, 0, 0)
		root.AttachStylesheet(hs.theme.Sheet)
		root.Append(plain, true)
		want = dividerShades(t, root, plain)
	})
	rest, hovered, pressed, beside := want[0].shade, want[1].shade, want[2].shade, want[3].shade
	if rest == hovered || rest == pressed || hovered == pressed || beside != rest {
		t.Fatalf("a plain divider paints %v, want three shades and the first again", want)
	}
	for _, tc := range []struct {
		name    string
		divider *widget.Paned
	}{
		{"sidebar", hs.c.ui.body},
		{"preview pane", hs.c.ui.panes},
	} {
		var got []dividerShade
		hs.run(func() { got = dividerShades(t, hs.cfg.Root, tc.divider) })
		for i, g := range got {
			if g != want[i] {
				t.Errorf("the %s's divider with the pointer %s paints %#08x, want a plain divider's %#08x", tc.name, g.pointer, uint32(g.shade), uint32(want[i].shade))
			}
		}
	}
}
