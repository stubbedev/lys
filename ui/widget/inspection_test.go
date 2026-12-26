package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/internal/style"
)

const inspectW, inspectH = 400, 300

// inspectFrame is one frame of root: laid out, its damage collected and
// painted.
func inspectFrame(root Widget) {
	ArrangeOwn(root, render.Rect{W: inspectW, H: inspectH})
	CollectDamage(root)
	cv := render.New(make([]uint8, inspectW*inspectH*4), render.Stride(inspectW), inspectW, inspectH)
	PaintRoot(cv, root)
}

// inspecting inspects root from here to the end of the test.
func inspecting(t *testing.T, root Widget) *Inspection {
	t.Helper()
	i := Inspect(root)
	i.Read(root)
	t.Cleanup(i.End)
	return i
}

// inspectPass is a frame of root as i follows it.
func inspectPass(i *Inspection, root Widget) []Inspected {
	i.Painting()
	inspectFrame(root)
	return i.Read(root)
}

func inspectedOf(t *testing.T, list []Inspected, w Widget) Inspected {
	t.Helper()
	at := slices.IndexFunc(list, func(in Inspected) bool { return in.Widget == w })
	if at < 0 {
		t.Fatalf("the reading holds no %T", w)
	}
	return list[at]
}

func workOf(list []Inspected) Work {
	var sum Work
	for _, in := range list {
		sum = sum.Plus(in.Work)
	}
	return sum
}

// inspectedForm is a button and a label in a column.
func inspectedForm(t *testing.T) (root *Box, btn *Button, inside, beside *Label) {
	t.Helper()
	face := TextFace{Font: testFace(t), Px: 14}
	inside = NewLabel(face, "Save", render.RGB(0, 0, 0))
	btn = NewButton(inside, 8, 6)
	beside = NewLabel(face, "Name", render.RGB(0, 0, 0))
	root = NewBox(Column, 4, 0)
	root.Append(btn, false)
	root.Append(beside, false)
	return root, btn, inside, beside
}

// A known change costs what the counters say it did, charged to the
// widgets that did it: the changed label measures and arranges, a
// button's content is taken in, and the widget beside costs nothing.
func TestAnInspectionChargesAChangeToTheWidgetsThatDidTheWork(t *testing.T) {
	root, btn, inside, beside := inspectedForm(t)
	inspectFrame(root)
	i := inspecting(t, root)

	counters := []func(Widget) int{MeasureCount, ArrangeCount, RestyleCount}
	var before, after [3]int
	for k, count := range counters {
		before[k] = count(root)
	}
	inside.SetText("Save everything")
	list := inspectPass(i, root)
	for k, count := range counters {
		after[k] = count(root) - before[k]
	}

	total := workOf(list)
	if got := [3]int{total.Measures, total.Arranges, total.Restyles}; got != after {
		t.Errorf("the reading counts %v measures, arranges and restyles, the counters %v", got, after)
	}
	if got := inspectedOf(t, list, inside).Work; got.Measures == 0 || got.Paints != 1 {
		t.Errorf("the changed label cost %+v, want measures and one paint", got)
	}
	if got := inspectedOf(t, list, beside).Work; got.Measures != 0 {
		t.Errorf("the label beside cost %+v, want no measure", got)
	}
	if total.Paints != 4 {
		t.Errorf("%d widgets painted, want the column, the button and both labels", total.Paints)
	}
	if root.scratch().paints[nodeOf(btn)] != 0 {
		t.Error("reading kept the paints it reported")
	}
	if got := workOf(inspectPass(i, root)); got.Measures != 0 || got.Restyles != 0 {
		t.Errorf("a frame after no change measured or restyled: %+v", got)
	}
}

// A pass whose paint was refused counts what the next one paints alone.
func TestAPaintThatWasNotShownIsNotCounted(t *testing.T) {
	root, btn, _, _ := inspectedForm(t)
	inspectFrame(root)
	i := inspecting(t, root)
	i.Painting()
	inspectFrame(root)
	if got := inspectedOf(t, inspectPass(i, root), btn).Work.Paints; got != 1 {
		t.Errorf("the button painted %d times in the frame shown, want 1", got)
	}
}

// A widget new to the tree is charged all it did, and one that left it is
// read no more.
func TestAnInspectionFollowsWidgetsThatComeAndGo(t *testing.T) {
	root, _, _, beside := inspectedForm(t)
	inspectFrame(root)
	i := inspecting(t, root)
	added := NewLabel(TextFace{Font: testFace(t), Px: 14}, "New", 0)
	root.Append(added, false)
	root.Remove(beside)
	list := inspectPass(i, root)
	if got := inspectedOf(t, list, added).Work; got.Measures != nodeOf(added).measureMisses || got.Measures == 0 {
		t.Errorf("the new label is charged %+v, want its %d measures", got, nodeOf(added).measureMisses)
	}
	if slices.ContainsFunc(list, func(in Inspected) bool { return in.Widget == Widget(beside) }) {
		t.Error("the reading holds a widget that left the tree")
	}
}

