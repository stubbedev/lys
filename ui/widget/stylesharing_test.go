package widget

import (
	"fmt"
	"runtime"
	"testing"
	"time"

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

// sharingRows is a column of n rows alike, the way a file list or a
// settings page builds them.
func sharingRows(t *testing.T, n int) *Box {
	t.Helper()
	face := entryFace(t)
	col := NewBox(Column, 0, 0)
	col.AddClass("rows")
	for i := range n {
		col.Append(sharingRow(face, i), false)
	}
	return col
}

// sharingRow is a row of a name, a size and a badge.
func sharingRow(face *render.Typeface, i int) *Box {
	row := NewBox(Row, 4, 4)
	row.AddClass("row")
	name := NewLabel(TextFace{Font: face, Px: 13}, fmt.Sprintf("entry %d", i), 0)
	name.AddClass("name")
	size := NewLabel(TextFace{Font: face, Px: 13}, "4 kB", 0)
	size.AddClass("size")
	row.Append(name, true)
	row.Append(size, false)
	row.Append(NewBadge(face, "new"), false)
	return row
}

// laidOutRows hosts rows under the sharing sheet and lays them out.
func laidOutRows(t *testing.T, col *Box) {
	t.Helper()
	attachSheet(t, col, NewStylesheet(sharingCSS, StylePriorityApplication))
	t.Cleanup(Host(col, anim.NewClock(time.Now)))
	SizeWithin(col, Size{W: 600, H: 4000})
	col.Arrange(render.Rect{W: 600, H: 4000})
}

func TestIdenticalNewRowsComputeTheirStylesOnce(t *testing.T) {
	few, many := sharingRows(t, 4), sharingRows(t, 40)
	laidOutRows(t, few)
	laidOutRows(t, many)
	if got, want := CascadeCount(many), CascadeCount(few); got != want {
		t.Errorf("40 rows alike ran the cascade %d times, 4 ran it %d: identical rows past the first of each position and parity must share it", got, want)
	}
	if got, limit := CascadeCount(many), 1+3*6; got > limit {
		t.Errorf("40 rows ran the cascade %d times, want at most %d: the column once, and each node of a row once for the first row, once for an odd row and once for an even one", got, limit)
	}
}

func TestIdenticalNewRowsAllocateWithinBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	laidOutRows(t, sharingRows(t, 50))
	cost := func(n int) uint64 {
		runtime.GC()
		return testbuild.Mallocs(func() { laidOutRows(t, sharingRows(t, n)) })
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
			name := NewLabel(TextFace{Font: face, Px: 13}, "entry", 0)
			name.AddClass("name")
			row.Append(name, false)
			col.Append(row, false)
		}
		outer.Append(col, false)
		cols = append(cols, col)
	}
	attachSheet(t, outer, NewStylesheet(`
		.col { container-type: inline-size; }
		.name { color: #0000ff; }
		@container (min-width: 300px) { .name { color: #ff0000; } }
	`, StylePriorityApplication))
	t.Cleanup(Host(outer, anim.NewClock(time.Now)))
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
	attachSheet(t, col, NewStylesheet(`.row:nth-child(even)::before { content: "even"; } .row::after { content: "row"; }`, StylePriorityApplication))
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

// hoverRows hosts a column of n sharing rows inside an outer box that
// holds the sharing sheet and css, and lays them out.
func hoverRows(t *testing.T, css string, n int) (outer, col *Box) {
	t.Helper()
	col = sharingRows(t, n)
	outer = NewBox(Column, 0, 0)
	outer.Append(col, false)
	attachSheet(t, outer, NewStylesheet(sharingCSS+css, StylePriorityApplication))
	t.Cleanup(Host(outer, anim.NewClock(time.Now)))
	relayOut(outer)
	return outer, col
}

func relayOut(w Widget) {
	SizeWithin(w, Size{W: 600, H: 4000})
	w.Arrange(render.Rect{W: 600, H: 4000})
}

