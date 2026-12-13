package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// deferredRows counts the rows a layout built of a deferred page.
type deferredRows struct {
	built  int
	places []*Deferred
}

// newDeferredPage is a scroll over a column of n rows, each built the
// first time a layout reaches it, the column lazy when lazy is set,
// hosted on a pinned clock.
func newDeferredPage(t *testing.T, n int, lazy, hosted bool) (*lazyPage, *deferredRows) {
	t.Helper()
	face := entryFace(t)
	p := &lazyPage{col: NewBox(Column, 4, 0)}
	p.col.SetLazy(lazy)
	p.sc = NewScroll(p.col)
	p.sc.VerticalOnly = true
	if hosted {
		p.clock = pinAnimClock(t)
		p.clock.host(t, p.sc)
	}
	p.layout()
	d := &deferredRows{}
	for i := range n {
		row := p.col.AppendDeferred(func() Widget {
			d.built++
			b := NewBox(Row, 0, 2)
			b.Append(NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0), true)
			return b
		})
		d.places = append(d.places, row)
	}
	p.layout()
	return p, d
}

// waiting counts the places the layout has yet to reach.
func (d *deferredRows) waiting() int {
	n := 0
	for _, p := range d.places {
		if p.Waiting() {
			n++
		}
	}
	return n
}

// A lazy column in a scroll builds the rows its view and scrollOverscan
// meet at its first layout, the rest landing a view a frame after it,
// nothing above the view moving as they do; once the frames ran the
// list stands as one built whole (#577).
func TestALazyColumnBuildsTheDeferredRowsItsReachMeets(t *testing.T) {
	const n = 400
	p, rows := newDeferredPage(t, n, true, true)
	rowH := rows.places[0].Bounds().H
	pitch := rowH + 4
	first := rows.built
	if least, most := lazyH/pitch, (lazyH+scrollOverscan)/pitch+2; first < least || first > most {
		t.Errorf("the first layout built %d of %d rows, want the %d to %d from the top through the view", first, n, least, most)
	}
	if left := rows.waiting(); left != n-first {
		t.Errorf("%d places wait once the first layout ran, want the %d it built", left, n-first)
	}
	shown := make([]render.Rect, first)
	for i := range shown {
		shown[i] = rows.places[i].Bounds()
	}
	p.settle(t, 100)
	if left := rows.waiting(); left != 0 {
		t.Errorf("%d rows wait once the frames ran, want every row built", left)
	}
	if got := rows.built; got != n {
		t.Errorf("the frames built %d of %d rows, want all", got, n)
	}
	for i, b := range shown {
		if got := rows.places[i].Bounds(); got != b {
			t.Errorf("row %d moved from %+v to %+v as the rows below it were built", i, b, got)
		}
	}
	whole, wholeRows := newDeferredPage(t, n, false, true)
	if got := p.sc.AxisRange(Column).Total; got != whole.sc.AxisRange(Column).Total {
		t.Errorf("the settled list takes %dpx, want the %d a list built whole takes", got, whole.sc.AxisRange(Column).Total)
	}
	for i := range n {
		if got, want := rows.places[i].Bounds(), wholeRows.places[i].Bounds(); got != want {
			t.Fatalf("row %d stands at %+v once built across frames, want %+v as built whole", i, got, want)
		}
	}
}

// A lazy column holds back the deferred rows past its reach: they are
// not built, have no bounds, and painting the list builds none (#577).
func TestALazyColumnHoldsBackTheDeferredRowsPastItsReach(t *testing.T) {
	const n = 400
	p, rows := newDeferredPage(t, n, true, true)
	held := rows.places[n-1]
	if !held.Waiting() {
		t.Fatal("the last row is built at the first layout, want it held back")
	}
	if got := rows.built; got >= n {
		t.Fatalf("the first layout built %d of %d rows, want the ones past the reach held back", got, n)
	}
	if b := held.Bounds(); !b.Empty() {
		t.Errorf("the held row has bounds %+v, want none", b)
	}
	cv := render.New(make([]byte, render.Stride(lazyW)*lazyH), render.Stride(lazyW), lazyW, lazyH)
	p.sc.Paint(cv)
	if got := rows.built; got >= n {
		t.Errorf("painting the list built %d of %d rows, want the held ones left", got, n)
	}
	if !held.Waiting() {
		t.Error("painting the list built the held row")
	}
}

// Measuring a place builds nothing: it has no size until the layout
// that lays it out builds it, so a measurement taken to prime it
// leaves the list as it was (#577).
func TestMeasuringAPlaceBuildsNothing(t *testing.T) {
	built := 0
	d := NewDeferred(func() Widget {
		built++
		return NewLabel(TextFace{Font: entryFace(t), Px: 14}, "row", 0)
	})
	for _, axis := range []Axis{Row, Column} {
		for _, forSize := range []int{Unknown, 0, 100, lazyW} {
			d.Measure(axis, forSize)
		}
	}
	d.Bounds()
	d.Children()
	if !d.Waiting() || built != 0 {
		t.Errorf("measuring the place built it %d times, want it left to the layout that lays it out", built)
	}
}

