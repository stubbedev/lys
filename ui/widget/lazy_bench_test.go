package widget

import (
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/animclock"
)

// lazyBenchPage is newLazyPage for a benchmark: a scroll over a lazy
// column of rows, each a box holding a label, hosted on a pinned clock so
// the column holds rows past its reach back.
func lazyBenchPage(b *testing.B, n int) (*Scroll, *Box) {
	b.Helper()
	face := entryFace(b)
	col := NewBox(Column, 4, 0)
	col.SetLazy(true)
	sc := NewScroll(col)
	sc.VerticalOnly = true
	clock := &animClock{cur: time.Unix(1750000000, 0)}
	b.Cleanup(animclock.SetClock(func() time.Time { return clock.cur }))
	b.Cleanup(Host(sc, &clock.clock))
	for i := range n {
		row := NewBox(Row, 0, 2)
		row.AddClass("row")
		title := NewLabel(face, 14, fmt.Sprintf("row %d", i), 0)
		title.AddClass("title")
		row.Append(title, true)
		col.Append(row, false)
	}
	return sc, col
}

// BenchmarkLazyColumnFirstLayout measures the layout of a page whose
// rows are all built and its column lazy, every cascade stale as a
// stylesheet load leaves them: the rows past the reach are held back, so
// the pass styles what it lays out and no more (#577).
func BenchmarkLazyColumnFirstLayout(b *testing.B) {
	LoadStylesheet(`row { padding: 4; } row:hover { background-color: #1a1a1a; } row .title { color: #cccccc; }`)
	b.Cleanup(func() { LoadStylesheet("") })
	sc, col := lazyBenchPage(b, 400)
	r := render.Rect{W: lazyW, H: lazyH}
	SizeWithin(sc, Size{W: lazyW, H: lazyH})
	sc.Arrange(r)
	CollectDamage(sc)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		styleGen.Add(1) // a sheet load's stamp, without re-parsing
		col.InvalidateLayout()
		SizeWithin(sc, Size{W: lazyW, H: lazyH})
		sc.Arrange(r)
		CollectDamage(sc)
	}
}
