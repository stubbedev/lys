package widget

import (
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

const lazyW, lazyH = 800, 600

// lazyPage is a scroll over a column of n rows, each a box holding a
// label, the column lazy when lazy is set, hosted on a pinned clock
// unless unhosted.
type lazyPage struct {
	clock *animClock
	sc    *Scroll
	col   *Box
	rows  []*Box
}

func newLazyPage(t *testing.T, n int, lazy, hosted bool) *lazyPage {
	t.Helper()
	return newLazyPageIn(t, n, lazy, hosted, func(col *Box) Widget { return col })
}

// newLazyPageIn is newLazyPage with the column inside the content in
// makes of it, the scroll's content.
func newLazyPageIn(t *testing.T, n int, lazy, hosted bool, in func(col *Box) Widget) *lazyPage {
	t.Helper()
	face := entryFace(t)
	p := &lazyPage{col: NewBox(Column, 4, 0)}
	p.col.SetLazy(lazy)
	p.sc = NewScroll(in(p.col))
	p.sc.VerticalOnly = true
	if hosted {
		p.clock = pinAnimClock(t)
		p.clock.host(t, p.sc)
	}
	p.layout()
	for i := range n {
		row := NewBox(Row, 0, 2)
		row.Append(NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0), true)
		p.col.Append(row, false)
		p.rows = append(p.rows, row)
	}
	p.layout()
	return p
}

// layout lays the page out as a window's frame does, until no layout is
// pending.
func (p *lazyPage) layout() {
	for range 4 {
		SizeWithin(p.sc, Size{W: lazyW, H: lazyH})
		p.sc.Arrange(render.Rect{W: lazyW, H: lazyH})
		if !LayoutPending(p.sc) {
			break
		}
	}
	if p.clock != nil {
		AttachAnimations(p.clock.clock)
	}
	CollectDamage(p.sc)
}

// settle draws frames while the clock runs, at most limit, and reports
// how many it drew.
func (p *lazyPage) settle(t *testing.T, limit int) int {
	t.Helper()
	for i := range limit {
		if !p.clock.active() {
			return i
		}
		p.clock.tick(p.clock.now().Add(time.Second / 60))
		p.layout()
	}
	t.Fatalf("the page still lays out after %d frames", limit)
	return limit
}

// laid counts the rows arranged, and the styles computed inside those
// not arranged.
func (p *lazyPage) laid() (rows, styledHeld int) {
	for _, r := range p.rows {
		if ArrangeCount(r) > 0 {
			rows++
			continue
		}
		styledHeld += RestyleCount(r.child[0].w)
	}
	return rows, styledHeld
}

// A lazy column in a scroll lays out, at its first layout, the rows from
// its top through the view and scrollOverscan past it, the rest neither
// styled nor arranged, its extent their estimate; the frames after lay
// out a view each, from the top, the rows already laid out not moving,
// until the extent is exact (#523).
func TestALazyColumnLaysOutTheViewFirstAndTheRestOnTheFramesAfter(t *testing.T) {
	const n = 400
	p := newLazyPage(t, n, true, true)
	rowH := p.rows[0].Bounds().H
	pitch := rowH + 4
	rows, styled := p.laid()
	if least, most := lazyH/pitch, (lazyH+scrollOverscan)/pitch+2; rows < least || rows > most {
		t.Errorf("the first layout laid out %d of %d rows, want the %d to %d from the top through the view", rows, n, least, most)
	}
	if styled != 0 {
		t.Errorf("the rows held back styled %d widgets, want none", styled)
	}
	whole := n*pitch - 4
	if got := p.sc.AxisRange(Column).Total; got < whole-pitch || got > whole+pitch {
		t.Errorf("the extent stands at %d while rows are held back, want near the %d they take", got, whole)
	}
	shown := make([]render.Rect, rows)
	for i := range shown {
		shown[i] = p.rows[i].Bounds()
	}
	frames := p.settle(t, 100)
	if most := whole/lazyH + 3; frames > most {
		t.Errorf("the held rows took %d frames to lay out, want a view a frame, at most %d", frames, most)
	}
	if rows, _ := p.laid(); rows != n {
		t.Errorf("%d of %d rows laid out once the frames ran, want all", rows, n)
	}
	for i, b := range shown {
		if got := p.rows[i].Bounds(); got != b {
			t.Errorf("row %d moved from %+v to %+v as the rows below it were laid out", i, b, got)
		}
	}
	if got := p.sc.AxisRange(Column).Total; got != whole {
		t.Errorf("the extent is %d once every row is laid out, want %d", got, whole)
	}
	if last := p.rows[n-1].Bounds(); last.Y != p.rows[0].Bounds().Y+(n-1)*pitch {
		t.Errorf("the last row stands at %+v, want %d rows of %d px below the first", last, n-1, pitch)
	}
}

