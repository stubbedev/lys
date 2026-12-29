package widget

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// passage is a row whose height is its area over the width it gets, as a
// wrapped text's is.
type passage struct {
	node
	area int
}

func (p *passage) Measure(axis Axis, forSize int) Sizes {
	if s, ok := p.measureHit(axis, forSize); ok {
		return s
	}
	px := 40
	if axis == Column {
		px = p.tall(forSize)
	}
	return p.measureStore(axis, forSize, FixedSizes(px))
}

func (p *passage) tall(w int) int { return (p.area + w - 1) / max(1, w) }

func (*passage) Paint(*render.Canvas) {}

func (p *passage) HitTest(at Point) Widget { return p.HitLeaf(p, at) }

func (p *passage) grow(area int) {
	p.area = area
	p.InvalidateLayout()
}

// passages is a model of passages, building each row's widget as it is
// asked for.
type passages struct {
	areas []int
	made  int
}

func (m *passages) Len() int { return len(m.areas) }

func (m *passages) Row(i int) *passage {
	m.made++
	return &passage{area: m.areas[i]}
}

const (
	variedW = 100
	variedH = 300
)

// variedRows is n passages from minPx to maxPx tall at variedW, the same
// ones each time.
func variedRows(n, minPx, maxPx int) *passages {
	rng := rand.New(rand.NewPCG(7, 1147))
	m := &passages{areas: make([]int, n)}
	for i := range m.areas {
		m.areas[i] = variedW * (minPx + rng.IntN(maxPx-minPx+1))
	}
	return m
}

// variedList is a list over m whose rows vary, laid out in a view
// variedW by variedH.
func variedList(t testing.TB, m *passages) *List {
	t.Helper()
	l := NewList(m, 0)
	l.SetVariedHeights(true)
	layUntilSettled(t, l, variedW, variedH)
	return l
}

// layUntilSettled lays root out as a host does, again while a layout is
// pending, and returns how many layouts that took.
func layUntilSettled(t testing.TB, root Widget, w, h int) int {
	t.Helper()
	for pass := 1; pass <= 4; pass++ {
		SizeWithin(root, Size{W: w, H: h})
		root.Arrange(render.Rect{W: w, H: h})
		if !LayoutPending(root) {
			return pass
		}
	}
	t.Fatal("the layout never settled")
	return 0
}

// places is where each realized row stands, by its index.
func places(l *List) map[int]render.Rect {
	out := map[int]render.Rect{}
	for _, r := range l.realized() {
		out[r.idx] = r.Bounds()
	}
	return out
}

// checkView fails unless the realized rows fill the view without a gap,
// each as tall as it asks to be, and no other is realized.
func checkView(t *testing.T, l *List, after string) {
	t.Helper()
	rows := l.realized()
	if len(rows) == 0 {
		if l.model.len() > 0 {
			t.Fatalf("after %s: no row in view of %d", after, l.model.len())
		}
		return
	}
	end := l.scrollMax()
	if l.offY < 0 || l.offY > end {
		t.Fatalf("after %s: offset %d outside 0..%d", after, l.offY, end)
	}
	y := rows[0].Bounds().Y
	if y > l.view.Y || y+rows[0].Bounds().H <= l.view.Y {
		t.Fatalf("after %s: the first row realized, %d, stands at %d and not under the top edge", after, rows[0].idx, y)
	}
	for k, r := range rows {
		b := r.Bounds()
		if r.idx != rows[0].idx+k || b.Y != y || b.H != r.tall(b.W) {
			t.Fatalf("after %s: row %d at %+v, want row %d at %d, %d tall", after, r.idx, b, rows[0].idx+k, y, r.tall(b.W))
		}
		if b.Y >= l.view.Y+l.view.H {
			t.Fatalf("after %s: row %d at %d is realized below the view", after, r.idx, b.Y)
		}
		y += b.H
	}
	last := rows[len(rows)-1].idx
	if y < l.view.Y+l.view.H && last != l.model.len()-1 {
		t.Fatalf("after %s: the rows end at %d with row %d, short of the view", after, y, last)
	}
}

func TestAVariedListHoldsOnlyTheRowsAroundItsView(t *testing.T) {
	m := variedRows(10_000, 20, 90)
	l := variedList(t, m)
	most := variedH/20 + 2
	if m.made > most {
		t.Errorf("the first layout built %d rows, want at most the %d that fit", m.made, most)
	}
	for _, y := range []int{0, 40, 5_000, 5_100, 250_000, 249_800, 1 << 30, 0} {
		l.setOffset(y)
		layUntilSettled(t, l, variedW, variedH)
		checkView(t, l, fmt.Sprintf("scrolling to %d", y))
		if held := len(l.rows) + len(l.parked); held > 3*most {
			t.Errorf("at offset %d the list holds %d rows, want at most a view and its margins, %d", y, held, 3*most)
		}
	}
	held := 0
	for _, b := range l.heights.blocks {
		held += len(b.heights)
	}
	if held > 10*heightBlockLines {
		t.Errorf("the list keeps %d heights after showing a few places", held)
	}
}

