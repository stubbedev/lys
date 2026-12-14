package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestListRangeIsItsViewportOverItsRows(t *testing.T) {
	l := arrangedList(t, 10)
	if got, want := l.AxisRange(Column), (ScrollRange{Offset: 0, Page: 100, Total: 200}); got != want {
		t.Errorf("vertical range %+v, want %+v", got, want)
	}
	if l.AxisRange(Row).Overflows() {
		t.Error("the list reports a horizontal range to scroll")
	}
}

func TestListKeyMotionPastTheViewScrollsAndTellsWatchers(t *testing.T) {
	l := arrangedList(t, 10)
	heard := 0
	l.WatchRange(func() { heard++ })
	l.Select(0)
	for range 5 {
		l.KeyAction(KeyDown, 0)
	}
	if got := l.AxisRange(Column).Offset; got != 20 {
		t.Errorf("offset after selecting row 5 in a 5-row view = %d, want 20", got)
	}
	if heard == 0 {
		t.Error("the watchers heard nothing of the scroll the selection made")
	}
}

func TestListKeyMotionInsideTheViewKeepsTheRange(t *testing.T) {
	l := arrangedList(t, 10)
	heard := 0
	l.WatchRange(func() { heard++ })
	l.Select(0)
	for range 4 {
		l.KeyAction(KeyDown, 0)
	}
	if got := l.AxisRange(Column).Offset; got != 0 {
		t.Errorf("offset after selecting row 4 in a 5-row view = %d, want 0", got)
	}
	if heard != 0 {
		t.Errorf("the watchers heard %d range changes when none happened", heard)
	}
}

func TestListSetAxisOffsetScrollsClamped(t *testing.T) {
	l := arrangedList(t, 10)
	l.SetAxisOffset(Column, 1000)
	if got := l.AxisRange(Column).Offset; got != 100 {
		t.Errorf("offset past the end = %d, want clamped 100", got)
	}
	l.SetAxisOffset(Row, 50)
	if got := l.AxisRange(Column).Offset; got != 100 {
		t.Errorf("a horizontal offset moved the list to %d", got)
	}
}

func TestAScrollbarDrivesAList(t *testing.T) {
	l := arrangedList(t, 10)
	b := NewScrollbar(l, Column)
	b.Arrange(render.Rect{X: 100, W: gutter, H: 100})
	b.ClickAt(Point{X: 100 + gutter/2, Y: 99})
	if got := l.AxisRange(Column).Offset; got != 100 {
		t.Errorf("a track click below the thumb scrolled to %d, want a page, 100", got)
	}
}