// A lazy column below other content reaches as far down the view as
// its scroll does, measured from the scroll's top, through every column
// around it, lazy or not: the content above it takes that much of the
// view, and content filling the view and scrollOverscan leaves the
// column only its first row (#577).
func TestANestedLazyColumnReachesTheViewFromTheScrollsTop(t *testing.T) {
	const n = 400
	for _, tc := range []struct {
		name         string
		above        int
		lazyAncestor bool
	}{
		{name: "under a column", above: lazyH / 2},
		{name: "under a lazy column", above: lazyH / 2, lazyAncestor: true},
		{name: "below the view", above: lazyH + scrollOverscan},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newLazyPageIn(t, n, true, true, func(col *Box) Widget {
				outer := NewBox(Column, 0, 0)
				outer.SetLazy(tc.lazyAncestor)
				inner := NewBox(Column, 0, 0)
				inner.Append(NewSpacer(10, tc.above), false)
				inner.Append(col, false)
				outer.Append(inner, false)
				return outer
			})
			pitch := p.rows[0].Bounds().H + 4
			left := max(0, lazyH+scrollOverscan-tc.above)
			rows, _ := p.laid()
			if least, most := max(1, left/pitch), left/pitch+2; rows < least || rows > most {
				t.Errorf("the first layout laid out %d of %d rows below %d px, want the %d to %d the view's rest reaches", rows, n, tc.above, least, most)
			}
			shown := p.rows[0].Bounds()
			p.settle(t, 100)
			if rows, _ := p.laid(); rows != n {
				t.Errorf("%d of %d rows laid out once the frames ran, want all", rows, n)
			}
			if got := p.rows[0].Bounds(); got != shown {
				t.Errorf("the first row moved from %+v to %+v as the rows below it were laid out", shown, got)
			}
		})
	}
}

// A column laid out whole holds no row back: one not lazy, a lazy one
// in a tree no clock hosts, which runs no frames after, and one in a
// scroll asking for its content's height.
func TestALazyColumnLaysOutWholeWhereItCannotHoldBack(t *testing.T) {
	const n = 200
	for _, tc := range []struct {
		name         string
		lazy, hosted bool
		natural      bool
	}{
		{name: "not lazy", hosted: true},
		{name: "unhosted", lazy: true},
		{name: "natural height", lazy: true, hosted: true, natural: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newLazyPage(t, n, tc.lazy, tc.hosted)
			if tc.natural {
				p.sc.PropagateNaturalHeight = true
				p.sc.InvalidateLayout()
				p.layout()
			}
			if rows, _ := p.laid(); rows != n {
				t.Errorf("the first layout laid out %d of %d rows, want all", rows, n)
			}
		})
	}
}

// Scrolling past the rows laid out lays out every row from the top
// through the new view in that frame, so what the view shows has its
// place; the rows above it never stand at an estimate.
func TestScrollingPastTheLaidRowsLaysThemOutAtOnce(t *testing.T) {
	const n = 400
	p := newLazyPage(t, n, true, true)
	p.sc.SetOffset(0, 5*lazyH)
	p.layout()
	view := p.sc.Bounds()
	met := 0
	for i, r := range p.rows {
		b := r.Bounds()
		if b.Intersect(view).Empty() {
			continue
		}
		met++
		if ArrangeCount(r) == 0 {
			t.Errorf("row %d in the view is not laid out", i)
		}
	}
	if met == 0 {
		t.Fatal("no row meets the view scrolled down")
	}
	for i, r := range p.rows {
		if r.Bounds().Y >= view.Y {
			break
		}
		if ArrangeCount(r) == 0 {
			t.Fatalf("row %d above the view is held back", i)
		}
	}
}

// Revealing a row held back lays it out and every row before it with
// the next layout, then scrolls it into view; a row laid out reveals at
// once.
func TestRevealingAHeldRowLaysItOutThenScrollsToIt(t *testing.T) {
	const n = 400
	p := newLazyPage(t, n, true, true)
	target := p.rows[300]
	if !target.Bounds().Empty() {
		t.Fatalf("row 300 has bounds %+v at the first layout, want it held back", target.Bounds())
	}
	RevealRect(target, target.Bounds())
	p.layout()
	b, view := target.Bounds(), p.sc.Bounds()
	if b.Empty() || b.Y < view.Y || b.Y+b.H > view.Y+view.H {
		t.Errorf("the revealed row stands at %+v, want it inside the view %+v", b, view)
	}
	for i := range 300 {
		if ArrangeCount(p.rows[i]) == 0 {
			t.Fatalf("row %d before the revealed one is held back", i)
		}
	}

	shown := p.rows[1]
	_, before := p.sc.Offset()
	RevealRect(shown, shown.Bounds())
	if _, after := p.sc.Offset(); after == before {
		t.Error("revealing a row laid out above the view did not scroll at once")
	}
}

// A row held back paints nothing and takes no hit: it has no place yet.
func TestAHeldRowPaintsNothingAndTakesNoHit(t *testing.T) {
	p := newLazyPage(t, 400, true, true)
	held := p.rows[399]
	if !heldBack(held) {
		t.Fatal("the last row is not held back at the first layout")
	}
	cv := render.New(make([]byte, render.Stride(lazyW)*lazyH), render.Stride(lazyW), lazyW, lazyH)
	p.sc.Paint(cv)
	if got := RestyleCount(held.child[0].w); got != 0 {
		t.Errorf("painting the page styled the held row's label %d times, want never", got)
	}
	if hit := p.sc.HitTest(Point{X: 10, Y: 10}); hit == nil {
		t.Error("a point on the first row hit nothing")
	}
	if p.col.HitTest(Point{X: 10, Y: 1 << 20}) == held {
		t.Error("a point far down the column hit the held row")
	}
}