// Reading a scrolled tree lays nothing out, though what the scroll left
// behind waits for a layout; the widgets out of the view are not shown.
func TestReadingDoesNoWorkInTheTree(t *testing.T) {
	face := TextFace{Font: testFace(t), Px: 14}
	col := NewBox(Column, 4, 0)
	var rows []*Label
	for range 200 {
		l := NewLabel(face, "row", 0)
		rows = append(rows, l)
		col.Append(l, false)
	}
	s := NewScroll(col)
	inspectFrame(s)
	i := inspecting(t, s)
	s.SetOffset(0, 1500)
	inspectPass(i, s)
	was := [3]int{MeasureCount(s), ArrangeCount(s), RestyleCount(s)}
	list := i.Read(s)
	PickInspected(list, Point{X: inspectW / 2, Y: 5})
	if got := [3]int{MeasureCount(s), ArrangeCount(s), RestyleCount(s)}; got != was {
		t.Errorf("reading moved the counters from %v to %v", was, got)
	}
	if got := workOf(list); got != (Work{}) {
		t.Errorf("a second reading finds work: %+v", got)
	}
	if got := inspectedOf(t, list, rows[0]).Shown; !got.Empty() {
		t.Errorf("the first row, scrolled off, shows at %v", got)
	}
	at := PickInspected(list, Point{X: inspectW / 2, Y: 5})
	if at < 0 || list[at].Widget == Widget(rows[0]) {
		t.Fatal("nothing or a row scrolled off is picked at the top of the view")
	}
	if got, want := list[at].Bounds, list[at].Widget.(*Label).Bounds(); got != want {
		t.Errorf("the picked row reads at %v, stands at %v", got, want)
	}
}

// Uncounted work is charged to no one, and what came before it stays
// owed.
func TestUncountedWorkIsLeftOut(t *testing.T) {
	root, _, inside, _ := inspectedForm(t)
	inspectFrame(root)
	i := inspecting(t, root)
	ArrangeOwn(inside, inside.Bounds())
	i.Uncounted(func() { ArrangeOwn(inside, inside.Bounds()) })
	if got := inspectedOf(t, i.Read(root), inside).Work.Arranges; got != 1 {
		t.Errorf("%d arranges charged, want the one outside Uncounted", got)
	}
}

// Picking takes what is painted topmost: a button's label and not the
// button around it, a widget input passes through, the later of two in a
// stack; and nothing hidden, on another page or cut off by a clip.
func TestPickingTakesTheTopmostWidgetShown(t *testing.T) {
	root, btn, inside, beside := inspectedForm(t)
	beside.SetVisible(true)
	inspectFrame(root)
	i := inspecting(t, root)
	pick := func(w Widget, x, y int) Widget {
		list := inspectPass(i, w)
		at := PickInspected(list, Point{X: x, Y: y})
		if at < 0 {
			return nil
		}
		return list[at].Widget
	}
	middle := func(r render.Rect) (x, y int) { return r.X + r.W/2, r.Y + r.H/2 }

	x, y := middle(inside.Bounds())
	if got := pick(root, x, y); got != Widget(inside) {
		t.Errorf("over the button's label %T is picked", got)
	}
	if got := pick(root, btn.Bounds().X+1, btn.Bounds().Y+1); got != Widget(btn) {
		t.Errorf("over the button's edge %T is picked", got)
	}
	btn.SetEnabled(false)
	if got := pick(root, x, y); got != Widget(inside) {
		t.Errorf("over a disabled button's label %T is picked", got)
	}
	inside.SetVisible(false)
	if got := pick(root, x, y); got == nil || got == Widget(inside) {
		t.Errorf("over a hidden label %T is picked, want what is under it", got)
	}

	under, over := &fixedWidget{sz: Size{W: 50, H: 50}}, &fixedWidget{sz: Size{W: 50, H: 50}}
	if got := pick(NewOverlay().Append(under).Append(over), 5, 5); got != Widget(over) {
		t.Errorf("of two overlaid %T is picked, want the later", got)
	}
	front, behind := &fixedWidget{sz: Size{W: 50, H: 50}}, &fixedWidget{sz: Size{W: 50, H: 50}}
	pile := NewPile()
	pile.Append(front)
	pile.Append(behind)
	x, y = middle(behind.Bounds())
	pick(pile, x, y)
	if x, y = middle(behind.Bounds()); pick(pile, x, y) != Widget(front) {
		t.Error("in a pile the front card is not picked over the one behind it")
	}
	first, second := &fixedWidget{sz: Size{W: 50, H: 50}}, &fixedWidget{sz: Size{W: 50, H: 50}}
	pages := NewStack().Add("a", first).Add("b", second)
	pages.Show("b")
	pick(pages, 5, 5)
	pages.Show("a")
	if got := pick(pages, 5, 5); got == Widget(second) {
		t.Error("a page not shown is picked")
	}
	content, body := &fixedWidget{sz: Size{W: 50, H: 50}}, &fixedWidget{sz: Size{W: 50, H: 50}}
	sheet := NewSheet(content, body, SheetBottom)
	arrangeStill(t, sheet, inspectW, inspectH)
	sheet.SetOpen(true)
	pick(sheet, 5, 5)
	x, y = middle(body.Bounds())
	if got := pick(sheet, x, y); got != Widget(body) {
		t.Errorf("over an open sheet's body %T is picked", got)
	}
	sheet.SetOpen(false)
	if got := pick(sheet, x, y); got != Widget(content) {
		t.Errorf("where a closed sheet was %T is picked, want the content", got)
	}
	if got := pick(root, inspectW+5, 5); got != nil {
		t.Errorf("outside the tree %T is picked", got)
	}
}

