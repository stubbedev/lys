package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// scrolledColumn is a 100x100 Scroll over a 100x400 child beside a
// vertical Scrollbar bound to it.
func scrolledColumn() (*Scroll, *Scrollbar, *Box) {
	s := NewScroll(NewSpacer(100, 400))
	bar := NewScrollbar(s, Column)
	row := NewBox(Row, 0, 0)
	row.Append(s, true)
	row.Append(bar, false)
	SizeWithin(row, Size{W: 108, H: 100})
	row.Arrange(render.Rect{W: 108, H: 100})
	return s, bar, row
}

// TestScrollRange pins the shared bar arithmetic.
func TestScrollRange(t *testing.T) {
	r := ScrollRange{Offset: 0, Page: 100, Total: 400}
	if r.Max() != 300 || !r.Overflows() {
		t.Fatalf("max=%d overflows=%v", r.Max(), r.Overflows())
	}
	if pos, length := r.thumb(100); pos != 0 || length != 25 {
		t.Errorf("thumb = %d+%d, want 0+25", pos, length)
	}
	if got := r.dragged(0, 75, 100); got != 300 {
		t.Errorf("a full-track drag = %d, want the max", got)
	}
	if got := r.paged(90, 100); got != 100 {
		t.Errorf("a click below the thumb = %d, want one page", got)
	}
	if got := r.paged(10, 100); got != 0 {
		t.Errorf("a click on the thumb moved it to %d", got)
	}
	if (ScrollRange{Page: 100, Total: 50}).Overflows() {
		t.Error("a short content overflows")
	}
}

// TestScrollbar pins the binding both ways: the bar drags and pages
// its Scroll, a Scroll offset change repaints the bar, and the release
// after a drag does not also page.
func TestScrollbar(t *testing.T) {
	s, bar, row := scrolledColumn()
	b := bar.Bounds()
	if b.W != gutter || b.H != 100 {
		t.Fatalf("bar bounds = %+v", b)
	}
	bar.ClickAt(Point{X: b.X + 2, Y: 90})
	if _, y := s.Offset(); y != s.AxisRange(Column).Page {
		t.Errorf("a track click scrolled to %d, want one page", y)
	}

	s.SetOffset(0, 0)
	row.Arrange(row.Bounds())
	bar.invalid = false
	s.SetOffset(0, 50)
	row.Arrange(row.Bounds())
	if !bar.invalid {
		t.Error("a scroll offset change did not repaint the bar by the layout after it")
	}

	s.SetOffset(0, 0)
	bar.PressAt(Point{X: b.X + 2, Y: 5})
	bar.DragMove(Point{X: b.X + 2, Y: 5 + 75})
	bar.ClickAt(Point{X: b.X + 2, Y: 95})
	bar.PressEnd()
	if _, y := s.Offset(); y != 300 {
		t.Errorf("dragging the thumb to the end scrolled to %d, want 300", y)
	}
}

// TestScrollRangeWatchersSeeTheLayoutAtTheirRange pins when a scroll's
// range watchers run: once per range, after the layout that lays the
// content out at it, so a watcher reading its children's bounds finds
// them where the range shows them, after a jump far down and back.
func TestScrollRangeWatchersSeeTheLayoutAtTheirRange(t *testing.T) {
	const rowH, rows = 50, 40
	column := NewBox(Column, 0, 0)
	items := make([]*stub, rows)
	for i := range items {
		items[i] = newStub(100, rowH)
		column.Append(items[i], false)
	}
	s := NewScroll(column)
	type seen struct{ offset, top, item int }
	var heard []seen
	watched := 0
	s.WatchRange(func() {
		top := s.Bounds().Y
		heard = append(heard, seen{s.AxisRange(Column).Offset, column.Bounds().Y - top, items[watched].Bounds().Y - top})
	})
	lay := func() {
		SizeWithin(s, Size{W: 100, H: 100})
		s.Arrange(render.Rect{W: 100, H: 100})
	}
	lay()
	for _, item := range []int{30, rows - 2, 3} {
		heard, watched = nil, item
		s.SetOffset(0, item*rowH)
		lay()
		lay()
		want := seen{item * rowH, -item * rowH, 0}
		if len(heard) != 1 || heard[0] != want {
			t.Errorf("scrolled to item %d, the watchers saw %+v, want once %+v", item, heard, want)
		}
	}
	heard = nil
	s.SetOffset(0, 3*rowH)
	lay()
	if len(heard) != 0 {
		t.Errorf("scrolling to the offset it shows told the watchers %+v, want nothing", heard)
	}
}

// TestScrollbarFadeAlpha pins the fade as one premultiplication: a
// solid thumb at half alpha paints half its channels, not a quarter.
func TestScrollbarFadeAlpha(t *testing.T) {
	const n = 8
	buf := make([]byte, render.Stride(n)*n)
	cv := render.New(buf, render.Stride(n), n, n)
	r := render.Rect{W: n, H: n}
	paintScrollbar(cv, r, r, 0.5, barSpec{thumb: render.RGB(200, 100, 50), width: style.BarWidthAuto})
	if got := render.ColorFromBytes(buf[4*render.Stride(n)+4*4:]); got.A() != 128 || got.R() != 100 || got.B() != 25 {
		t.Errorf("half-faded thumb %#x, want alpha 128 over channels 100/50/25", uint32(got))
	}
}

// TestGoldenScrollbar pins the standalone bar beside its scroll.
func TestGoldenScrollbar(t *testing.T) {
	for _, shot := range bothPalettes("scrollbar") {
		s, _, row := scrolledColumn()
		s.SetOffset(0, 150)
		NewGolden(t, row, shot.name, goldenTheme(shot.th), goldenFrame(108, 100))
	}
}

// A grab taken along one range lies as far along another the content
// grew or shrank to, and where it was along the same.
func TestScrollRangeSinceAnotherExtent(t *testing.T) {
	was := ScrollRange{Offset: 150, Page: 100, Total: 400}
	for _, tc := range []struct{ total, want int }{{400, 150}, {700, 300}, {250, 75}, {100, 0}} {
		if got := (ScrollRange{Page: 100, Total: tc.total}).since(was); got != tc.want {
			t.Errorf("a grab at 150 of 300 lies at %d of a content of %d, want %d", got, tc.total, tc.want)
		}
	}
}
