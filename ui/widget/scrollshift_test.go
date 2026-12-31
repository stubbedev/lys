package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func arrSum(ws []*Label) int {
	s := 0
	for _, w := range ws {
		s += w.arranges
	}
	return s
}

func longScroll(t testing.TB, rows int) (*Scroll, []*Label) {
	t.Helper()
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	ls := make([]*Label, 0, rows)
	for i := range rows {
		l := NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0)
		ls = append(ls, l)
		col.Append(l, false)
	}
	return NewScroll(col), ls
}

func TestScrollStepArrangesOnlyWhatShows(t *testing.T) {
	sc, ls := longScroll(t, 2000)
	r := render.Rect{W: 800, H: 600}
	SizeWithin(sc, Size{W: 800, H: 600})
	sc.Arrange(r)
	CollectDamage(sc)
	rowH := ls[0].Bounds().H
	visible := (600+2*scrollOverscan+2*(2*14+FocusRingWidth))/rowH + 3
	for step := range 20 {
		sc.SetOffset(0, (step+1)*10)
		before := arrSum(ls)
		sc.Arrange(r)
		if got := arrSum(ls) - before; got > visible {
			t.Fatalf("step %d arranged %d of 2000 rows, want at most %d", step, got, visible)
		}
		CollectDamage(sc)
	}
}

func TestScrollDamageStaysInTheViewport(t *testing.T) {
	sc, _ := longScroll(t, 2000)
	sc.SetMaxContentHeight(200)
	win := render.Rect{W: 800, H: 600}
	root := NewBox(Column, 0, 0).Append(sc, false).Append(NewSpacer(10, 10), false)
	SizeWithin(root, Size{W: 800, H: 600})
	root.Arrange(win)
	CollectDamage(root)
	sc.SetOffset(0, 50)
	root.Arrange(win)
	rects, _ := CollectDamage(root)
	view := sc.Bounds()
	if len(rects) == 0 {
		t.Fatal("a scroll step owed nothing")
	}
	if got := render.UnionAll(rects); got.Intersect(view) != got {
		t.Errorf("damage box %+v escapes the viewport %+v", got, view)
	}
	if got, limit := DamageArea(rects), view.W*view.H; got > limit {
		t.Errorf("damaged %d px, the viewport is %d", got, limit)
	}
}

func TestScrollStepOwesOnlyTheStripWhenItCanMove(t *testing.T) {
	sc, _ := longScroll(t, 2000)
	r := render.Rect{W: 800, H: 600}
	SizeWithin(sc, Size{W: 800, H: 600})
	sc.Arrange(r)
	var damage DamageCollector
	damage.Collect(sc)
	sc.SetOffset(0, 30)
	sc.Arrange(r)
	rects, moves, _ := damage.CollectFrame(sc)
	if len(moves) != 1 || moves[0].DY != -30 || moves[0].DX != 0 {
		t.Fatalf("moves %+v, want the view moved up by 30", moves)
	}
	if got, want := DamageArea(rects), 800*30; got != want {
		t.Errorf("owed %d px (%+v), want the 30 px strip %d", got, rects, want)
	}
}

func TestScrollStepAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	sc, _ := longScroll(t, 2000)
	r := render.Rect{W: 800, H: 600}
	SizeWithin(sc, Size{W: 800, H: 600})
	sc.Arrange(r)
	cv := render.New(make([]byte, render.Stride(800)*600), render.Stride(800), 800, 600)
	var damage DamageCollector
	damage.CollectFrame(sc)
	sc.Paint(cv)
	y := 0
	step := func() {
		y = (y + 7) % 500
		sc.SetOffset(0, y)
		sc.Arrange(r)
		damage.CollectFrame(sc)
		prev := cv.PushClipDevice(render.Rect{Y: 560, W: 800, H: 40})
		sc.Paint(cv)
		cv.PopClip(prev)
	}
	for range 200 {
		step()
	}
	const budget = 0
	if allocs := testbuild.AllocsPerRun(200, step); allocs > budget {
		t.Errorf("a scroll step allocates %v, budget %d", allocs, budget)
	}
}