// An even list keeps no height for any row.
func TestAnEvenListKeepsNoHeights(t *testing.T) {
	l := NewList(variedRows(10_000, 20, 90), 24)
	layUntilSettled(t, l, variedW, variedH)
	if l.heights != nil {
		t.Fatal("an even list keeps heights")
	}
	for _, r := range l.realized() {
		if r.Bounds().H != 24 {
			t.Errorf("row %d of an even list is %d tall, want 24", r.idx, r.Bounds().H)
		}
	}
	l.SetVariedHeights(true)
	layUntilSettled(t, l, variedW, variedH)
	checkView(t, l, "varying the heights")
	l.SetVariedHeights(false)
	layUntilSettled(t, l, variedW, variedH)
	if b := l.rows[1].Bounds(); b.Y != 24 || b.H != 24 {
		t.Errorf("row 1 at %+v with the heights even again, want 24 tall at 24", b)
	}
}

func TestASettledVariedListStepAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	l := variedList(t, variedRows(10_000, 20, 90))
	var damage DamageCollector
	y, by := l.offY, 24
	step := func() {
		y, by = y+by, -by
		l.setOffset(y)
		l.Arrange(render.Rect{W: variedW, H: variedH})
		damage.CollectFrame(l)
	}
	for range 20 {
		step()
	}
	if allocs := testbuild.AllocsPerRun(100, step); allocs != 0 {
		t.Errorf("a step of a settled varied list allocates %v times, want 0", allocs)
	}
}

// forgetful is a row that keeps no answer to a measure and counts how
// often one was asked.
type forgetful struct {
	passage
	asked *int
}

func (f *forgetful) Measure(_ Axis, forSize int) Sizes {
	*f.asked++
	return FixedSizes(f.tall(forSize))
}

type forgetfulRows struct {
	*passages
	asked int
}

func (m *forgetfulRows) Row(i int) *forgetful {
	return &forgetful{area: m.areas[i], asked: &m.asked}
}

// A row is measured once for its width, however often its list is
// scrolled over it, and again once it changed.
func TestAVariedListMeasuresARowOnceAtItsWidth(t *testing.T) {
	m := &forgetfulRows{passages: variedRows(1_000, 20, 90)}
	l := NewList(m, 0)
	l.SetVariedHeights(true)
	step := func(by int) {
		l.setOffset(l.offY + by)
		layUntilSettled(t, l, variedW, variedH)
	}
	step(0)
	step(24)
	step(-24)
	m.asked = 0
	for range 10 {
		step(24)
		step(-24)
	}
	if m.asked != 0 {
		t.Errorf("20 steps over rows already measured measured %d rows, want none", m.asked)
	}
	l.rows[1].row.(*forgetful).grow(150 * variedW)
	step(0)
	if m.asked == 0 || l.rows[1].Bounds().H != 150 {
		t.Errorf("a row that grew was measured %d times and is %d tall, want 150", m.asked, l.rows[1].Bounds().H)
	}
}

// Rows never measured come into view from either side without moving
// those already there by anything but the step.
func TestAVariedListStepMovesTheRowsInViewByTheStep(t *testing.T) {
	l := variedList(t, variedRows(2_000, 5, 200))
	step := func(by int) {
		t.Helper()
		before := places(l)
		l.ScrollPixels(0, float64(by))
		after, both := places(l), 0
		for i, b := range before {
			if a, ok := after[i]; ok {
				both++
				if a.Y != b.Y-by {
					t.Fatalf("a step of %d moved row %d from %d to %d", by, i, b.Y, a.Y)
				}
			}
		}
		if both == 0 {
			t.Fatalf("a step of %d left no row of the view", by)
		}
		checkView(t, l, fmt.Sprintf("a step of %d", by))
		layUntilSettled(t, l, variedW, variedH)
		if now := places(l); now[l.realized()[0].idx] != after[l.realized()[0].idx] {
			t.Fatalf("laying out after a step of %d moved the rows", by)
		}
	}
	for range 100 {
		step(37)
	}
	l.setOffset(l.scrollMax() / 2)
	layUntilSettled(t, l, variedW, variedH)
	for range 100 {
		step(-37)
	}
	for range 50 {
		step(61)
	}
}

func TestAVariedListReachesBothEnds(t *testing.T) {
	m := variedRows(300, 5, 200)
	l := variedList(t, m)
	total := 0
	for _, a := range m.areas {
		total += (a + variedW - 1) / variedW
	}
	for range 4 * total / variedH {
		l.ScrollPixels(0, 250)
	}
	if b := l.rows[299].Bounds(); b.Y+b.H != variedH {
		t.Errorf("scrolled to the end the last row ends at %d, want the view's end %d", b.Y+b.H, variedH)
	}
	if l.offY != total-variedH {
		t.Errorf("scrolled through every row the offset is %d, want the content's %d", l.offY, total-variedH)
	}
	if l.setOffset(l.offY + 100) {
		t.Error("a scroll past the end moved the rows")
	}
	for range 4 * total / variedH {
		l.ScrollPixels(0, -250)
	}
	if b := l.rows[0].Bounds(); b.Y != 0 || l.offY != 0 {
		t.Errorf("scrolled back the first row stands at %d with offset %d, want 0", b.Y, l.offY)
	}
	if l.setOffset(-100) {
		t.Error("a scroll past the start moved the rows")
	}
	l.setOffset(1 << 30)
	l.setOffset(0)
	if l.offY != 0 || l.realized()[0].idx != 0 {
		t.Errorf("a jump to the start landed at %d on row %d", l.offY, l.realized()[0].idx)
	}
}