// Box children that overlap are picked in the order z-index stacks them.
func TestPickingFollowsTheStackingOrder(t *testing.T) {
	loadCSS(t, `.stack { display: block; position: relative; width: 100px; height: 60px; }
		.stack > * { position: absolute; top: 0; left: 0; width: 60px; height: 60px; }
		.raised { z-index: 1; }`)
	raised, later := NewBox(Row, 0, 0), NewBox(Row, 0, 0)
	raised.AddClass("raised")
	root := NewBox(Column, 0, 0)
	root.AddClass("stack")
	root.Append(raised, false).Append(later, false)
	inspectFrame(root)
	overlap := raised.Bounds().Intersect(later.Bounds())
	if overlap.Empty() {
		t.Fatal("the widgets do not overlap")
	}
	list := inspecting(t, root).Read(root)
	at := PickInspected(list, Point{X: overlap.X + overlap.W/2, Y: overlap.Y + overlap.H/2})
	if at < 0 || list[at].Widget != Widget(raised) {
		t.Error("the overlap does not pick the widget stacked in front")
	}
}

func TestPickingMindsAClipPath(t *testing.T) {
	loadCSS(t, `button { clip-path: circle(5px at 50% 50%); }`)
	root, btn, _, _ := inspectedForm(t)
	inspectFrame(root)
	i := inspecting(t, root)
	list := i.Read(root)
	at := PickInspected(list, Point{X: btn.Bounds().X + 1, Y: btn.Bounds().Y + 1})
	if at < 0 || list[at].Widget != Widget(root) {
		t.Error("a corner the clip-path cuts off picks the button")
	}
}

// What a widget is styled as is told by the node a selector names and the
// properties it computed, its own apart from the inherited.
func TestAWidgetTellsItsNodeAndComputedStyle(t *testing.T) {
	loadCSS(t, `box { color: #102030; } button.primary#save { padding: 3px; }`)
	root, btn, inside, _ := inspectedForm(t)
	btn.SetID("save")
	btn.AddClass("primary")
	inspectFrame(root)
	if got := CSSNode(btn); got != "button#save.primary" {
		t.Errorf("the button's node is %q", got)
	}
	own, _ := ComputedStyle(btn)
	if !slices.Contains(own, style.Computed{Name: "padding-top", Value: "3px"}) {
		t.Errorf("the button's own style %v holds no padding", own)
	}
	own, inherited := ComputedStyle(inside)
	color := style.Computed{Name: "color", Value: "#102030"}
	if slices.Contains(own, color) || !slices.Contains(inherited, color) {
		t.Errorf("the label's color is not inherited: own %v, inherited %v", own, inherited)
	}
	asked := CachedMeasures(inside)
	if len(asked) == 0 || asked[0].Sizes != inside.Measure(asked[0].Axis, asked[0].ForSize) {
		t.Errorf("the label's cached measures %v are not what it answers", asked)
	}
}

// A tree nobody inspects, or no longer, counts no paint and allocates
// nothing for it.
func TestATreeNotInspectedCountsNoPaints(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	root, btn, _, _ := inspectedForm(t)
	inspectFrame(root)
	if root.scratch().paints != nil {
		t.Fatal("a tree counts paints before it is inspected")
	}
	n := nodeOf(btn)
	if got := testbuild.AllocsPerRun(100, n.notePaint); got != 0 {
		t.Errorf("a paint nobody counts allocates %v times", got)
	}
	Inspect(root).End()
	if root.scratch().paints != nil {
		t.Error("a tree counts paints after its inspection ended")
	}
}
