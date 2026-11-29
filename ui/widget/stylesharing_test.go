package widget

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// sharingCSS styles rows through variables, a transition, a position,
// a parity and an ancestor's parity, so a shared style must tell
// apart what each of them tells apart.
const sharingCSS = `
.rows { --accent: #3584e4; --pad: 4px; --ease: ease-out; }
.row { padding: var(--pad); background: var(--accent); border-radius: 4px; transition: background-color 200ms var(--ease); }
.row:first-child { margin-top: 2px; }
.row:nth-child(even) { opacity: 0.5; }
.row:nth-child(even) .name { color: #ff0000; }
.row.picked { padding: 9px; }
.name { color: var(--accent); }
.size { font-size: 0.9em; }
`

// sharingRows is a column of n rows alike: a box of a name, a size and
// a badge, the way a file list or a settings page builds them.
func sharingRows(t *testing.T, n int) *Box {
	t.Helper()
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	col.AddClass("rows")
	for i := range n {
		row := NewBox(Row, 4, 4)
		row.AddClass("row")
		name := NewLabel(face, 13, fmt.Sprintf("entry %d", i), 0)
		name.AddClass("name")
		size := NewLabel(face, 13, "4 kB", 0)
		size.AddClass("size")
		row.Append(name, true)
		row.Append(size, false)
		row.Append(NewBadge(face, "new"), false)
		col.Append(row, false)
	}
	return col
}

// laidOutRows hosts rows under the sharing sheet and lays them out.
func laidOutRows(t *testing.T, col *Box) {
	t.Helper()
	col.AttachStylesheet(NewStylesheet(sharingCSS, StylePriorityApplication))
	t.Cleanup(Host(col, new(anim.Clock)))
	SizeWithin(col, Size{W: 600, H: 4000})
	col.Arrange(render.Rect{W: 600, H: 4000})
}

// cascadesIn counts the restyles under w that ran the cascade.
func cascadesIn(w Widget) int {
	n := 0
	walkTree(w, func(k Widget, _ int) {
		if kn := nodeOf(k); kn != nil {
			n += kn.cascades
		}
	})
	return n
}

func TestIdenticalNewRowsComputeTheirStylesOnce(t *testing.T) {
	few, many := sharingRows(t, 4), sharingRows(t, 40)
	laidOutRows(t, few)
	laidOutRows(t, many)
	if got, want := cascadesIn(many), cascadesIn(few); got != want {
		t.Errorf("40 rows alike ran the cascade %d times, 4 ran it %d: identical rows past the first of each position and parity must share it", got, want)
	}
	if got, limit := cascadesIn(many), 1+3*6; got > limit {
		t.Errorf("40 rows ran the cascade %d times, want at most %d: the column once, and each node of a row once for the first row, once for an odd row and once for an even one", got, limit)
	}
}

func TestIdenticalNewRowsAllocateWithinBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	laidOutRows(t, sharingRows(t, 4))
	cost := func(n int) uint64 {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		laidOutRows(t, sharingRows(t, n))
		runtime.ReadMemStats(&after)
		return after.Mallocs - before.Mallocs
	}
	small, big := cost(10), cost(50)
	const budget = 40
	if perRow := (big - small) / 40; perRow > budget {
		t.Errorf("a row of six nodes allocates %d times to build, style and lay out, budget %d", perRow, budget)
	}
}

func TestSharedStylesKeepWhatTellsRowsApart(t *testing.T) {
	col := sharingRows(t, 6)
	rows := col.Children()
	rows[3].(*Box).AddClass("picked")
	laidOutRows(t, col)
	for i, r := range rows {
		v := nodeOf(r).style(r)
		even := i%2 == 1
		if got := v.Has(style.PropOpacity); got != even {
			t.Errorf("row %d sets opacity %v, want %v", i+1, got, even)
		}
		if got := v.Has(style.PropMarginTop) && v.Margin.Top == 2; got != (i == 0) {
			t.Errorf("row %d has the first row's margin: %v", i+1, got)
		}
		picked := v.Padding.Top == 9
		if picked != (i == 3) {
			t.Errorf("row %d picked padding %v, want %v", i+1, picked, i == 3)
		}
		name := r.(*Box).Children()[0]
		red := nodeOf(name).style(name).Color == render.RGB(255, 0, 0)
		if red != even {
			t.Errorf("row %d's name is red %v, want %v: a cousin took a style its parent's parity does not give", i+1, red, even)
		}
		if !v.Transition.Active() {
			t.Errorf("row %d lost its transition", i+1)
		}
	}
}