// Rows inserted, removed or changed above the view leave what is read
// where it is; so does a row in view growing, for those above its end,
// and the list getting another width, for the row under the top edge.
func TestAVariedListKeepsTheTopRowInPlace(t *testing.T) {
	const top = 40
	for _, tc := range []struct {
		name string
		do   func(l *List, m *passages)
		// to is the top row's index afterwards.
		to int
	}{
		{"a row inserted above", func(l *List, m *passages) {
			m.areas = slices.Insert(m.areas, 3, 7000)
			l.RowsInserted(3, 1)
		}, top + 1},
		{"rows inserted right above", func(l *List, m *passages) {
			m.areas = slices.Insert(m.areas, top, 7000, 100, 9000)
			l.RowsInserted(top, 3)
		}, top + 3},
		{"many rows inserted above", func(l *List, m *passages) {
			m.areas = slices.Insert(m.areas, 0, slices.Repeat([]int{5000}, 500)...)
			l.RowsInserted(0, 500)
		}, top + 500},
		{"rows removed above", func(l *List, m *passages) {
			m.areas = slices.Delete(m.areas, 5, 15)
			l.RowsRemoved(5, 10)
		}, top - 10},
		{"rows inserted below", func(l *List, m *passages) {
			m.areas = slices.Insert(m.areas, top+1, 4000)
			l.RowsInserted(top+1, 1)
		}, top},
		{"a row removed below", func(l *List, m *passages) {
			m.areas = slices.Delete(m.areas, top+1, top+2)
			l.RowsRemoved(top+1, 1)
		}, top},
		{"the row below grown", func(l *List, _ *passages) {
			l.rows[top+1].row.(*passage).grow(30_000)
		}, top},
		{"the top row grown", func(l *List, _ *passages) {
			l.rows[top].row.(*passage).grow(30_000)
		}, top},
		{"the rows asked for again", func(l *List, _ *passages) { l.Refresh() }, top},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := variedRows(200, 30, 120)
			l := variedList(t, m)
			l.setOffset(l.lines.top(top) + 13)
			for l.realized()[0].idx != top || l.realized()[0].Bounds().Y != -13 {
				l.place(top, -13)
			}
			tc.do(l, m)
			layUntilSettled(t, l, variedW, variedH)
			checkView(t, l, tc.name)
			if r := l.realized()[0]; r.idx != tc.to || r.Bounds().Y != -13 {
				t.Errorf("row %d stands at %d under the top edge, want row %d still at -13", r.idx, r.Bounds().Y, tc.to)
			}
			// What came or went above is as it is when scrolled to.
			for step := 0; l.offY > 0 && step < 2_000; step++ {
				l.ScrollPixels(0, -50)
				checkView(t, l, tc.name+" and a scroll up")
			}
			if l.offY != 0 || l.realized()[0].idx != 0 {
				t.Errorf("scrolling up ends at offset %d on row %d, want the first row's start", l.offY, l.realized()[0].idx)
			}
		})
	}
}

func TestAVariedListKeepsTheTopRowWhenEveryRowWrapsAnew(t *testing.T) {
	l := variedList(t, variedRows(500, 30, 120))
	l.place(200, 0)
	for l.realized()[0].idx != 200 {
		t.Fatalf("row %d under the top edge, want 200", l.realized()[0].idx)
	}
	l.setOffset(l.offY + 11)
	for _, w := range []int{60, 100, 45, 230, 100} {
		layUntilSettled(t, l, w, variedH)
		checkView(t, l, fmt.Sprintf("a width of %d", w))
		if r := l.realized()[0]; r.idx != 200 || r.Bounds().Y != -11 {
			t.Errorf("at width %d row %d stands at %d, want row 200 still at -11", w, r.idx, r.Bounds().Y)
		}
	}
	// A row that no longer reaches the offset into it ends at the edge.
	l.place(200, 0)
	l.setOffset(l.offY + l.lines.height(200) - 1)
	layUntilSettled(t, l, 4*variedW, variedH)
	if r := l.realized()[0]; r.idx != 201 || r.Bounds().Y != 0 {
		t.Errorf("row %d stands at %d once row 200 is too short for the offset, want row 201 at 0", r.idx, r.Bounds().Y)
	}
}

func TestANewFirstRowShowsOnlyAtTheVeryTop(t *testing.T) {
	for _, varied := range []bool{true, false} {
		m := variedRows(50, 30, 120)
		l := NewList(m, 30)
		l.SetVariedHeights(varied)
		layUntilSettled(t, l, variedW, variedH)
		insert := func() {
			m.areas = slices.Insert(m.areas, 0, 4400)
			l.RowsInserted(0, 1)
			layUntilSettled(t, l, variedW, variedH)
		}
		second := l.rows[0]
		insert()
		if b := l.rows[0].Bounds(); b.Y != 0 || l.offY != 0 {
			t.Errorf("varied %v: a row inserted at the very top stands at %d with offset %d, want in view at 0", varied, b.Y, l.offY)
		}
		if l.rows[1] != second || second.idx != 1 {
			t.Errorf("varied %v: the row before it was built again", varied)
		}
		l.setOffset(1)
		was := places(l)[1]
		insert()
		if now := places(l)[2]; now != was {
			t.Errorf("varied %v: a pixel down, a row inserted at the top moved the rows from %+v to %+v", varied, was, now)
		}
	}
}

