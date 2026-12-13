package widget

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// rowVisits counts the visits made of a column's rows: shown those that
// ask whether a row shows, which a box's paint and hit test make of
// every child they walk, and nodes those that reach a row's node, which
// the damage walk makes of every child it walks.
type rowVisits struct{ shown, nodes int }

// visitedRow is a label counting the visits made of it.
type visitedRow struct {
	*Label
	visits *rowVisits
}

func (r *visitedRow) Visible() bool {
	r.visits.shown++
	return r.Label.Visible()
}

func (r *visitedRow) styleNode() *node {
	r.visits.nodes++
	return r.Label.styleNode()
}

// visitedColumn is a scroll over a column of n counted labels, laid out
// in an 800x600 view, and the counts of their visits.
func visitedColumn(t *testing.T, n int) (*Scroll, *Box, *rowVisits) {
	t.Helper()
	visits := new(rowVisits)
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	for i := range n {
		col.Append(&visitedRow{Label: NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0), visits: visits}, false)
	}
	sc := NewScroll(col)
	arrangeTree(t, sc, 800, 600)
	return sc, col, visits
}

// stepScroll scrolls sc a wheel step and lays it out again in its view.
func stepScroll(sc *Scroll) {
	sc.ScrollBy(0, 1)
	SizeWithin(sc, Size{W: 800, H: 600})
	sc.Arrange(render.Rect{W: 800, H: 600})
}

// paintSteps scrolls sc a wheel step at a time and paints what each
// step owes, region by region, returning the most visits one step's
// regions made and how many regions it painted then.
func paintSteps(sc *Scroll, visits *rowVisits, steps int) (most, regions int) {
	r := render.Rect{W: 800, H: 600}
	cv := render.New(make([]byte, render.Stride(r.W)*r.H), render.Stride(r.W), r.W, r.H)
	sc.Paint(cv)
	for range steps {
		stepScroll(sc)
		rects, _ := CollectDamage(sc)
		visits.shown = 0
		for _, d := range rects {
			prev := cv.PushClip(d)
			sc.Paint(cv)
			cv.PopClip(prev)
		}
		if visits.shown > most {
			most, regions = visits.shown, len(rects)
		}
	}
	return most, regions
}

// A scroll step over a long column visits the children its paint's clip
// meets, not the column (#522): a 2,000-row column's step walks about a
// view of rows for each region it repaints. A column whose children
// move on a layout motion paints in tree order, visiting every child.
func TestAScrollStepPaintsOnlyTheRowsItMeets(t *testing.T) {
	const rows = 2000
	sc, col, visits := visitedColumn(t, rows)
	rowH := col.child[0].w.(*visitedRow).Bounds().H
	most, regions := paintSteps(sc, visits, 20)
	if limit := max(regions, 1) * 2 * (600/rowH + 12); most == 0 || most > limit {
		t.Errorf("a wheel step's paint of %d regions made %d visits, want some and at most %d: a view of rows a region, not the %d rows", regions, most, limit, rows)
	}

	moving, movingCol, movingVisits := visitedColumn(t, rows)
	movingCol.child[rows/2].w.(*visitedRow).SetLayoutMotion(LayoutMotionSmooth)
	SizeWithin(moving, Size{W: 800, H: 600})
	moving.Arrange(render.Rect{W: 800, H: 600})
	CollectDamage(moving)
	if most, _ := paintSteps(moving, movingVisits, 1); most < rows {
		t.Errorf("a column with a moving child made %d visits a step, want every one of its %d rows walked", most, rows)
	}
}

// shiftVisits is how many times sc's column's moves visited its rows.
func shiftVisits(col *Box) int {
	n := 0
	for _, c := range col.child {
		n += nodeOf(c.w).shifts
	}
	return n
}

