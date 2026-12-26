package htmlview

import (
	"bytes"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xcursor"
)

const (
	paintHoverAllocs    = 192
	layoutHoverAllocs   = 256
	recolourHoverAllocs = 320
)

var hoverRules = []struct {
	name, rule string
	laysOut    bool
	recolours  bool
}{
	{"color", "color:#c00", false, true},
	{"background-color", "background-color:#ff0", false, true},
	{"text-decoration-color", "text-decoration:underline;text-decoration-color:#00f", false, false},
	{"outline", "outline:2px solid #0a0", false, false},
	{"box-shadow", "box-shadow:3px 3px #000", false, false},
	{"font-weight", "font-weight:700", true, false},
	{"padding", "padding:0 12px", true, false},
	{"display", "display:inline-block;width:80px", true, false},
}

func hoverPage(rule string) string {
	return `<html><head><style>body{margin:0;font:16px sans-serif;color:#222}` + rule + `</style></head><body><p style="margin:8px">Some text <a id="l" href="#">a link to hover</a> and more text after it.</p></body></html>`
}

func linkCentre(t *testing.T, d *Document) (float64, float64) {
	t.Helper()
	xs, ys := linkPoints(t, d)
	return xs[0], ys[0]
}

func TestAHoverRestylesInPaintOnlyWhatItsPaintPropertiesChangeAndMatchesAFreshLayout(t *testing.T) {
	at := Viewport{Width: 400, DPR: 2}
	for _, c := range hoverRules {
		t.Run(c.name, func(t *testing.T) {
			d := prepare(t, hoverPage("#l:hover{"+c.rule+"}"), nil, at)
			if _, err := d.Tile(0); err != nil {
				t.Fatal(err)
			}
			x, y := linkCentre(t, d)
			before := d.page.LayoutCount()
			_, shown, err := d.Hover(x, y)
			if err != nil {
				t.Fatal(err)
			}
			if !shown {
				t.Fatal("hovering the link changed nothing that shows")
			}
			hovered, err := d.Tile(0)
			if err != nil {
				t.Fatal(err)
			}
			if laidOut := d.page.LayoutCount() != before; laidOut != c.laysOut {
				t.Errorf("hovering to %s laid the page out %v, want %v", c.rule, laidOut, c.laysOut)
			}
			fresh, err := prepare(t, hoverPage("#l{"+c.rule+"}"), nil, at).Tile(0)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(hovered.Pix, fresh.Pix) {
				t.Errorf("the link hovered to %s draws otherwise than a page laid out with it", c.rule)
			}
		})
	}
}

func TestAHoverAllocatesWithinTheBudgetOfWhatItChanges(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	at := Viewport{Width: 400, DPR: 2}
	for _, c := range hoverRules {
		t.Run(c.name, func(t *testing.T) {
			d := prepare(t, hoverPage("#l:hover{"+c.rule+"}"), nil, at)
			drawnTile(t, d)
			x, y := linkCentre(t, d)
			ys := [2]float64{y, y + 200}
			i := 0
			n := testbuild.AllocsPerRun(10, func() {
				i++
				if _, _, err := d.Hover(x, ys[i%2]); err != nil {
					t.Fatal(err)
				}
			})
			budget := paintHoverAllocs
			switch {
			case c.laysOut:
				budget = layoutHoverAllocs
			case c.recolours:
				budget = recolourHoverAllocs
			}
			if n > float64(budget) {
				t.Errorf("hovering on and off to %s allocates %v times, past its budget of %d", c.rule, n, budget)
			}
		})
	}
}

func TestAMoveOfThePointerMakesOneHitTest(t *testing.T) {
	d := prepare(t, hoverPage("#l:hover{color:#c00}"), nil, Viewport{Width: 400, DPR: 1})
	x, y := linkCentre(t, d)
	for _, move := range []struct {
		name     string
		x, y     float64
		shape    string
		restyles bool
	}{
		{"onto text", 12, y, xcursor.ShapeText, false},
		{"along it", 14, y, xcursor.ShapeText, false},
		{"onto the link", x, y, xcursor.ShapePointer, true},
		{"along the link", x + 1, y, xcursor.ShapePointer, false},
		{"off all text", 390, d.Height() - 1, "", true},
	} {
		before := d.page.HitTestCount()
		shape, shown, err := d.Hover(move.x, move.y)
		if err != nil {
			t.Fatal(err)
		}
		if n := d.page.HitTestCount() - before; n != 1 {
			t.Errorf("a move %s makes %d hit tests", move.name, n)
		}
		if shape != move.shape || shown != move.restyles {
			t.Errorf("a move %s takes the shape %q and shows a change %v, want %q and %v", move.name, shape, shown, move.shape, move.restyles)
		}
	}
}