func TestCulledRowsAnswerWhereTheyAre(t *testing.T) {
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	var inner []*Label
	var rows []*Box
	for i := range 400 {
		l := NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0)
		inner = append(inner, l)
		row := NewBox(Row, 0, 4).Append(l, false)
		rows = append(rows, row)
		col.Append(row, false)
	}
	sc := NewScroll(col)
	r := render.Rect{W: 400, H: 300}
	SizeWithin(sc, Size{W: 400, H: 300})
	sc.Arrange(r)
	CollectDamage(sc)
	start := make([]render.Rect, len(inner))
	for i, l := range inner {
		start[i] = l.Bounds()
	}
	far := ArrangeCount(rows[300])
	for step := 1; step <= 30; step++ {
		sc.SetOffset(0, step*17)
		sc.Arrange(r)
		CollectDamage(sc)
	}
	if ArrangeCount(rows[300]) != far {
		t.Fatal("a row far below the view was arranged")
	}
	for _, i := range []int{0, 5, 200, 399} {
		want := start[i]
		want.Y -= 30 * 17
		if got := inner[i].Bounds(); got != want {
			t.Errorf("row %d's label reads %+v, want %+v", i, got, want)
		}
	}
	mid := Point{X: 20, Y: 150}
	if hit, ok := sc.HitTest(mid).(*Box); ok {
		if !hit.Bounds().Contains(mid.X, mid.Y) {
			t.Errorf("hit a box at %+v that does not hold %+v", hit.Bounds(), mid)
		}
	}
}

type recycledRows struct {
	face render.Font
	made *int
}

func (m recycledRows) Len() int { return 100000 }
func (m recycledRows) Row(i int) *Label {
	*m.made++
	return NewLabel(TextFace{Font: m.face, Px: 14}, fmt.Sprintf("row %d", i), 0)
}

func TestListRebuildsNoRowItJustShowed(t *testing.T) {
	made := 0
	l := NewList[*Label](recycledRows{face: entryFace(t), made: &made}, 24)
	r := render.Rect{W: 600, H: 600}
	SizeWithin(l, Size{W: 600, H: 600})
	l.Arrange(r)
	CollectDamage(l)
	l.setOffset(24 * 3)
	l.Arrange(r)
	before := made
	for range 10 {
		l.setOffset(0)
		l.Arrange(r)
		l.setOffset(24 * 3)
		l.Arrange(r)
	}
	if got := made - before; got != 0 {
		t.Errorf("scrolling back and forth built %d rows, want none", got)
	}
}

func TestListStepOwesItsStripAndKeepsRowsInOrder(t *testing.T) {
	made := 0
	l := NewList[*Label](recycledRows{face: entryFace(t), made: &made}, 24)
	r := render.Rect{W: 600, H: 600}
	SizeWithin(l, Size{W: 600, H: 600})
	l.Arrange(r)
	var damage DamageCollector
	damage.Collect(l)
	l.setOffset(48)
	l.Arrange(r)
	rects, moves, _ := damage.CollectFrame(l)
	if len(moves) != 1 || moves[0].DY != -48 {
		t.Fatalf("moves %+v, want the rows moved up by 48", moves)
	}
	if got := render.UnionAll(rects); got.Intersect(r) != got {
		t.Errorf("damage %+v escapes the list", got)
	}
	last := -1
	for _, k := range l.Children() {
		idx := k.(*listRow).idx
		if idx <= last {
			t.Fatalf("children out of order: %d after %d", idx, last)
		}
		last = idx
	}
}

func TestListStepAllocatesNothingAcrossRowsItHolds(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	made := 0
	l := NewList[*Label](recycledRows{face: entryFace(t), made: &made}, 24)
	r := render.Rect{W: 600, H: 600}
	SizeWithin(l, Size{W: 600, H: 600})
	l.Arrange(r)
	var damage DamageCollector
	y := 0
	step := func() {
		y = 24 - y
		l.setOffset(y)
		l.Arrange(r)
		damage.CollectFrame(l)
	}
	for range 20 {
		step()
	}
	const budget = 0
	if allocs := testbuild.AllocsPerRun(100, step); allocs > budget {
		t.Errorf("a list step over held rows allocates %v, budget %d", allocs, budget)
	}
}