func TestRowsAddedUnderAHoverNoRuleReadsThereShareAsUnhovered(t *testing.T) {
	face := entryFace(t)
	type work struct {
		cascades int
		mallocs  uint64
	}
	added := func(hovered bool) work {
		outer, col := hoverRows(t, `.row:hover { background: #00ff00; }`, 4)
		if hovered {
			setHoverChain(nil, col)
			relayOut(outer)
		}
		before := CascadeCount(outer)
		runtime.GC()
		mallocs := testbuild.Mallocs(func() {
			for i := range 8 {
				col.Append(sharingRow(face, 4+i), false)
			}
			relayOut(outer)
		})
		return work{CascadeCount(outer) - before, mallocs}
	}
	added(true)
	plain, under := added(false), added(true)
	if under.cascades != plain.cascades {
		t.Errorf("8 rows added under a hovered column ran the cascade %d times, %d unhovered: a :hover no rule reads on the column must not keep its rows from sharing", under.cascades, plain.cascades)
	}
	if !testbuild.AllocBudgetsHold {
		return
	}
	const slack = 32
	if under.mallocs > plain.mallocs+slack {
		t.Errorf("8 rows added under a hovered column allocated %d times, %d unhovered (slack %d)", under.mallocs, plain.mallocs, slack)
	}
}

func TestARuleReadingAnAncestorsStateRestylesItsSubjectAsTheStateFlips(t *testing.T) {
	nameOf := func(w Widget) Widget {
		if w == nil {
			return nil
		}
		return w.(*Box).Children()[0]
	}
	hoverName := func(old, new Widget) { setHoverChain(nameOf(old), nameOf(new)) }
	disable := func(old, new Widget) {
		if old != nil {
			old.(*Box).SetEnabled(true)
		}
		if new != nil {
			new.(*Box).SetEnabled(false)
		}
	}
	for _, c := range []struct {
		name, css string
		flip      func(old, new Widget)
		onGreen   bool
	}{
		{"hover", `.row:hover > .name { color: #00ff00; }`, setHoverChain, true},
		{"hover in :is()", `.row:is(:hover) > .name { color: #00ff00; }`, setHoverChain, true},
		{"hover under :not()", `.row:not(:hover) > .name { color: #00ff00; }`, setHoverChain, false},
		{"hover two levels up", `.rows > .row:hover .name { color: #00ff00; }`, setHoverChain, true},
		{"hover on a scope's root", `@scope (.row:hover) { .name { color: #00ff00 !important; } }`, setHoverChain, true},
		{"hover on a scope's limit", `@scope (.rows) to (.row:hover) { .name { color: #00ff00 !important; } }`, setHoverChain, false},
		{":enabled", `.row:enabled > .name { color: #00ff00; }`, disable, false},
		{"hover on the subject", `.row > .name:hover { color: #00ff00; }`, hoverName, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			outer, col := hoverRows(t, c.css, 4)
			check := func(on Widget) {
				t.Helper()
				for i, r := range col.Children() {
					name := nameOf(r)
					green := nodeOf(name).style(name).Color == render.RGB(0, 255, 0)
					if want := (r == on) == c.onGreen; green != want {
						t.Errorf("row %d's name is green %v, want %v", i+1, green, want)
					}
				}
			}
			rows := col.Children()
			check(nil)
			c.flip(nil, rows[1])
			check(rows[1])
			c.flip(rows[1], rows[2])
			check(rows[2])
			col.Append(sharingRow(entryFace(t), 4), false)
			relayOut(outer)
			check(rows[2])
			fresh := col.Children()[4]
			c.flip(rows[2], fresh)
			relayOut(outer)
			check(fresh)
			c.flip(fresh, nil)
			check(nil)
		})
	}
}

// A stylesheet attached to a subtree of another tree and released again
// rebuilds the cascade but styles nothing of these rows, so rows added
// after it share the styles their classes kept (#577); installing a
// sheet changes what every row matches, so they cascade anew.
func TestKeptStylesOutliveASheetAttachedElsewhere(t *testing.T) {
	face := entryFace(t)
	col := sharingRows(t, 4)
	laidOutRows(t, col)
	added := func(i int) int {
		row := sharingRow(face, i)
		col.Append(row, false)
		relayOut(col)
		return CascadeCount(row)
	}
	elsewhere := NewBox(Column, 0, 0)
	scoped := NewStylesheet(`.row { padding: 11px; }`, StylePriorityApplication)
	elsewhere.AttachStylesheet(scoped)
	if got := added(4); got != 0 {
		t.Errorf("a row added while a sheet styles another tree ran the cascade %d times, want its class's kept style", got)
	}
	elsewhere.DetachStylesheet(scoped)
	if got := added(5); got != 0 {
		t.Errorf("a row added after a sheet styling another tree was released ran the cascade %d times, want its class's kept style", got)
	}
	installed := AddStylesheet(`.size { letter-spacing: 1px; }`, StylePriorityApplication)
	t.Cleanup(installed.Remove)
	before := CascadeCount(col)
	relayOut(col)
	if CascadeCount(col) == before {
		t.Error("the rows ran no cascade after a sheet was installed, want them matched against it")
	}
}