// A scroll step over a long column moves the rows meeting the view and
// leaves the rest lagging behind its move, not the column (#522): a
// 2,000-row column's step visits about a view of rows. Every row still
// reads where it stands, as a column laid out at that offset places it.
// A column whose children move on a layout motion visits every child.
func TestAScrollStepShiftsOnlyTheRowsItMeets(t *testing.T) {
	const rows = 2000
	sc, col, _ := visitedColumn(t, rows)
	rowH := col.child[0].w.(*visitedRow).Bounds().H
	limit := 2 * (600/rowH + 12)
	for i := range 40 {
		before := shiftVisits(col)
		stepScroll(sc)
		CollectDamage(sc)
		if got := shiftVisits(col) - before; got == 0 || got > limit {
			t.Fatalf("wheel step %d visited %d rows to move them, want some and at most %d: a view of rows, not the %d", i, got, limit, rows)
		}
	}
	_, y := sc.Offset()
	fresh, freshCol, _ := visitedColumn(t, rows)
	fresh.SetOffset(0, y)
	SizeWithin(fresh, Size{W: 800, H: 600})
	fresh.Arrange(render.Rect{W: 800, H: 600})
	for _, i := range []int{0, 10, 30, 31, 500, rows - 1} {
		if got, want := col.child[i].w.(*visitedRow).Bounds(), freshCol.child[i].w.(*visitedRow).Bounds(); got != want {
			t.Errorf("row %d reads %+v after the steps, want %+v as a column laid out at offset %d places it", i, got, want, y)
		}
	}

	moving, movingCol, _ := visitedColumn(t, rows)
	movingCol.child[rows/2].w.(*visitedRow).SetLayoutMotion(LayoutMotionSmooth)
	SizeWithin(moving, Size{W: 800, H: 600})
	moving.Arrange(render.Rect{W: 800, H: 600})
	CollectDamage(moving)
	before := shiftVisits(movingCol)
	stepScroll(moving)
	if got := shiftVisits(movingCol) - before; got < rows {
		t.Errorf("a column with a moving child visited %d rows to move them, want every one of its %d", got, rows)
	}
}

// movingColumn is visitedColumn with its middle row moving on a layout
// motion, which keeps the column painting, walking and hit-testing in
// tree order, every child visited.
func movingColumn(t *testing.T, n int) (*Scroll, *Box, *rowVisits) {
	t.Helper()
	sc, col, visits := visitedColumn(t, n)
	col.child[n/2].w.(*visitedRow).SetLayoutMotion(LayoutMotionSmooth)
	SizeWithin(sc, Size{W: 800, H: 600})
	sc.Arrange(render.Rect{W: 800, H: 600})
	CollectDamage(sc)
	return sc, col, visits
}

// collectVisits invalidates the row standing at the top of sc's view
// and returns how many visits reached a row's node while sc's damage
// was then collected.
func collectVisits(sc *Scroll, col *Box, visits *rowVisits) int {
	for _, c := range col.child {
		if r := c.w.(*visitedRow); r.Bounds().Contains(r.Bounds().X, 0) {
			r.Invalidate()
			break
		}
	}
	visits.nodes = 0
	CollectDamage(sc)
	return visits.nodes
}

// A damage collection over a long column visits the rows meeting the
// scroll's view, not the column (#572): after the arrange that laid the
// column out has had its one walk of every row, a 2,000-row column's
// collection visits about a view of rows, whether the rows out of the
// view are clean or every one of them owes a repaint. The walk after an
// arrange visits every row, any of which may owe the place it left, and
// so does every walk of a column whose children move on a layout
// motion.
func TestADamageWalkVisitsOnlyTheRowsItMeets(t *testing.T) {
	const rows = 2000
	sc, col, visits := visitedColumn(t, rows)
	rowH := col.child[0].w.(*visitedRow).Bounds().H
	limit := 8 * (600/rowH + 12)
	for i := range 20 {
		stepScroll(sc)
		if i%2 == 1 {
			for _, c := range col.child {
				c.w.(*visitedRow).Invalidate()
			}
		}
		if got := collectVisits(sc, col, visits); got == 0 || got > limit {
			t.Fatalf("collection %d visited rows %d times, want some and at most %d: a view of rows, not the %d", i, got, limit, rows)
		}
	}

	col.child[rows-1].w.(*visitedRow).SetText("the last row")
	SizeWithin(sc, Size{W: 800, H: 600})
	sc.Arrange(render.Rect{W: 800, H: 600})
	if got := collectVisits(sc, col, visits); got < rows {
		t.Errorf("the collection after a relayout visited rows %d times, want every one of the %d", got, rows)
	}
	stepScroll(sc)
	if got := collectVisits(sc, col, visits); got == 0 || got > limit {
		t.Errorf("the collection after the relayout's walk visited rows %d times, want some and at most %d", got, limit)
	}

	moving, movingCol, movingVisits := movingColumn(t, rows)
	stepScroll(moving)
	if got := collectVisits(moving, movingCol, movingVisits); got < rows {
		t.Errorf("a column with a moving child visited rows %d times in a collection, want every one of its %d", got, rows)
	}
}