func TestAScrollOverAShapedBackdropDoesNotMove(t *testing.T) {
	loadCSS(t, `.round { border-radius: 12px; background-color: #222222; }
		.grad { background-image: linear-gradient(red, blue); }`)
	for name, build := range map[string]func(sc *Scroll) Widget{
		"rounded corners behind": func(sc *Scroll) Widget {
			b := NewBox(Column, 0, 0).Append(sc, true)
			b.AddClass("round")
			return b
		},
		"a gradient behind": func(sc *Scroll) Widget {
			b := NewBox(Column, 0, 0).Append(sc, true)
			b.AddClass("grad")
			return b
		},
	} {
		sc, _ := longScroll(t, 100)
		root := build(sc)
		r := render.Rect{W: 300, H: 200}
		SizeWithin(root, Size{W: 300, H: 200})
		root.Arrange(r)
		var damage DamageCollector
		damage.Collect(root)
		sc.SetOffset(0, 40)
		root.Arrange(r)
		rects, moves, _ := damage.CollectFrame(root)
		if len(moves) != 0 {
			t.Errorf("%s: moved %+v", name, moves)
		}
		if got := render.UnionAll(rects); got.Intersect(sc.Bounds()) != sc.Bounds() {
			t.Errorf("%s: owes %+v, want the whole view %+v", name, got, sc.Bounds())
		}
	}
}

type baseRow struct {
	Base
	arranges *int
}

func (r *baseRow) Measure(axis Axis, _ int) Sizes {
	if axis == Row {
		return FixedSizes(200)
	}
	return FixedSizes(20)
}

func (r *baseRow) Arrange(rect render.Rect) {
	*r.arranges++
	r.ArrangeSelf(rect)
}

func (r *baseRow) Paint(cv *render.Canvas) { cv.FillRect(r.Bounds(), render.RGB(40, 60, 80)) }

func (r *baseRow) HitTest(p Point) Widget { return r.HitLeaf(r, p) }

func baseRowScroll(declared bool) (*Scroll, *int) {
	arranges := 0
	col := NewBox(Column, 0, 0)
	for range 2000 {
		row := &baseRow{arranges: &arranges}
		if declared {
			row.SetInkBounds(render.Insets{})
		}
		col.Append(row, false)
	}
	return NewScroll(col), &arranges
}

func TestAScrollOfBaseRowsThatDeclareTheirInkMovesAndArrangesWhatShows(t *testing.T) {
	sc, arranges := baseRowScroll(true)
	r := render.Rect{W: 400, H: 300}
	SizeWithin(sc, Size{W: 400, H: 300})
	sc.Arrange(r)
	var damage DamageCollector
	damage.CollectFrame(sc)
	visible := (300+2*scrollOverscan)/20 + 3
	for step := 1; step <= 10; step++ {
		sc.SetOffset(0, step*10)
		before := *arranges
		sc.Arrange(r)
		if got := *arranges - before; got > visible {
			t.Fatalf("step %d arranged %d of 2000 rows, want at most %d", step, got, visible)
		}
		rects, moves, _ := damage.CollectFrame(sc)
		if len(moves) != 1 || moves[0].DY != -10 {
			t.Fatalf("step %d: moves %+v, want the view copied up by 10", step, moves)
		}
		if got, want := DamageArea(rects), 400*10; got > want {
			t.Fatalf("step %d owed %d px, want the 10 px strip %d", step, got, want)
		}
	}
}

func TestAScrollOfBaseRowsThatDeclareNothingMovesAndArrangesThemAll(t *testing.T) {
	sc, arranges := baseRowScroll(false)
	r := render.Rect{W: 400, H: 300}
	SizeWithin(sc, Size{W: 400, H: 300})
	sc.Arrange(r)
	var damage DamageCollector
	damage.CollectFrame(sc)
	sc.SetOffset(0, 10)
	before := *arranges
	sc.Arrange(r)
	if got := *arranges - before; got != 2000 {
		t.Errorf("arranged %d of 2000 rows, want them all: rows that may paint anywhere are never culled", got)
	}
	rects, moves, _ := damage.CollectFrame(sc)
	if len(moves) != 1 || moves[0].DY != -10 {
		t.Fatalf("moves %+v, want the view copied up by 10: the scroll clips what its rows paint", moves)
	}
	if got, want := DamageArea(rects), 400*10; got > want {
		t.Errorf("owed %d px, want the 10 px strip %d", got, want)
	}
}