// A removal at the very top moves the rows up; elsewhere a row removed
// under the top edge leaves the next one where it stood.
func TestRemovingTheTopRow(t *testing.T) {
	m := variedRows(50, 30, 120)
	l := variedList(t, m)
	remove := func(i int) {
		m.areas = slices.Delete(m.areas, i, i+1)
		l.RowsRemoved(i, 1)
		layUntilSettled(t, l, variedW, variedH)
		checkView(t, l, "a removal")
	}
	remove(0)
	if l.offY != 0 || l.rows[0].Bounds().Y != 0 {
		t.Errorf("the next row stands at %d, want it moved up to 0", l.rows[0].Bounds().Y)
	}
	l.place(20, -10)
	next := places(l)[21]
	remove(20)
	if got := places(l)[20]; got != next {
		t.Errorf("the row after the one removed went from %+v to %+v", next, got)
	}
}

func TestSelectingARowNeverMeasuredShowsAllOfIt(t *testing.T) {
	m := variedRows(5_000, 5, 200)
	l := variedList(t, m)
	for _, i := range []int{3_000, 3_001, 2_999, 10, 4_999, 0, 2_500, 2_600, 2_400} {
		l.Select(i)
		layUntilSettled(t, l, variedW, variedH)
		checkView(t, l, fmt.Sprintf("selecting %d", i))
		b, ok := places(l)[i]
		if !ok || b.Y < 0 || b.Y+b.H > variedH {
			t.Errorf("row %d selected stands at %+v (realized %v), want all of it in view", i, b, ok)
		}
		if r := l.rows[i]; !r.HasState(StateSelected) {
			t.Errorf("row %d is not marked selected", i)
		}
	}
	// One in view already stays where it is.
	was := l.offY
	l.Select(l.realized()[1].idx)
	if l.offY != was {
		t.Errorf("selecting a row in view scrolled from %d to %d", was, l.offY)
	}
}

func TestSelectingBeforeTheFirstLayoutShowsTheRow(t *testing.T) {
	l := NewList(variedRows(5_000, 5, 200), 0)
	l.SetVariedHeights(true)
	l.Select(3_000)
	layUntilSettled(t, l, variedW, variedH)
	checkView(t, l, "the first layout")
	if b, ok := places(l)[3_000]; !ok || b.Y < 0 || b.Y+b.H > variedH {
		t.Errorf("the row selected first stands at %+v (realized %v), want all of it in view", b, ok)
	}
}

// A row taller than the view shows its top when selected, and stays put
// while the view is inside it.
func TestSelectingARowTallerThanTheView(t *testing.T) {
	m := variedRows(100, 30, 60)
	m.areas[50] = 10 * variedH * variedW
	l := variedList(t, m)
	l.Select(50)
	if b := l.rows[50].Bounds(); b.Y != 0 {
		t.Errorf("a row taller than the view stands at %d, want its top showing", b.Y)
	}
	l.setOffset(l.offY + 500)
	l.Select(-1)
	l.Select(50)
	if b := l.rows[50].Bounds(); b.Y != -500 {
		t.Errorf("selecting the row the view is inside moved it to %d", b.Y)
	}
}

func TestVariedListKeysMoveByRowAndPage(t *testing.T) {
	l := variedList(t, variedRows(1_000, 30, 90))
	l.Select(0)
	for want := 1; want < 60; want++ {
		l.KeyAction(KeyDown, 0)
		b := places(l)[want]
		if l.Selected() != want || b.H == 0 || b.Y < 0 || b.Y+b.H > variedH {
			t.Fatalf("Down selected row %d at %+v, want row %d in view", l.Selected(), b, want)
		}
	}
	l.KeyAction(KeyPriorPage, 0)
	up := 59 - l.Selected()
	if up < variedH/90 || up > variedH/30 {
		t.Errorf("Page Up moved %d rows, want about a view of them", up)
	}
	l.KeyAction(KeyNextPage, 0)
	if down := l.Selected() - 59 + up; down < variedH/90 || down > variedH/30 {
		t.Errorf("Page Down moved %d rows, want about a view of them", down)
	}
	l.KeyAction(KeyEnd, 0)
	if b := places(l)[999]; b.Y+b.H != variedH {
		t.Errorf("End left the last row at %+v, want it ending the view", b)
	}
	l.KeyAction(KeyHome, 0)
	if l.offY != 0 {
		t.Errorf("Home left the offset at %d", l.offY)
	}
}

