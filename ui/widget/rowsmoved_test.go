package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

const (
	tileW     = 100
	tileH     = 20
	tilesView = 10
)

// tile is a row painted in a colour of its own, and counts its layouts.
type tile struct {
	node
	tall     int
	color    render.Color
	arranged int
}

func (w *tile) Measure(axis Axis, _ int) Sizes {
	if axis == Row {
		return FixedSizes(tileW / 2)
	}
	return FixedSizes(w.tall)
}

func (w *tile) Arrange(r render.Rect) {
	w.arranged++
	w.node.Arrange(r)
}

func (w *tile) Paint(cv *render.Canvas) { cv.FillRect(w.Bounds(), w.color) }

func (w *tile) HitTest(p Point) Widget { return w.HitLeaf(w, p) }

// tiles is a model of rows by their ids, which notes those it made.
type tiles struct{ ids, made []int }

func (m *tiles) Len() int { return len(m.ids) }

func (m *tiles) Row(i int) *tile {
	m.made = append(m.made, m.ids[i])
	return &tile{tall: tileH, color: render.Color(0xff000000 + 0x010305*uint32(m.ids[i]))}
}

func idsUpTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func tileList(t *testing.T, m *tiles) *List {
	t.Helper()
	l := NewList(m, 0)
	layUntilSettled(t, l, tileW, tilesView*tileH)
	CollectDamage(l)
	return l
}

// owed lays l out and is the box round what it repaints.
func owed(t *testing.T, l *List) render.Rect {
	t.Helper()
	b := l.Bounds()
	layUntilSettled(t, l, b.W, b.H)
	rects, _ := CollectDamage(l)
	return render.UnionAll(rects)
}

// rowsFrom is the box round n rows of the view from row i of it on.
func rowsFrom(i, n int) render.Rect {
	if n == 0 {
		return render.Rect{}
	}
	return render.Rect{Y: i * tileH, W: tileW, H: n * tileH}
}

func TestRowsThatComeAndGoCostWhatIsSeenToChange(t *testing.T) {
	const top = 5
	for _, tc := range []struct {
		name             string
		offset           int
		insert, at, n    int
		owes             render.Rect
		made             []int
		leavesOffsetRows int
	}{
		{name: "one joins below the view", insert: 1, at: 25, owes: rowsFrom(0, 0)},
		{name: "one leaves below the view", at: 25, n: 1, owes: rowsFrom(0, 0)},
		{name: "one joins above the view", offset: top, insert: 1, at: 1, owes: rowsFrom(0, 0), leavesOffsetRows: top + 1},
		{name: "one leaves above the view", offset: top, at: 1, n: 1, owes: rowsFrom(0, 0), leavesOffsetRows: top - 1},
		{name: "one joins in the view", insert: 1, at: 3, owes: rowsFrom(3, 7), made: []int{100}},
		{name: "one leaves in the view", at: 3, n: 1, owes: rowsFrom(3, 7), made: []int{10}},
		{name: "one joins at the end of the view", insert: 1, at: 9, owes: rowsFrom(9, 1), made: []int{100}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &tiles{ids: idsUpTo(30)}
			l := tileList(t, m)
			l.SetAxisOffset(Column, tc.offset*tileH)
			owed(t, l)
			m.made = nil
			if tc.insert > 0 {
				m.ids = slices.Insert(m.ids, tc.at, 100)
				l.RowsInserted(tc.at, 1)
			} else {
				m.ids = slices.Delete(m.ids, tc.at, tc.at+tc.n)
				l.RowsRemoved(tc.at, tc.n)
			}
			if got := owed(t, l); got != tc.owes {
				t.Errorf("it repaints %+v, want %+v", got, tc.owes)
			}
			if !slices.Equal(m.made, tc.made) {
				t.Errorf("rows %v are made, want %v", m.made, tc.made)
			}
			if got := l.AxisRange(Column).Offset; got != tc.leavesOffsetRows*tileH {
				t.Errorf("the list is at %d, want %d", got, tc.leavesOffsetRows*tileH)
			}
		})
	}
}

func TestSelectingRepaintsTheRowsThatFlip(t *testing.T) {
	l := tileList(t, &tiles{ids: idsUpTo(30)})
	for _, step := range []struct {
		name string
		do   func()
		owes render.Rect
	}{
		{"one is selected", func() { l.Select(4) }, rowsFrom(4, 1)},
		{"the one after it", func() { l.Select(5) }, rowsFrom(4, 2)},
		{"the same again", func() { l.Select(5) }, rowsFrom(0, 0)},
	} {
		if step.do(); owed(t, l) != step.owes {
			t.Errorf("%s: it does not repaint %+v alone", step.name, step.owes)
		}
	}
}

func TestTheRowThatReturnsAfterItLeftIsPainted(t *testing.T) {
	m := &tiles{ids: idsUpTo(11)}
	l := tileList(t, m)
	m.ids = slices.Insert(m.ids, 0, 50)
	l.RowsInserted(0, 1)
	owed(t, l)
	m.ids = m.ids[1:]
	l.RowsRemoved(0, 1)
	if got := owed(t, l); got != rowsFrom(0, tilesView) {
		t.Errorf("it repaints %+v, want the whole view", got)
	}
}