func TestAnOverlappingSiblingIsOwedWhereItStandsAndWhereTheMoveCarriedIt(t *testing.T) {
	loadCSS(t, `.over { position: absolute; left: 10px; top: 10px; background-color: #ff0000; }`)
	sc, _ := longScroll(t, 100)
	over := NewBox(Column, 0, 0)
	over.AddClass("over")
	over.SetSizeRequest(50, 50)
	root := NewBox(Column, 0, 0).Append(sc, true).Append(over, false)
	moves, painted := movedFrame(t, root, 300, 200, 120, func() { sc.SetOffset(0, 40) })
	if len(moves) != 1 || moves[0].DY != -40 {
		t.Fatalf("moves %+v, want the view moved up by 40", moves)
	}
	if limit := 300*40 + 2*50*50; painted > limit {
		t.Errorf("repainted %d px, want the strip and the sibling twice, at most %d", painted, limit)
	}
}

// A restyle from above that changes nothing, after scroll steps left
// rows out of view culled where the cull found them, lays those rows out
// again without owing the view the places they were culled at: they
// never painted there.
func TestARestyleOverCulledRowsOwesTheViewNothing(t *testing.T) {
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	for i := range 200 {
		row := NewBox(Row, 4, 0)
		row.Append(NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0), true)
		row.Append(NewLabel(TextFace{Font: face, Px: 14}, "value", 0), false)
		col.Append(row, false)
	}
	sc := NewScroll(col)
	r := render.Rect{W: 400, H: 300}
	root := NewBox(Column, 0, 0).Append(sc, true)
	frame := func() []render.Rect {
		for range 2 {
			SizeWithin(root, Size{W: r.W, H: r.H})
			root.Arrange(r)
		}
		rects, _, _ := (&DamageCollector{}).CollectFrame(root)
		return rects
	}
	frame()
	for range 40 {
		sc.ScrollPixels(0, 20)
		frame()
	}
	sc.SetOffset(0, 0)
	frame()
	if got := frame(); len(got) != 0 {
		t.Fatalf("a settled scroll owes %v", got)
	}
	restyleSubtree(root)
	if got := frame(); len(got) != 0 {
		t.Errorf("a restyle that changed nothing owes %v", got)
	}
}

func TestAScrollInARevealerMovesOnlyWhileTheRevealerRestsShown(t *testing.T) {
	sc, _ := longScroll(t, 2000)
	rev := NewRevealer(sc)
	rev.SetDuration(0)
	rev.SetRevealed(true)
	root := NewBox(Column, 0, 0).Append(rev, true)
	r := render.Rect{W: 800, H: 600}
	buf := make([]byte, render.Stride(r.W)*r.H)
	var damage DamageCollector
	frame := func(y int) []ScrollMove {
		sc.SetOffset(0, y)
		SizeWithin(root, Size{W: r.W, H: r.H})
		root.Arrange(r)
		_, moves, _ := damage.CollectFrame(root)
		PaintRoot(render.New(buf, render.Stride(r.W), r.W, r.H), root)
		return moves
	}
	frame(0)
	if moves := frame(30); len(moves) != 1 || moves[0].DY != -30 {
		t.Errorf("a step under a revealer at rest moved %+v, want the view moved up by 30", moves)
	}
	rev.setProgress(0.5)
	if moves := frame(60); len(moves) != 0 {
		t.Errorf("a step under a fading revealer moved %+v, want the view repainted through its layer", moves)
	}
	rev.land(1)
	frame(60)
	if moves := frame(90); len(moves) != 1 || moves[0].DY != -30 {
		t.Errorf("a step once the revealer landed moved %+v, want the view moved up by 30", moves)
	}
}