// The rows keep their selection and their place in the model as others
// come and go, in either kind of list.
func TestTheSelectionFollowsRowsInsertedAndRemoved(t *testing.T) {
	for _, varied := range []bool{true, false} {
		m := variedRows(40, 30, 60)
		l := NewList(m, 30)
		l.SetVariedHeights(varied)
		l.SetSelectionMode(SelectionMultiple)
		layUntilSettled(t, l, variedW, variedH)
		told := 0
		l.OnSelectionChanged = func([]int) { told++ }
		l.SelectRows(2, 4)
		four, two := l.rows[4], l.rows[2]
		told = 0
		m.areas = slices.Insert(m.areas, 3, 3000, 3000)
		l.RowsInserted(3, 2)
		layUntilSettled(t, l, variedW, variedH)
		selEquals(t, l, 2, 6)
		if l.rows[6] != four || !four.HasState(StateSelected) || l.rows[4].HasState(StateSelected) {
			t.Errorf("varied %v: the selected row did not keep its widget and state", varied)
		}
		if i, n := four.modelPosition(); i != 7 || n != 42 {
			t.Errorf("varied %v: the row reads as %d of %d, want 7 of 42", varied, i, n)
		}
		if told != 0 {
			t.Errorf("varied %v: an insertion reported the selection changed", varied)
		}
		m.areas = slices.Delete(m.areas, 1, 4)
		l.RowsRemoved(1, 3)
		layUntilSettled(t, l, variedW, variedH)
		selEquals(t, l, 3)
		if l.rows[3] != four || told != 1 {
			t.Errorf("varied %v: after removing a selected row the other is at %d, reported %d times, want 3 and once", varied, four.idx, told)
		}
		for i, r := range l.rows {
			if r == two || r.idx != i {
				t.Errorf("varied %v: row %d is held by the proxy of %d", varied, i, r.idx)
			}
		}
	}
}

// askedRows notes which rows its model is asked for.
type askedRows struct {
	recyclingRows
	asked []int
}

func (m *askedRows) Row(i int) Widget {
	m.asked = append(m.asked, i)
	return m.recyclingRows.Row(i)
}

// A model that recycles gets the rows after a change back, bound anew.
func TestARecyclingModelBindsTheMovedRowsAnew(t *testing.T) {
	m := &askedRows{n: 40, bound: map[int]Widget{}}
	l := NewList[Widget](m, 0)
	l.SetVariedHeights(true)
	layUntilSettled(t, l, variedW, variedH)
	first := l.rows[0].row
	m.n++
	m.asked = nil
	l.RowsInserted(1, 1)
	layUntilSettled(t, l, variedW, variedH)
	for i := 1; i < len(l.rows); i++ {
		if !slices.Contains(m.asked, i) {
			t.Errorf("row %d still shows what was bound for the row before it", i)
		}
	}
	if l.rows[0].row != first {
		t.Error("the row before the insertion was bound again")
	}
	for i, r := range l.rows {
		if m.bound[i] != r.row {
			t.Errorf("row %d shows a widget the model bound elsewhere", i)
		}
	}
	if len(m.bound) != len(l.rows) {
		t.Errorf("the model has %d rows bound for the list's %d", len(m.bound), len(l.rows))
	}
}

// The thumb goes down as the list is scrolled down, whatever the rows
// measure, and never leaps.
func TestAVariedListsThumbFollowsTheScroll(t *testing.T) {
	const track = 1000
	for _, tc := range []struct {
		name     string
		min, max int
		first    int
	}{
		{"rows alike from the start", 20, 200, 0},
		{"a first row unlike the rest", 20, 60, 3000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := variedRows(1_000, tc.min, tc.max)
			if tc.first > 0 {
				m.areas[0] = tc.first * variedW
			}
			l := variedList(t, m)
			was, _ := l.AxisRange(Column).thumb(track)
			for i := 0; l.offY < l.scrollMax(); i++ {
				l.setOffset(l.offY + 97)
				pos, _ := l.AxisRange(Column).thumb(track)
				// Under the first sixteenth the estimate still settles.
				if d := pos - was; d > 25 || d < -1 && was > track/heightSampleShare {
					t.Fatalf("step %d moved the thumb from %d to %d of %d", i, was, pos, track)
				}
				was = pos
			}
			if was < track-2*thumbMin {
				t.Errorf("at the end the thumb stands at %d of %d", was, track)
			}
		})
	}
}

// A thumb grabbed keeps under the pointer while rows measured on the way
// change the content's extent: a move is off by what the rows it brought
// in added, never by what all before it did.
func TestAThumbDragKeepsTheGrabOverAVariedList(t *testing.T) {
	m := variedRows(2_000, 20, 30)
	for i := 1_000; i < 2_000; i++ {
		m.areas[i] *= 8
	}
	l := variedList(t, m)
	l.setOffset(l.scrollMax() / 2)
	b := NewScrollbar(l, Column)
	b.Arrange(render.Rect{X: variedW, W: gutter, H: variedH})
	thumb := l.AxisRange(Column).thumbRect(b.bounds, Column)
	grab := Point{X: thumb.X + 2, Y: thumb.Y + thumb.H/2}
	b.PressAt(grab)
	before := l.scrollMax()
	drag := func(y int) (off int) {
		b.DragMove(Point{X: grab.X, Y: y})
		layUntilSettled(t, l, variedW, variedH)
		now := l.AxisRange(Column).thumbRect(b.bounds, Column)
		return now.Y + now.H/2 - y
	}
	for y := grab.Y; y < grab.Y+100; y++ {
		if off := drag(y); off < -5 || off > 5 {
			t.Fatalf("the pointer at %d holds the thumb %d px off", y, off)
		}
	}
	off := 0
	for range 10 {
		off = drag(grab.Y + 100)
	}
	if off < -1 || off > 1 {
		t.Errorf("held still the pointer has the thumb %d px off, want under it", off)
	}
	if l.scrollMax() == before {
		t.Fatal("the drag measured nothing new; the case tests nothing")
	}
}

