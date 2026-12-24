package pagetext

import (
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
)

func line(text string, y float64) dochelper.Line {
	var l dochelper.Line
	for i, r := range []rune(text) {
		x := float64(10 * i)
		l.Chars = append(l.Chars, dochelper.Char{Rune: r, Box: dochelper.Box{X0: x, Y0: y, X1: x + 10, Y1: y + 10}})
	}
	return l
}

func TestFindMatchesWithoutCaseAndAcrossLines(t *testing.T) {
	p := New(dochelper.Text{Lines: []dochelper.Line{line("A needle in", 0), line("hay NEEDLE", 20)}})
	found := p.Find(" needle ")
	if len(found) != 2 || p.Text(found[0]) != "needle" || p.Text(found[1]) != "NEEDLE" {
		t.Fatalf("found %v", found)
	}
	if across := p.Find("in hay"); len(across) != 1 || p.Text(across[0]) != "in\nhay" {
		t.Errorf("a match across a line break is %v", across)
	}
	for _, none := range []string{"", "  ", "pin", "needles"} {
		if got := p.Find(none); len(got) != 0 {
			t.Errorf("%q found %v", none, got)
		}
	}
}

func TestTheCharacterAtAPointIsTheNearestOnItsLine(t *testing.T) {
	p := New(dochelper.Text{Lines: []dochelper.Line{line("ab", 0), line("cd", 20)}})
	for _, c := range []struct {
		x, y float64
		want int
	}{{5, 5, 0}, {15, 5, 1}, {500, 5, 1}, {-50, 25, 2}, {15, 1000, 3}} {
		if got := p.CharAt(c.x, c.y); got != c.want {
			t.Errorf("at %g, %g is character %d, want %d", c.x, c.y, got, c.want)
		}
	}
	if got := New(dochelper.Text{}).CharAt(0, 0); got != -1 {
		t.Errorf("a page with no text has character %d", got)
	}
}

func TestBoundsCoverTheSpanAndBetweenTakesEitherOrder(t *testing.T) {
	p := New(dochelper.Text{Lines: []dochelper.Line{line("ab", 0), line("cd", 20)}})
	if got, want := p.Bounds(Span{From: 1, To: 3}), (dochelper.Box{X0: 0, Y0: 0, X1: 20, Y1: 30}); got != want {
		t.Errorf("b and c lie in %+v, want %+v", got, want)
	}
	if Between(3, 1) != Between(1, 3) || Between(1, 3) != (Span{From: 1, To: 4}) {
		t.Errorf("between 3 and 1 is %v, between 1 and 3 %v", Between(3, 1), Between(1, 3))
	}
	if !(Span{From: 2, To: 2}).Empty() || Between(2, 2).Empty() {
		t.Error("a span of nothing is not empty, or one of a character is")
	}
}

func TestTheCursorIsAHandOverALinkAndABeamOverText(t *testing.T) {
	p := New(dochelper.Text{Lines: []dochelper.Line{line("ab", 0)}})
	links := []dochelper.Link{{Box: dochelper.Box{X0: 0, Y0: 0, X1: 10, Y1: 10}, Page: 2}}
	for _, c := range []struct {
		x, y float64
		want string
	}{{5, 5, xcursor.ShapePointer}, {15, 5, xcursor.ShapeText}, {50, 5, ""}, {15, 50, ""}} {
		if got := Cursor(p, links, c.x, c.y); got != c.want {
			t.Errorf("at %g, %g the cursor is %q, want %q", c.x, c.y, got, c.want)
		}
	}
	if l, ok := LinkAt(links, 5, 5); !ok || l.Page != 2 {
		t.Errorf("the link at 5, 5 is %+v, %v", l, ok)
	}
	if _, ok := LinkAt(links, 10, 5); ok {
		t.Error("a link's right edge is in it")
	}
}

func TestAGestureSelectsOnlyOnceItMovesPastTheSlop(t *testing.T) {
	var g Gesture
	if g.Drag(50, 50) {
		t.Fatal("a drag with nothing pressed selects")
	}
	g.Press(10, 10, 4)
	if g.Drag(10+DragSlopPx, 10-DragSlopPx) || g.Moved() {
		t.Error("a move within the slop selects")
	}
	if !g.Drag(10, 11+DragSlopPx) || !g.Moved() || g.Anchor() != 4 {
		t.Errorf("a move past the slop selects %v from %d", g.Moved(), g.Anchor())
	}
	g.Release()
	if g.Drag(100, 100) || !g.Moved() {
		t.Error("a released gesture still drags, or forgets it moved")
	}
	g.Press(0, 0, -1)
	if g.Drag(50, 50) || !g.Moved() {
		t.Error("a press off the text selects as it drags, or does not count as moved")
	}
}

func TestMarksPaintTheMatchesThenTheSelection(t *testing.T) {
	p := New(dochelper.Text{Lines: []dochelper.Line{line("abcd", 0)}})
	accent := render.RGBA(0, 0, 255, 255)
	m := Marks{Matches: []Span{{0, 1}, {2, 3}}, Current: 1, Selection: Span{3, 4}}
	var got []render.Color
	m.Each(p, accent, func(_ dochelper.Box, c render.Color) { got = append(got, c) })
	want := []render.Color{MatchColor, CurrentColor, SelectionColor(accent)}
	if len(got) != len(want) {
		t.Fatalf("marked %d boxes, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("box %d is marked %v, want %v", i, got[i], want[i])
		}
	}
	n := 0
	Marks{Current: -1}.Each(p, accent, func(dochelper.Box, render.Color) { n++ })
	if n != 0 {
		t.Errorf("no marks marked %d boxes", n)
	}
}

func TestMarksPaintWhereThePageShows(t *testing.T) {
	p := New(dochelper.Text{Lines: []dochelper.Line{line("ab", 0)}})
	const w, h = 40, 20
	data := make([]byte, render.Stride(w)*h)
	cv := render.NewScaled(data, render.Stride(w), w, h, render.DeviceScale{Num: 2, Denom: 1})
	Marks{Current: -1, Selection: Span{1, 2}}.Draw(cv, p, render.RGBA(0, 0, 255, 255), func(x, y float64) (float64, float64) { return x/2 + 5, y / 2 })
	painted := func(x, y int) bool { return data[y*render.Stride(w)+4*x+3] != 0 }
	if !painted(25, 5) || !painted(29, 9) {
		t.Error("the selected character's box, halved, shifted 5 to the right and doubled to device pixels, is not painted")
	}
	if painted(15, 5) || painted(30, 5) || painted(25, 10) {
		t.Error("a box outside the selected character's is painted")
	}
}

func TestMarksPaintWhereAMirroredPageShows(t *testing.T) {
	p := New(dochelper.Text{Lines: []dochelper.Line{line("ab", 0)}})
	const w, h = 40, 20
	data := make([]byte, render.Stride(w)*h)
	cv := render.New(data, render.Stride(w), w, h)
	Marks{Current: -1, Selection: Span{1, 2}}.Draw(cv, p, render.RGBA(0, 0, 255, 255), func(x, y float64) (float64, float64) { return w - x, h - y })
	painted := func(x, y int) bool { return data[y*render.Stride(w)+4*x+3] != 0 }
	b := p.Char(1).Box
	if !painted(w-int(b.X1), h-int(b.Y1)) || !painted(w-int(b.X0)-1, h-int(b.Y0)-1) {
		t.Errorf("the selected character's box %+v, turned half round, is not painted", b)
	}
	if painted(w-int(b.X0)+1, h-int(b.Y0)-1) {
		t.Error("a box outside the selected character's is painted")
	}
}
