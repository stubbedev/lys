package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
)

// sweepGrid is a grid of three columns of 40x20 cells, 10 px between them and
// between lines, holding n items in a view 60 px tall.
func sweepGrid(t *testing.T, n int) (*GridView, *Router) {
	t.Helper()
	loadCSS(t, `gridview { background-color: #000000; } gridview > child:selected { background-color: #000000; }`)
	g := NewGridView[Widget](newCountingModel(n), 40, 20)
	g.SetMinColumns(3)
	g.SetMaxColumns(3)
	g.SetColumnSpacing(10)
	g.SetRowSpacing(10)
	g.SetSelectionMode(SelectionMultiple)
	g.SetModifierClicks(true)
	SizeWithin(g, Size{W: 140, H: 60})
	g.Arrange(render.Rect{W: 140, H: 60})
	return g, &Router{Root: g}
}

func sweepShot(g *GridView) []byte {
	const w, h = 140, 60
	data := make([]byte, render.Stride(w)*h)
	g.Paint(render.New(data, render.Stride(w), w, h))
	return data
}

// A drag draws the rectangle from the press to the pointer, and takes it off
// as the button comes up.
func TestADragDrawsItsRubberBand(t *testing.T) {
	g, r := sweepGrid(t, 6)
	ink := func(x, y int) render.Color { return pxAt(sweepShot(g), 140, x, y) }
	bare := ink(45, 15)
	r.Press(evdev.BTNLeft, Point{X: 45, Y: 10}, 0, NoInputTime)
	r.Move(Point{X: 47, Y: 11})
	if got := ink(46, 10); got != bare {
		t.Errorf("a two pixel move already drew a band: %v", got)
	}
	CollectDamage(g)
	r.Move(Point{X: 95, Y: 25})
	inside, edge := ink(47, 15), ink(60, 10)
	if inside == bare || edge == bare || inside == edge {
		t.Errorf("inside %v and edge %v of the band over %v, want a fill and a stronger border", inside, edge, bare)
	}
	if got := ink(43, 15); got != bare {
		t.Errorf("left of the band painted %v, want %v", got, bare)
	}
	if rects, _ := CollectDamage(g); render.UnionAll(rects).Intersect(render.Rect{X: 45, Y: 10, W: 51, H: 16}) != (render.Rect{X: 45, Y: 10, W: 51, H: 16}) {
		t.Errorf("the drag damaged %v, want the band", rects)
	}
	r.Release(evdev.BTNLeft, Point{X: 95, Y: 25}, NoInputTime)
	if rects, _ := CollectDamage(g); len(rects) == 0 {
		t.Error("the release owes no repaint for the band it took off")
	}
	if got := ink(47, 15); got != bare {
		t.Errorf("the band stayed after the release: %v", got)
	}
}

func TestAStylesheetColorsTheRubberBand(t *testing.T) {
	g, r := sweepGrid(t, 6)
	loadCSS(t, `gridview { background-color: #000000; } rubberband { background-color: #112233; border: 2px solid #445566; border-radius: 0; }`)
	r.Press(evdev.BTNLeft, Point{X: 45, Y: 10}, 0, NoInputTime)
	r.Move(Point{X: 95, Y: 40})
	shot := sweepShot(g)
	if got := pxAt(shot, 140, 48, 25); got != render.RGB(0x11, 0x22, 0x33) {
		t.Errorf("inside painted %v", got)
	}
	if got := pxAt(shot, 140, 46, 25); got != render.RGB(0x44, 0x55, 0x66) {
		t.Errorf("border painted %v", got)
	}
}

// The items selected are the ones the rectangle touches, whatever their order
// in the model.
func TestARubberBandSelectsWhatItTouches(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to Point
		mods     Mods
		before   []int
		want     []int
	}{
		{name: "two columns of two lines", from: Point{X: 45, Y: 5}, to: Point{X: 100, Y: 35}, want: []int{1, 2, 4, 5}},
		{name: "backwards", from: Point{X: 100, Y: 35}, to: Point{X: 45, Y: 5}, want: []int{1, 2, 4, 5}},
		{name: "one column from an item", from: Point{X: 10, Y: 10}, to: Point{X: 30, Y: 35}, want: []int{0, 3}},
		{name: "inside a gap", from: Point{X: 43, Y: 5}, to: Point{X: 47, Y: 45}, before: []int{0}, want: nil},
		{name: "ctrl adds", from: Point{X: 45, Y: 5}, to: Point{X: 60, Y: 15}, mods: ModCtrl, before: []int{3}, want: []int{1, 3}},
		{name: "shift adds", from: Point{X: 45, Y: 5}, to: Point{X: 60, Y: 15}, mods: ModShift, before: []int{3}, want: []int{1, 3}},
		{name: "a plain one replaces", from: Point{X: 45, Y: 5}, to: Point{X: 60, Y: 15}, before: []int{3}, want: []int{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, r := sweepGrid(t, 6)
			g.SelectRows(tc.before...)
			r.Press(evdev.BTNLeft, tc.from, tc.mods, NoInputTime)
			r.Move(tc.to)
			selEquals(t, &g.List, tc.want...)
			r.Release(evdev.BTNLeft, tc.to, NoInputTime)
			selEquals(t, &g.List, tc.want...)
		})
	}
}

// A band drawn back lets go of what it no longer touches, and one that began
// on a selected item with ctrl held keeps that item.
func TestARubberBandLetsGoAsItShrinks(t *testing.T) {
	g, r := sweepGrid(t, 6)
	r.Press(evdev.BTNLeft, Point{X: 45, Y: 5}, 0, NoInputTime)
	r.Move(Point{X: 100, Y: 35})
	r.Move(Point{X: 60, Y: 15})
	selEquals(t, &g.List, 1)
	r.Move(Point{X: 46, Y: 6})
	selEquals(t, &g.List)
}

// The wheel turned mid-drag scrolls the items under a band whose corner stays
// on them.
func TestARubberBandHoldsItsCornerAsTheListScrolls(t *testing.T) {
	g, r := sweepGrid(t, 30)
	r.Press(evdev.BTNLeft, Point{X: 45, Y: 5}, 0, NoInputTime)
	r.Move(Point{X: 60, Y: 30})
	selEquals(t, &g.List, 1, 4)
	before := g.offY
	g.ScrollBy(0, 1)
	if g.offY == before {
		t.Fatal("the wheel did not scroll")
	}
	if got, want := g.sweepRect().Y, 5-g.offY; got != want {
		t.Errorf("the band starts at %d after the scroll, want %d", got, want)
	}
	if !g.isSelected(1) || g.isSelected(0) || g.isSelected(2) {
		t.Errorf("selected %v, want the middle column from the first line on", g.Selection())
	}
}

// The keys go on from the item the band reached last.
func TestKeysGoOnFromARubberBand(t *testing.T) {
	g, r := sweepGrid(t, 9)
	r.Press(evdev.BTNLeft, Point{X: 5, Y: 5}, 0, NoInputTime)
	r.Move(Point{X: 20, Y: 35})
	r.Release(evdev.BTNLeft, Point{X: 20, Y: 35}, NoInputTime)
	selEquals(t, &g.List, 0, 3)
	g.KeyAction(KeyRight, 0)
	selEquals(t, &g.List, 4)
}