func TestAScrollInTheLayoutShowingMoves(t *testing.T) {
	sc, _ := longScroll(t, 2000)
	wide, narrow := NewBox(Row, 0, 0).Append(sc, true), NewOverlay()
	narrow.Append(sc)
	const breakpoint = 500
	root := NewBox(Column, 0, 0).Append(NewAdaptive(func(_, w int) int {
		if w < breakpoint {
			return 1
		}
		return 0
	}, []Widget{wide, narrow}, sc), true)
	var damage DamageCollector
	for _, w := range []int{800, 400} {
		r := render.Rect{W: w, H: 600}
		buf := make([]byte, render.Stride(r.W)*r.H)
		frame := func(y int) []ScrollMove {
			sc.SetOffset(0, y)
			SizeWithin(root, Size{W: r.W, H: r.H})
			root.Arrange(r)
			_, moves, _ := damage.CollectFrame(root)
			PaintRoot(render.New(buf, render.Stride(r.W), r.W, r.H), root)
			return moves
		}
		frame(0)
		if moves := frame(30); len(moves) != 1 || moves[0].DY != -30 {
			t.Errorf("a step in a window %d wide moved %+v, want the view moved up by 30", w, moves)
		}
	}
}

// A view whose edges lie between device pixels shares those pixels with
// what lies beside it, which a step leaves where it is.
func TestAStepLeavesThePixelsAViewSharesWithItsSiblings(t *testing.T) {
	const w, h, edge, step = 200, 300, 21, 20
	const viewW, viewH = w - 2*edge, h - 2*edge
	for _, scale := range []struct{ num, rim int }{{120, 0}, {150, 4}, {180, 2}} {
		num := scale.num
		list := NewList[*Box](labelledRows{face: entryFace(t)}, 24)
		list.SetVariedHeights(true)
		base, _ := offsetLabels(t, 60, -1)
		scroll, _ := longScroll(t, 60)
		scroll.ShowBars = false
		for _, view := range []struct {
			name string
			w    Widget
			by   func(dy int)
		}{
			{"list", list, func(dy int) { list.ScrollPixels(0, float64(dy)) }},
			{"base", base, base.scrollBy},
			{"scroll", scroll, func(dy int) { scroll.ScrollPixels(0, float64(dy)) }},
		} {
			t.Run(fmt.Sprintf("%s at %d/120", view.name, num), func(t *testing.T) {
				swatch := func() Widget {
					s := &markedSwatch{color: render.RGB(200, 0, 0)}
					s.SetSizeRequest(edge, edge)
					return s
				}
				middle := NewBox(Row, 0, 0).Append(swatch(), false).Append(view.w, true).Append(swatch(), false)
				root := NewBox(Column, 0, 0).Append(swatch(), false).Append(middle, true).Append(swatch(), false)
				by := func(dy int) func() { return func() { view.by(dy) } }
				limit := (viewW*step + 2*scale.rim*(viewW+viewH)) * num * num / (120 * 120)
				for i, f := range movedFrames(t, root, w, h, num, by(3*step), by(-step), by(step))[1:] {
					if len(f.moves) != 1 || f.painted > limit {
						t.Errorf("step %d moved %+v and painted %d px, want one move and no more than the strip it exposed and the view's rim, %d", i, f.moves, f.painted, limit)
					}
				}
			})
		}
	}
}

// A row's box the view scrolled past stands where it was arranged once
// the view is back: it is shown there again, not left out.
func TestARowBoxScrolledPastAndBackOwesItsRepaints(t *testing.T) {
	col := NewBox(Column, 0, 0)
	leaf := NewSpacer(40, 20)
	// Unbounded ink has the scroll visit every row, culling those out
	// of view one by one.
	col.Append(newStub(40, 20), false)
	col.Append(NewBox(Row, 0, 0).Append(leaf, false), false)
	for range 200 {
		col.Append(NewBox(Row, 0, 0).Append(NewSpacer(40, 20), false), false)
	}
	sc := NewScroll(col)
	settled(t, pinAnimClock(t).still(), sc)
	scroll := func(offset int) {
		sc.SetOffset(0, offset)
		layOut(sc)
		CollectDamage(sc)
	}
	owed := func() int {
		leaf.Invalidate()
		layOut(sc)
		rects, _ := CollectDamage(sc)
		return DamageArea(rects)
	}
	scroll(2000)
	scroll(0)
	if got := owed(); got == 0 {
		t.Error("a repaint of a row scrolled back into view owes nothing")
	}
	scroll(2000)
	if got := owed(); got != 0 {
		t.Errorf("a repaint of a row scrolled out of view owes %d px", got)
	}
}