// An auto-scroll up through rows never measured steps on by its own
// motion, not by what the rows turn out to measure.
func TestAVariedListAutoScrollsSmoothlyThroughNewRows(t *testing.T) {
	c := pinAnimClock(t)
	l := NewList(variedRows(400, 5, 200), 0)
	l.SetVariedHeights(true)
	c.host(t, l)
	l.SetSelectionMode(SelectionMultiple)
	layUntilSettled(t, l, variedW, variedH)
	l.setOffset(l.scrollMax() / 2)
	layUntilSettled(t, l, variedW, variedH)
	step := l.lines.step()
	r := &Router{Root: l}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 150}, 0, NoInputTime)
	was := places(l)
	watch := 0
	l.WatchRange(func() {
		now := places(l)
		for i, b := range was {
			if a, ok := now[i]; ok {
				if d := a.Y - b.Y; d < 0 || d > 2*step {
					t.Errorf("a frame of the auto-scroll moved row %d by %d, want at most about a row's %d down", i, d, step)
				}
				watch++
			}
		}
		was = now
	})
	r.Move(Point{X: 50, Y: 5})
	c.drive()
	if l.offY != 0 || watch == 0 {
		t.Errorf("the auto-scroll ended at %d after %d comparisons, want the start", l.offY, watch)
	}
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 5}, NoInputTime)
}

// A list asks for its rows' own height once it has shown them, and for
// the max height's worth at once.
func TestAVariedListAsksForItsRowsHeight(t *testing.T) {
	sum := func(m *passages) int {
		total := 0
		for _, a := range m.areas {
			total += (a + variedW - 1) / variedW
		}
		return total
	}
	short := variedRows(6, 20, 90)
	l := NewList(short, 0)
	l.SetVariedHeights(true)
	host := NewBox(Column, 0, 0)
	host.Append(l, false)
	layUntilSettled(t, host, variedW, 2_000)
	if got := l.Bounds().H; got != sum(short) {
		t.Errorf("a short list in a roomy column is %d tall, want its rows' %d", got, sum(short))
	}
	l.rows[2].row.(*passage).grow(variedW * 150)
	short.areas[2] = variedW * 150
	layUntilSettled(t, host, variedW, 2_000)
	if got := l.Bounds().H; got != sum(short) {
		t.Errorf("with a row grown the list is %d tall, want its rows' %d", got, sum(short))
	}

	long := variedRows(1_000, 20, 90)
	capped := NewList(long, 0)
	capped.SetVariedHeights(true)
	capped.SetMaxHeight(200)
	if got := capped.Measure(Column, variedW).Nat; got != 200 {
		t.Errorf("a long list held to 200 asks for %d", got)
	}
	if long.made > 200/20+2 {
		t.Errorf("a list held to 200 px built %d rows to measure itself", long.made)
	}
	few := NewList(variedRows(3, 20, 40), 0)
	few.SetVariedHeights(true)
	few.SetMaxHeight(200)
	if got, want := few.Measure(Column, variedW).Nat, sum(variedRows(3, 20, 40)); got != want {
		t.Errorf("a short list under a max height first asks for %d, want its rows' %d", got, want)
	}
	if got := variedList(t, &passages{}).Measure(Column, variedW); got != (Sizes{}) {
		t.Errorf("an empty list asks for %+v", got)
	}
}

// Measuring the rows a scroll brings in ends: the frame after a step
// lays out at most twice, and then nothing is owed.
func TestAVariedListsLayoutSettlesAfterEachStep(t *testing.T) {
	l := NewList(variedRows(3_000, 5, 200), 0)
	l.SetVariedHeights(true)
	host := NewBox(Column, 0, 0)
	host.Append(NewSpacer(10, 20), false).Append(l, true)
	layUntilSettled(t, host, variedW, variedH)
	for i := range 60 {
		l.setOffset(l.offY + 90 - 200*(i%2))
		if i == 30 {
			l.setOffset(l.scrollMax() / 2)
		}
		if passes := layUntilSettled(t, host, variedW, variedH); passes > 2 {
			t.Fatalf("step %d took %d layouts to settle", i, passes)
		}
		CollectDamage(host)
		if host.layoutOwed() {
			layUntilSettled(t, host, variedW, variedH)
			CollectDamage(host)
		}
		measured := MeasureCount(host)
		if arranged := arrangesUnder(host, func() { layUntilSettled(t, host, variedW, variedH) }); host.layoutOwed() || arranged != 0 {
			t.Fatalf("step %d: a settled list arranged %d widgets more", i, arranged)
		}
		if again := MeasureCount(host) - measured; again != 0 {
			t.Fatalf("step %d: a settled list measured %d widgets more", i, again)
		}
	}
}