func TestASharedStyleFollowsAStateChange(t *testing.T) {
	col := sharingRows(t, 5)
	laidOutRows(t, col)
	rows := col.Children()
	nodeOf(rows[2]).SetClass("picked", true)
	for i, r := range rows {
		picked := nodeOf(r).style(r).Padding.Top == 9
		if picked != (i == 2) {
			t.Errorf("after picking row 3, row %d is picked %v", i+1, picked)
		}
	}
	nodeOf(rows[2]).SetClass("picked", false)
	if nodeOf(rows[2]).style(rows[2]).Padding.Top == 9 {
		t.Error("row 3 kept the picked padding once unpicked")
	}
}

func TestAnInlineVariableReachesOnlyItsRowsChildren(t *testing.T) {
	col := sharingRows(t, 4)
	rows := col.Children()
	rows[2].(*Box).SetInlineStyle("--accent: #0000ff;")
	laidOutRows(t, col)
	for i, r := range rows {
		if i%2 == 1 {
			continue
		}
		name := r.(*Box).Children()[0]
		blue := nodeOf(name).style(name).Color == render.RGB(0, 0, 255)
		if blue != (i == 2) {
			t.Errorf("row %d's name is blue %v, want %v", i+1, blue, i == 2)
		}
	}
}

func TestRowsUnderQueryContainersOfTwoSizesTakeEachTheirOwnStyle(t *testing.T) {
	face := entryFace(t)
	outer := NewBox(Row, 0, 0)
	var cols []*Box
	for _, w := range []int{200, 400} {
		col := NewBox(Column, 0, 0)
		col.AddClass("col")
		col.SetSizeRequest(w, -1)
		for range 3 {
			row := NewBox(Row, 0, 0)
			row.AddClass("row")
			name := NewLabel(face, 13, "entry", 0)
			name.AddClass("name")
			row.Append(name, false)
			col.Append(row, false)
		}
		outer.Append(col, false)
		cols = append(cols, col)
	}
	outer.AttachStylesheet(NewStylesheet(`
		.col { container-type: inline-size; }
		.name { color: #0000ff; }
		@container (min-width: 300px) { .name { color: #ff0000; } }
	`, StylePriorityApplication))
	t.Cleanup(Host(outer, new(anim.Clock)))
	settle(t, outer, 600, 400)
	for i, col := range cols {
		for _, row := range col.Children() {
			name := row.(*Box).Children()[0]
			red := nodeOf(name).style(name).Color == render.RGB(255, 0, 0)
			if red != (i == 1) {
				t.Errorf("a name in the %dpx container is red %v, want %v", col.Bounds().W, red, i == 1)
			}
		}
	}
}

func TestSharedRowsKeepTheirOwnPseudoElements(t *testing.T) {
	col := sharingRows(t, 4)
	col.AttachStylesheet(NewStylesheet(`.row:nth-child(even)::before { content: "even"; } .row::after { content: "row"; }`, StylePriorityApplication))
	laidOutRows(t, col)
	for i, r := range col.Children() {
		want := ""
		if i%2 == 1 {
			want = "even"
		}
		if got := PseudoContent(r, "before"); got != want {
			t.Errorf("row %d ::before %q, want %q", i+1, got, want)
		}
		if got := PseudoContent(r, "after"); got != "row" {
			t.Errorf("row %d ::after %q, want %q", i+1, got, "row")
		}
	}
}