// A box holding nothing back builds its deferred children at its first
// layout: one not lazy, and a lazy one in a tree no clock hosts, which
// runs no frame after.
func TestABoxHoldingNothingBackBuildsItsPlacesAtItsFirstLayout(t *testing.T) {
	const n = 20
	for _, tc := range []struct {
		name         string
		lazy, hosted bool
	}{
		{name: "not lazy", hosted: true},
		{name: "unhosted", lazy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rows := newDeferredPage(t, n, tc.lazy, tc.hosted)
			if left := rows.waiting(); left != 0 {
				t.Errorf("%d of %d rows wait after the first layout, want every row built", left, n)
			}
			if rows.built != n {
				t.Errorf("the first layout built %d of %d rows, want all", rows.built, n)
			}
		})
	}
}

// A deferred item joins its group's shared control column once it is
// built, so the rows after the reach line up with the ones before it:
// the column of a list built across frames settles as a list built
// whole (#577).
func TestADeferredItemJoinsItsGroupsColumnOnceBuilt(t *testing.T) {
	const n = 60
	page, tracks := trackPage(t, n, true)
	first := tracks[0].Bounds().X
	built := 0
	for i, s := range tracks {
		if s == nil {
			continue
		}
		built++
		if got := s.Bounds().X; got != first {
			t.Errorf("row %d starts its track at x %d at the first layout, want %d as the rows above it", i, got, first)
		}
	}
	if built == 0 || built == n {
		t.Fatalf("the first layout built %d of %d rows, want a view of them and the rest held back", built, n)
	}
	settleDeferred(t, page)
	want := tracks[0].Bounds().X
	for i, s := range tracks {
		if s == nil {
			t.Fatalf("row %d is never built", i)
		}
		if got := s.Bounds().X; got != want {
			t.Errorf("row %d starts its track at x %d once built, want %d as the rows above it", i, got, want)
		}
	}
}

// trackPage is a scroll over a group of n items whose controls share
// one column, each item built when a layout reaches it, hosted on a
// pinned clock.
func trackPage(t *testing.T, n int, lazy bool) (*lazyPage, []*Slider) {
	t.Helper()
	face := chromeFace(t)
	p := &lazyPage{col: NewBox(Column, 0, 0)}
	p.col.SetLazy(lazy)
	p.sc = NewScroll(p.col)
	p.sc.VerticalOnly = true
	p.clock = pinAnimClock(t)
	p.clock.host(t, p.sc)
	p.layout()
	group := NewItemGroup()
	group.SetLazy(lazy)
	group.SetWidths(NewItemWidths())
	p.col.Append(group, false)
	tracks := make([]*Slider, n)
	for i := range n {
		group.AppendDeferred(func() Widget {
			s := NewSlider(0, 1, 0, 0)
			b := NewBox(Row, 8, 0)
			b.Append(s, true)
			b.Append(NewItemValue(NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("%d ms", i), 0)), false)
			it := NewItem(face, "A setting whose title runs on a while", "")
			it.SetControl(b, ItemControlColumn)
			tracks[i] = s
			return it
		})
	}
	p.layout()
	return p, tracks
}

// settleDeferred draws the frames that lay out what the list held back.
func settleDeferred(t *testing.T, p *lazyPage) {
	t.Helper()
	p.settle(t, 100)
}

// A deferred place links what it builds under it before anything
// measures it, so a size group reaching across the built rows styles
// each member once, under its ancestors: a member measured by a peer
// before its own row linked it was styled alone and styled again once
// linked (#577). A change the group's member meets afterwards still
// restyles it, so the count is the work, not a blanket zero.
func TestADeferredPlaceStylesWhatItBuildsOnce(t *testing.T) {
	face := entryFace(t)
	p := &lazyPage{col: NewBox(Column, 4, 0)}
	p.sc = NewScroll(p.col)
	p.sc.VerticalOnly = true
	p.clock = pinAnimClock(t)
	p.clock.host(t, p.sc)
	p.layout()
	widths := NewSizeGroup(SizeGroupHorizontal)
	labels := make([]*Label, 0, 3)
	p.col.AppendDeferred(func() Widget {
		part := NewBox(Column, 4, 0)
		for _, text := range []string{"a", "a longer label", "mid label"} {
			l := NewLabel(TextFace{Font: face, Px: 14}, text, 0)
			labels = append(labels, l)
			row := NewBox(Row, 8, 0)
			row.Append(widths.Add(l), false)
			row.Append(NewLabel(TextFace{Font: face, Px: 14}, "value", 0), true)
			part.Append(row, false)
		}
		return part
	})
	p.layout()
	if styled := RestyleCount(p.sc); styled == 0 {
		t.Fatal("the first layout styled nothing, want the built rows styled")
	}
	if again := RestyledAgainCount(p.sc); again != 0 {
		t.Errorf("the first layout styled %d widgets again, want each built widget styled once", again)
	}
	widest := labels[0].Bounds().W
	for i, l := range labels {
		if got := l.Bounds().W; got != widest || got == 0 {
			t.Errorf("label %d is %dpx wide, want the group's one width %d", i, got, widest)
		}
	}
	labels[0].AddClass("changed")
	p.layout()
	if again := RestyledAgainCount(p.sc); again == 0 {
		t.Error("a class added to a member restyled nothing again, want the member restyled")
	}
}