// A list hidden and shown again is where it was.
func TestAHiddenVariedListKeepsItsPlace(t *testing.T) {
	l := NewList(variedRows(500, 30, 120), 0)
	l.SetVariedHeights(true)
	host := NewBox(Column, 0, 0)
	host.Append(l, true)
	layUntilSettled(t, host, variedW, variedH)
	l.place(200, -7)
	layUntilSettled(t, host, variedW, variedH)
	was := places(l)
	l.SetVisible(false)
	layUntilSettled(t, host, variedW, variedH)
	l.SetVisible(true)
	layUntilSettled(t, host, variedW, variedH)
	checkView(t, l, "showing it again")
	if now := places(l); now[200] != was[200] || now[200].Y != -7 {
		t.Errorf("row 200 went from %+v to %+v", was[200], now[200])
	}
}

// Rows measured above the view can leave the offset between device
// pixels. The step from there onto the content's end is then no copy a
// frame can make, and paints the view whole.
func TestAVariedListPaintsAStepBetweenDevicePixelsWhole(t *testing.T) {
	face := entryFace(t)
	for _, tc := range []struct{ num, moves int }{{120, 1}, {150, 0}, {180, 0}} {
		l := NewList[*Box](labelledRows{face: face}, 24)
		l.SetVariedHeights(true)
		frames := movedFrames(t, l, 200, 300, tc.num,
			func() { l.setOffset(1 << 30) },
			func() {
				l.carry(-41)
				l.InvalidateLayout()
			},
			func() { l.ScrollPixels(0, 60) })
		if l.offY != l.scrollMax() {
			t.Fatalf("scale %d/120: the step ended at %d, want the end %d", tc.num, l.offY, l.scrollMax())
		}
		if got := frames[2].moves; len(got) != tc.moves {
			t.Errorf("scale %d/120: a step of 41 px copied %+v, want %d copies", tc.num, got, tc.moves)
		}
	}
}

// A pane closed to no width and opened again shows the list where it was,
// a grid's columns lost and found again included.
func TestAVariedListKeepsItsPlaceThroughNoWidth(t *testing.T) {
	grid := NewGridView(variedRows(500, 30, 120), 50, 0)
	grid.SetVariedHeights(true)
	for name, l := range map[string]*List{"list": variedList(t, variedRows(500, 30, 120)), "grid": &grid.List} {
		layUntilSettled(t, l, variedW, variedH)
		l.place(100, -7)
		layUntilSettled(t, l, variedW, variedH)
		was := places(l)
		l.Arrange(render.Rect{H: variedH})
		layUntilSettled(t, l, variedW, variedH)
		first := l.realized()[0]
		if first.Bounds() != was[first.idx] || first.Bounds().Y != -7 {
			t.Errorf("%s: row %d stands at %+v, want it back at %+v", name, first.idx, first.Bounds(), was[first.idx])
		}
	}
}

// A grid's lines are as tall as their tallest cell.
func TestAVariedGridsLinesTakeTheirTallestCell(t *testing.T) {
	m := &passages{}
	for i := range 400 {
		m.areas = append(m.areas, 50*(20+i%7*10))
	}
	g := NewGridView(m, 50, 0)
	g.SetVariedHeights(true)
	g.SetRowSpacing(4)
	layUntilSettled(t, g, 100, variedH)
	if g.Columns() != 2 {
		t.Fatalf("%d columns, want 2", g.Columns())
	}
	want := []render.Rect{{W: 50, H: 30}, {X: 50, W: 50, H: 30}, {Y: 34, W: 50, H: 50}, {X: 50, Y: 34, W: 50, H: 50}}
	for i, w := range want {
		if got := g.rows[i].Bounds(); got != w {
			t.Errorf("cell %d at %+v, want %+v", i, got, w)
		}
	}
	g.place(50, -3)
	layUntilSettled(t, g, 200, variedH)
	if r := g.realized()[0]; g.Columns() != 4 || r.idx != 100 || r.Bounds().Y != -3 {
		t.Errorf("in %d columns cell %d stands at %d, want cell 100 still at -3 in 4", g.Columns(), r.idx, r.Bounds().Y)
	}
}

