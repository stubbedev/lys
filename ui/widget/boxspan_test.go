package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// visitedRow is a label counting the visits that ask whether it shows,
// which a box's paint makes of every child it walks.
type visitedRow struct {
	*Label
	visits *int
}

func (r *visitedRow) Visible() bool {
	*r.visits++
	return r.Label.Visible()
}

// visitedColumn is a scroll over a column of n counted labels, laid out
// in an 800x600 view, and the count of their visits.
func visitedColumn(t *testing.T, n int) (*Scroll, *Box, *int) {
	t.Helper()
	visits := new(int)
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	for i := range n {
		col.Append(&visitedRow{Label: NewLabel(face, 14, fmt.Sprintf("row %d", i), 0), visits: visits}, false)
	}
	sc := NewScroll(col)
	arrangeTree(t, sc, 800, 600)
	return sc, col, visits
}

// paintSteps scrolls sc a wheel step at a time and paints what each
// step owes, region by region, returning the most visits one step's
// regions made and how many regions it painted then.
func paintSteps(sc *Scroll, visits *int, steps int) (most, regions int) {
	r := render.Rect{W: 800, H: 600}
	cv := render.New(make([]byte, render.Stride(r.W)*r.H), render.Stride(r.W), r.W, r.H)
	sc.Paint(cv)
	for range steps {
		sc.ScrollBy(0, 1)
		SizeWithin(sc, Size{W: r.W, H: r.H})
		sc.Arrange(r)
		rects, _ := CollectDamage(sc)
		*visits = 0
		for _, d := range rects {
			prev := cv.PushClip(d)
			sc.Paint(cv)
			cv.PopClip(prev)
		}
		if *visits > most {
			most, regions = *visits, len(rects)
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
