package widget

import (
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// restyleGenTree is a column of rows, each a label of class a and one
// of class b, under a stylesheet setting their colours.
func restyleGenTree(t *testing.T, rows int) (root *Box, as, bs []*Label) {
	t.Helper()
	face := testFace(t)
	root = NewBox(Column, 0, 0)
	for i := range rows {
		row := NewBox(Row, 4, 0)
		a := NewLabel(face, 14, "Option "+strconv.Itoa(i), 0)
		a.AddClass("a")
		b := NewLabel(face, 14, "a longer description of what the option does", 0)
		b.AddClass("b")
		row.Append(a, false)
		row.Append(b, true)
		root.Append(row, false)
		as, bs = append(as, a), append(bs, b)
	}
	return root, as, bs
}

func treeMeasureMisses(root Widget) int {
	total := 0
	walkTree(root, func(w Widget, _ int) {
		if n := nodeOf(w); n != nil {
			total += n.measureMisses
		}
	})
	return total
}

// relaidOut lays root out again and returns the measures its cache
// could not answer and the area the next paint repaints.
func relaidOut(root *Box, w, h int) (misses int, damage render.Rect) {
	before := treeMeasureMisses(root)
	SizeWithin(root, Size{W: w, H: h})
	root.Arrange(render.Rect{W: w, H: h})
	rects, _ := CollectDamage(root)
	for _, r := range rects {
		damage = damage.Union(r)
	}
	return treeMeasureMisses(root) - before, damage
}

func TestAColourOnlyStylesheetChangeKeepsEveryMeasureAndRepaintsWhatChanged(t *testing.T) {
	sheet := AddStylesheet(`.a { color: #ff0000; } .b { color: #0000ff; }`, StylePriorityUser)
	t.Cleanup(sheet.Remove)
	root, as, bs := restyleGenTree(t, 30)
	arrangeTree(t, root, 600, 30*24)
	CollectDamage(root)

	sheet.Load(`.a { color: #ff0000; } .b { color: #00ff00; }`)
	misses, damage := relaidOut(root, 600, 30*24)
	if misses != 0 {
		t.Errorf("a colour change measured %d widgets anew, want every measure kept", misses)
	}
	want := render.Rect{}
	for _, b := range bs {
		want = want.Union(b.Bounds())
		if got := b.style(b).Color; got != render.RGB(0, 0xff, 0) {
			t.Fatalf("a b label is %v after the change, want green", got)
		}
	}
	if damage != want {
		t.Errorf("a colour change of the b labels repaints %v, want their %v alone", damage, want)
	}

	sheet.Load(`.a { color: #ff0000; font-size: 20px; } .b { color: #00ff00; }`)
	if misses, _ := relaidOut(root, 600, 30*24); misses == 0 {
		t.Error("a font-size change measured nothing anew")
	}
	if got := as[0].Bounds().H; got < 20 {
		t.Errorf("an a label is %dpx tall after its font grew to 20px", got)
	}
}

func TestAResolvedFallbackFaceMeasuresAndRepaintsEverything(t *testing.T) {
	root, _, _ := restyleGenTree(t, 4)
	arrangeTree(t, root, 600, 4*24)
	CollectDamage(root)
	stampRelayout("test")
	misses, damage := relaidOut(root, 600, 4*24)
	if misses == 0 {
		t.Error("a resolved fallback face measured nothing anew")
	}
	if damage != root.Bounds() {
		t.Errorf("a resolved fallback face repaints %v, want the whole %v", damage, root.Bounds())
	}
}

func TestAVariableChangeRepaintsOnlyWhatReadsIt(t *testing.T) {
	sheet := AddStylesheet(`.col { --ink: #ff0000; } .a { color: var(--ink); } .b { color: #0000ff; }`, StylePriorityUser)
	t.Cleanup(sheet.Remove)
	root, as, _ := restyleGenTree(t, 20)
	root.AddClass("col")
	arrangeTree(t, root, 600, 20*24)
	CollectDamage(root)

	sheet.Load(`.col { --ink: #00ff00; } .a { color: var(--ink); } .b { color: #0000ff; }`)
	misses, damage := relaidOut(root, 600, 20*24)
	if misses != 0 {
		t.Errorf("a variable's colour change measured %d widgets anew, want none", misses)
	}
	want := render.Rect{}
	for _, a := range as {
		want = want.Union(a.Bounds())
		if got := a.style(a).Color; got != render.RGB(0, 0xff, 0) {
			t.Fatalf("an a label is %v after its variable changed, want green", got)
		}
	}
	if damage != want {
		t.Errorf("the variable change repaints %v, want the a labels' %v alone: the column and rows that only pass it down repainted", damage, want)
	}
}

func TestAnItemsDescriptionKeepsItsWrapsAcrossAColourChange(t *testing.T) {
	sheet := AddStylesheet(`.description { color: #ff0000; }`, StylePriorityUser)
	t.Cleanup(sheet.Remove)
	face := testFace(t)
	group := NewItemGroup()
	var descs []*Label
	for i := range 10 {
		it := NewItem(face, "Setting "+strconv.Itoa(i), "What the setting changes, in a sentence long enough to wrap beside the switch")
		it.AddAction(NewSwitch(i%2 == 0))
		group.Append(it)
		descs = append(descs, it.desc)
	}
	root := NewBox(Column, 0, 0)
	root.Append(group, false)
	arrangeTree(t, root, 420, 2000)
	CollectDamage(root)
	sheet.Load(`.description { color: #00ff00; }`)
	if misses, _ := relaidOut(root, 420, 2000); misses != 0 {
		t.Errorf("a colour change measured %d widgets of the items anew, want every measure and wrap kept", misses)
	}
	for _, d := range descs {
		if got := d.style(d).Color; got != render.RGB(0, 0xff, 0) {
			t.Fatalf("a description is %v, want green", got)
		}
	}
}