func TestAVariedListSurvivesRandomUse(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3, 4} {
		rng := rand.New(rand.NewPCG(seed, 1147))
		m := variedRows(300, 5, 200)
		l := variedList(t, m)
		w := variedW
		for range 600 {
			n := len(m.areas)
			what := ""
			switch op := rng.IntN(12); {
			case op < 5:
				by := rng.IntN(500) - 250
				what = fmt.Sprintf("a scroll of %d", by)
				l.ScrollPixels(0, float64(by))
			case op == 5:
				what = "a jump"
				l.setOffset(rng.IntN(l.scrollMax() + 1))
			case op == 6 && n > 0:
				what = "a selection"
				l.Select(rng.IntN(n))
			case op == 7:
				i, k := rng.IntN(n+1), 1+rng.IntN(20)
				what = fmt.Sprintf("%d rows inserted at %d", k, i)
				for range k {
					m.areas = slices.Insert(m.areas, i, variedW*(1+rng.IntN(200)))
				}
				l.RowsInserted(i, k)
			case op == 8 && n > 0:
				i := rng.IntN(n)
				k := 1 + rng.IntN(min(40, n-i))
				what = fmt.Sprintf("%d rows removed at %d", k, i)
				m.areas = slices.Delete(m.areas, i, i+k)
				l.RowsRemoved(i, k)
			case op == 9 && n > 0:
				r := l.realized()[rng.IntN(len(l.realized()))]
				what = fmt.Sprintf("row %d changed", r.idx)
				m.areas[r.idx] = variedW * (1 + rng.IntN(400))
				r.row.(*passage).grow(m.areas[r.idx])
			case op == 10:
				w = 40 + rng.IntN(200)
				what = fmt.Sprintf("a width of %d", w)
			case op == 11:
				what = "a refresh"
				l.Refresh()
			}
			layUntilSettled(t, l, w, variedH)
			checkView(t, l, fmt.Sprintf("seed %d, %s", seed, what))
		}
	}
}

// labelledRows builds rows of wrapping text, one to a few lines long.
type labelledRows struct{ face render.Font }

func (labelledRows) Len() int { return 400 }
func (m labelledRows) Row(i int) *Box {
	text := NewLabel(TextFace{Font: m.face, Px: 14}, fmt.Sprintf("message %d ", i)+strings.Repeat("and more of it ", i*i%11), 0)
	text.SetWrap(true)
	return NewBox(Row, 4, 2).Append(text, true)
}

// A step of a varied list copies its view and paints what it exposed, as
// an even list's does, and shows what painting it whole would, at a
// fractional scale too and where rows come in taller than estimated.
func TestAVariedListStepMovesItsPixels(t *testing.T) {
	face := entryFace(t)
	for _, num := range []int{120, 150, 180} {
		l := NewList[*Box](labelledRows{face: face}, 24)
		l.SetVariedHeights(true)
		var steps []func()
		steps = append(steps, func() { l.setOffset(l.scrollMax() / 2) })
		for _, by := range []float64{7.3, 40, -7.3, -40, -90, -33, 12} {
			steps = append(steps, func() { l.ScrollPixels(0, by) })
		}
		steps = append(steps,
			func() { l.setOffset(l.offY + 9) },
			func() { l.scrollTo(l.realized()[0].idx - 1) },
			func() { l.setOffset(1 << 30) },
			func() { l.ScrollPixels(0, -30) },
			func() { l.setOffset(0) })
		jumps := []int{0, 10, 12}
		for i, f := range movedFrames(t, l, 200, 300, num, steps...) {
			if slices.Contains(jumps, i) {
				continue
			}
			if len(f.moves) != 1 {
				t.Errorf("scale %d/120, step %d: moves %+v, want the step copied", num, i, f.moves)
				continue
			}
			if dy := f.moves[0].DY; dy*num%120 != 0 {
				t.Errorf("scale %d/120, step %d: moved %d logical px, between device pixels", num, i, dy)
			}
			if full := 200 * 300 * num * num / 120 / 120; f.painted*4 > full*3 {
				t.Errorf("scale %d/120, step %d: repainted %d of %d device px", num, i, f.painted, full)
			}
		}
	}
}

func TestAListRevealsARowAndStaysWhereItIsInView(t *testing.T) {
	for _, varied := range []bool{false, true} {
		l := NewList(variedRows(200, 20, 90), 24)
		l.SetVariedHeights(varied)
		layUntilSettled(t, l, variedW, variedH)
		for _, i := range []int{120, 7, 199, 0} {
			l.Reveal(i)
			layUntilSettled(t, l, variedW, variedH)
			in := l.Bounds()
			if at, ok := l.ItemBounds(i); !ok || at.Y < in.Y || at.Y+at.H > in.Y+in.H {
				t.Errorf("varied %t: row %d lies at %+v of %+v, shown %t", varied, i, at, in, ok)
			}
			was := l.offY
			for _, still := range []int{i, -1, 200} {
				if l.Reveal(still); l.offY != was {
					t.Errorf("varied %t: row %d scrolls from %d to %d", varied, still, was, l.offY)
				}
			}
		}
	}
}

func TestAListLeadsWithARow(t *testing.T) {
	for _, varied := range []bool{false, true} {
		l := NewList(variedRows(200, 20, 90), 24)
		l.SetVariedHeights(varied)
		layUntilSettled(t, l, variedW, variedH)
		for _, i := range []int{120, 7, 0} {
			l.Lead(i)
			layUntilSettled(t, l, variedW, variedH)
			if at, ok := l.ItemBounds(i); !ok || at.Y != l.Bounds().Y {
				t.Errorf("varied %t: row %d leads at %+v, shown %t", varied, i, at, ok)
			}
		}
		was := l.offY
		for _, none := range []int{-1, 200} {
			if l.Lead(none); l.offY != was {
				t.Errorf("varied %t: row %d that there is none of scrolls to %d", varied, none, l.offY)
			}
		}
		l.Lead(199)
		if l.offY != l.scrollMax() {
			t.Errorf("varied %t: the last row leaves %d of %d", varied, l.offY, l.scrollMax())
		}
	}
}