// A row whose damage the walk skipped while out of the view still
// paints as it now reads once a scroll brings it in: every frame drawn
// from its damage and moves matches one painted whole.
func TestARowChangedOutOfViewPaintsWhenScrolledIn(t *testing.T) {
	const rows = 200
	sc, col, _ := visitedColumn(t, rows)
	far := col.child[rows/2].w.(*visitedRow)
	step := func() { sc.ScrollBy(0, 1) }
	movedFrames(t, sc, 800, 600, 120,
		step,
		func() { far.SetText("changed while out of view") },
		step,
		func() { far.Invalidate() },
		step,
		func() {
			_, y := sc.Offset()
			sc.SetOffset(0, y+far.Bounds().Y-300)
		},
	)
	if far.Bounds().Intersect(render.Rect{W: 800, H: 600}).Empty() {
		t.Fatalf("row %d stands at %+v after the scroll, want it in the view", rows/2, far.Bounds())
	}
}

// A relayout that carries rows out past the view still repaints the
// places they left in it (#572): the walk after the arrange visits the
// rows the view no longer meets, which owe them. A tall row shown at
// the top of a spaced column carries the bottom rows past the view's
// reach, and the spacing lands where they stood.
func TestARowCarriedOutOfViewRepaintsWhereItStood(t *testing.T) {
	face := entryFace(t)
	col := NewBox(Column, 20, 0)
	tall := NewSpacer(10, 200)
	tall.SetVisible(false)
	col.Append(tall, false)
	for i := range 200 {
		col.Append(NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0), false)
	}
	sc := NewScroll(col)
	arrangeTree(t, sc, 800, 600)
	movedFrames(t, sc, 800, 600, 120,
		func() { sc.ScrollBy(0, 1) },
		func() { tall.SetVisible(true) },
	)
}

// hitVisits hit-tests sc at p and returns the hit and how many rows the
// test asked whether they show.
func hitVisits(sc *Scroll, visits *rowVisits, p Point) (Widget, int) {
	visits.shown = 0
	hit := sc.HitTest(p)
	return hit, visits.shown
}

// A hit test over a long column visits the rows whose slots hold the
// point, not every row behind it (#572), and hits the row standing
// there, also while the rows a scroll left behind lag. A column whose
// children move on a layout motion tests every row behind the point.
func TestAHitTestVisitsOnlyTheRowsUnderIt(t *testing.T) {
	const rows = 2000
	sc, col, visits := visitedColumn(t, rows)
	for range 30 {
		stepScroll(sc)
	}
	CollectDamage(sc)
	x := col.Bounds().X + col.Bounds().W/2
	for _, y := range []int{1, 300, 599} {
		hit, got := hitVisits(sc, visits, Point{X: x, Y: y})
		want := slices.IndexFunc(col.child, func(c *childEntry) bool { return c.w.(*visitedRow).Bounds().Contains(x, y) })
		if want < 0 || hit != col.child[want].w.(*visitedRow).Label {
			t.Fatalf("the hit at y %d is %T, want row %d, standing there", y, hit, want)
		}
		if got == 0 || got > 4 {
			t.Errorf("the hit at y %d visited %d rows, want the few whose ink reaches it, not the %d", y, got, rows)
		}
	}

	moving, movingCol, movingVisits := movingColumn(t, rows)
	x = movingCol.Bounds().X + movingCol.Bounds().W/2
	if _, got := hitVisits(moving, movingVisits, Point{X: x, Y: 1}); got < rows {
		t.Errorf("a column with a moving child visited %d rows in a hit test at its top, want every one of its %d behind the point", got, rows)
	}
}
