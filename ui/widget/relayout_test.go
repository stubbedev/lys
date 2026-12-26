package widget

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

const (
	relayoutW = 640
	relayoutH = 480
)

func layFrame(root Widget) {
	SizeWithin(root, Size{W: relayoutW, H: relayoutH})
	ArrangeOwn(root, render.Rect{W: relayoutW, H: relayoutH})
}

// treeWork is the measures and arranges act costs root's tree.
func treeWork(root Widget, act func()) Work {
	measured := MeasureCount(root)
	arranged := arrangesUnder(root, act)
	return Work{Measures: MeasureCount(root) - measured, Arranges: arranged}
}

// laidOutAs renders where every widget below root stands, one line each,
// and asks none of them anything.
func laidOutAs(root Widget) string {
	var b strings.Builder
	depth := func(w Widget) (d int) {
		for p := parentOf(w); p != nil; p = parentOf(p) {
			d++
		}
		return d
	}
	walkArranged(root, func(n *node) {
		fmt.Fprintf(&b, "%*s%T %v\n", 2*depth(n.self), "", n.self, n.Bounds())
	})
	return b.String()
}

// forgetLayout leaves root's whole tree no answer and no place from
// before.
func forgetLayout(root Widget) {
	walkArranged(root, func(n *node) {
		n.forgetMeasures()
		n.measureDirty, n.arrangeStale, n.relayout = true, true, true
	})
}

func layFresh(root Widget) {
	forgetLayout(root)
	layFrame(root)
	layFrame(root)
}

// checkLaidOut fails the test when root stands or measures otherwise
// than laid out from nothing.
func checkLaidOut(t *testing.T, root Widget) {
	t.Helper()
	got, min := laidOutAs(root), minimumOf(root)
	layFresh(root)
	if want, wantMin := laidOutAs(root), minimumOf(root); got != want || min != wantMin {
		t.Errorf("laid out as, at least %v,\n%s\nwant, at least %v,\n%s", min, got, wantMin, want)
	}
}

func minimumOf(root Widget) Size {
	return Size{W: root.Measure(Row, Unknown).Min, H: root.Measure(Column, Unknown).Min}
}

func deepIn(w Widget, levels int) (root Widget, above []Widget) {
	root = w
	for i := range levels {
		b := NewBox(Axis(i%2), 4, 2)
		b.Append(root, i%3 == 0)
		b.Append(NewSpacer(3, 3), false)
		root = b
		above = append(above, b)
	}
	return root, above
}

func textLabel(t testing.TB, text string) *Label {
	return NewLabel(TextFace{Font: goldenFace(t), Px: 14}, text, 0)
}

func TestAChangeThatKeepsAWidgetsMeasuresReachesNothingAboveIt(t *testing.T) {
	loadCSS(t, `.fixed { width: 200px; height: 60px; }`)
	column := func(l *Label) *Box {
		b := NewBox(Column, 0, 0)
		b.Append(l, false)
		return b
	}
	for name, hold := range map[string]func(l *Label) Widget{
		"a size request and maximum": func(l *Label) Widget {
			b := column(l)
			b.SetSizeRequest(200, 60)
			b.SetMaximumSize(200, 60)
			return b
		},
		"a CSS width and height": func(l *Label) Widget {
			b := column(l)
			b.AddClass("fixed")
			return b
		},
		"a wider, taller sibling": func(l *Label) Widget {
			b := column(l)
			b.Append(NewSpacer(300, 60), false)
			l.SetWrap(true)
			l.SetEllipsize(EllipsizeEnd)
			l.SetMaxLines(1)
			return b
		},
		"a scroll": func(l *Label) Widget {
			b := column(l)
			b.Append(NewSpacer(300, 60), false)
			return NewScroll(b)
		},
	} {
		t.Run(name, func(t *testing.T) {
			label := textLabel(t, "short")
			held := hold(label)
			root, above := deepIn(held, 9)
			layFrame(root)
			layFrame(root)
			work := make([]Work, len(above))
			for i, w := range above {
				work[i] = nodeOf(w).workDone()
			}
			label.SetText("a text that is quite a bit longer")
			if !LayoutPending(root) {
				t.Error("no layout is pending after the change")
			}
			layFrame(root)
			for i, w := range above {
				if did := nodeOf(w).workDone().minus(work[i]); did != (Work{}) {
					t.Errorf("the container %d above it did %+v, want nothing", i+1, did)
				}
			}
			if LayoutPending(root) {
				t.Error("a layout is still pending")
			}
			checkLaidOut(t, root)
		})
	}
}

// A container hidden, or in one that is, measures as it does shown: its
// answers stand when it shows again, and nothing asks it anew then.
func TestAContainerMeasuresTheSameWhereItIsHidden(t *testing.T) {
	for name, build := range map[string]func(t *testing.T, kid *Label) Widget{
		"item": func(t *testing.T, kid *Label) Widget {
			it := NewItem(chromeFace(t), "Setting", "What it does")
			it.AddAction(kid)
			return it
		},
		"center box": func(_ *testing.T, kid *Label) Widget { return NewCenterBox(nil, kid, nil) },
		"overlay":    func(_ *testing.T, kid *Label) Widget { return NewOverlay().Append(kid) },
		"fixed":      func(_ *testing.T, kid *Label) Widget { return NewFixed().Put(kid, 3, 4) },
		"flow box": func(_ *testing.T, kid *Label) Widget {
			f := NewFlowBox(0, 0)
			f.Append(kid)
			return f
		},
		"list box": func(_ *testing.T, kid *Label) Widget {
			l := NewListBox()
			l.Append(kid)
			return l
		},
		"pile": func(_ *testing.T, kid *Label) Widget {
			p := NewPile()
			p.Append(kid)
			return p
		},
	} {
		t.Run(name, func(t *testing.T) {
			kid := textLabel(t, "a text")
			w := build(t, kid)
			root := NewBox(Row, 0, 0)
			root.Append(w, false)
			layFrame(root)
			shown := measureOwn(w, Row, Unknown)
			root.SetVisible(false)
			forgetLayout(w)
			if got := measureOwn(w, Row, Unknown); got != shown || shown.Nat == 0 {
				t.Errorf("measures %v in a hidden container, %v in a shown one", got, shown)
			}
		})
	}
}

// shelf is as large whatever stands on it, its kids side by side.
type shelf struct {
	node
	last arrangement
	kids []Widget
}

func (s *shelf) Children() []Widget { return s.kids }

func (s *shelf) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := s.measureHit(axis, forSize); ok {
		return sz
	}
	return s.measureStore(axis, forSize, FixedSizes(100))
}

func (s *shelf) Arrange(r render.Rect) {
	if s.last.holds(s, r) {
		return
	}
	defer s.last.begin(&s.node, r).end()
	s.node.Arrange(r)
	for i, k := range s.kids {
		setParents(s, k)
		arrangeChild(k, render.Rect{X: r.X + 50*i, Y: r.Y, W: 50, H: r.H})
	}
}
func (s *shelf) Paint(*render.Canvas)   {}
func (s *shelf) HitTest(p Point) Widget { return s.HitLeaf(s, p) }

// secretive keeps its child to itself: no walk of the tree finds it.
type secretive struct {
	node
	child Widget
}

func (s *secretive) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := s.measureHit(axis, forSize); ok {
		return sz
	}
	return s.measureStore(axis, forSize, measureChild(s, s.child, axis, forSize))
}

func (s *secretive) Arrange(r render.Rect) {
	s.node.Arrange(r)
	arrangeChild(s.child, r)
}
func (s *secretive) Paint(cv *render.Canvas) { PaintChild(cv, s.child) }
func (s *secretive) HitTest(p Point) Widget  { return s.HitLeaf(s, p) }

// Each change below reaches a container above the widget it is made on
// by one way only; the tree must stand as if laid out from nothing.
func TestAChangeLaysOutAsAWholeLayoutWould(t *testing.T) {
	loadCSS(t, `.wide { width: 90px; } .tall { height: 70px; } .pad { padding: 7px; } .half { width: 50%; } .big { font-size: 30px; }
		.flexing { display: flex; } .based { flex: 0 0 90px; }`)
	type tree struct {
		root   Widget
		change func()
	}
	aligned := func(align Align, kids ...Widget) *Box {
		b := NewBox(Row, 4, 0)
		for _, k := range kids {
			b.AppendAligned(k, false, align)
		}
		return b
	}
	row := func(kids ...Widget) *Box { return aligned(AlignFill, kids...) }
	for name, build := range map[string]func(t *testing.T) tree{
		"a text that grew": func(t *testing.T) tree {
			l := textLabel(t, "a")
			return tree{row(l, textLabel(t, "beside")), func() { l.SetText("a longer text") }}
		},
		"a minimum alone": func(t *testing.T) tree {
			l := textLabel(t, "an ordinary text")
			return tree{row(l, textLabel(t, "beside")), func() { l.SetEllipsize(EllipsizeEnd) }}
		},
		"a wrapped text one row taller": func(t *testing.T) tree {
			l := textLabel(t, "words")
			l.SetWrap(true)
			c := NewBox(Column, 0, 0)
			c.Append(NewSpacer(100, 5), false)
			c.Append(l, false)
			c.SetMaximumSize(100, 0)
			return tree{row(c, textLabel(t, "beside")), func() { l.SetText("words that fill several rows of a narrow column") }}
		},
		"a baseline alone": func(t *testing.T) tree {
			l := textLabel(t, "x")
			c := NewBox(Column, 0, 0)
			c.Append(l, false)
			c.SetSizeRequest(200, 80)
			c.SetMaximumSize(200, 80)
			return tree{aligned(AlignBaseline, c, textLabel(t, "beside")), func() { l.SetSizePx(30) }}
		},
		"an expander put in a fixed box": func(t *testing.T) tree {
			c, inner := NewBox(Row, 0, 0), textLabel(t, "x")
			c.Append(inner, false)
			c.SetSizeRequest(60, 20)
			c.SetMaximumSize(60, 20)
			return tree{row(c, textLabel(t, "beside")), func() { inner.SetVExpand(true); inner.SetHExpand(true) }}
		},
		"an alignment": func(t *testing.T) tree {
			l := textLabel(t, "x")
			c := NewBox(Column, 0, 0)
			c.Append(l, false)
			c.Append(NewSpacer(200, 20), false)
			return tree{c, func() { l.SetHAlign(AlignEnd) }}
		},
		"a margin": func(t *testing.T) tree {
			l := textLabel(t, "x")
			return tree{row(l, textLabel(t, "beside")), func() { l.SetMargin(render.Insets{Left: 9}) }}
		},
		"a size request": func(t *testing.T) tree {
			l := textLabel(t, "x")
			return tree{row(l, textLabel(t, "beside")), func() { l.SetSizeRequest(70, 0) }}
		},
		"a widget hidden": func(t *testing.T) tree {
			l := textLabel(t, "")
			return tree{row(l, textLabel(t, "beside")), func() { l.SetVisible(false) }}
		},
		"a CSS width": func(t *testing.T) tree {
			l := textLabel(t, "x")
			return tree{row(l, textLabel(t, "beside")), func() { l.AddClass("wide") }}
		},
		"a CSS height": func(t *testing.T) tree {
			l := textLabel(t, "x")
			return tree{row(l, textLabel(t, "beside")), func() { l.AddClass("tall") }}
		},
		"a CSS flex basis": func(t *testing.T) tree {
			l := NewSpacer(20, 20)
			r := row(l, textLabel(t, "beside"))
			r.AddClass("flexing")
			return tree{r, func() { l.AddClass("based") }}
		},
		"a CSS width of the container": func(t *testing.T) tree {
			l := textLabel(t, "x")
			return tree{row(l, textLabel(t, "beside")), func() { l.AddClass("half") }}
		},
		"a CSS padding inside a fixed box": func(t *testing.T) tree {
			l := textLabel(t, "x")
			c := row(l)
			c.SetSizeRequest(90, 40)
			c.SetMaximumSize(90, 40)
			return tree{row(c, textLabel(t, "beside")), func() { c.AddClass("pad") }}
		},
		"a member of a size group": func(t *testing.T) tree {
			g := NewSizeGroup(SizeGroupHorizontal)
			l := textLabel(t, "x")
			c := NewBox(Column, 0, 0)
			c.Append(row(g.Add(l), textLabel(t, "beside")), false)
			c.Append(row(g.Add(textLabel(t, "y")), textLabel(t, "below")), false)
			return tree{c, func() { l.SetText("the widest member") }}
		},
		"a control in a group's column": func(t *testing.T) tree {
			face := chromeFace(t)
			g := NewItemGroup()
			var first *Dropdown
			for i := range 3 {
				it := NewItem(face, "Setting", "")
				d := NewDropdown(TextFace{Font: face, Px: 14}, []string{"On"}, 0)
				if i == 0 {
					first = d
				}
				it.SetControl(d, ItemControlColumn)
				g.Append(it)
			}
			return tree{g, func() { first.SetItems([]string{"A choice far wider than the narrowest column is, by some way"}, 0) }}
		},
		"a trailing action hidden": func(t *testing.T) tree {
			face := chromeFace(t)
			g := NewItemGroup()
			act := NewButton(textLabel(t, "Show"), 0, 0)
			for i := range 3 {
				it := NewItem(face, "Setting", "")
				it.SetControl(NewEntry(TextFace{Font: face, Px: 14}, 0), ItemControlColumn)
				if i == 1 {
					it.AddTrailing(act)
				}
				g.Append(it)
			}
			return tree{g, func() { act.SetVisible(false) }}
		},
		"a trailing action hidden in an item alone": func(t *testing.T) tree {
			it := NewItem(chromeFace(t), "Setting", strings.Repeat("what it does ", 20))
			act := NewButton(textLabel(t, "Show"), 0, 0)
			it.AddTrailing(act)
			return tree{row(it, textLabel(t, "beside")), func() { act.SetVisible(false) }}
		},
		"an item hidden in a group": func(t *testing.T) tree {
			face := chromeFace(t)
			g := NewItemGroup()
			first := NewItem(face, "Setting", "")
			g.Append(first)
			g.Append(NewItem(face, "Setting", ""))
			return tree{g, func() { first.SetVisible(false) }}
		},
		"a bar's least thickness": func(t *testing.T) tree {
			b := NewBar(BarTop)
			b.Start().Append(textLabel(t, "x"), false)
			c := NewBox(Column, 0, 0)
			c.Append(b, false)
			c.Append(textLabel(t, "below"), false)
			return tree{c, func() { b.SetMinThickness(90) }}
		},
		"an adaptive's least width": func(t *testing.T) tree {
			a := NewAdaptive(func(int, int) int { return 0 }, []Widget{textLabel(t, "x")})
			return tree{row(a, textLabel(t, "beside")), func() { a.SetMinimumWidth(120) }}
		},
		"a list row's content under its size request": func(t *testing.T) tree {
			l := textLabel(t, "x")
			c := NewBox(Column, 0, 0)
			c.Append(l, false)
			c.SetSizeRequest(0, 60)
			return tree{NewList[Widget](staticRows{c, textLabel(t, "y")}, 0), func() { l.SetSizePx(30) }}
		},
		"a ring's text": func(t *testing.T) tree {
			l := textLabel(t, "x")
			r := NewProgressRing(0.5)
			r.SetChild(l)
			return tree{row(r, textLabel(t, "beside")), func() { r.AddClass("big") }}
		},
		"a child let go of beside one that changed": func(t *testing.T) tree {
			s := &shelf{kids: []Widget{textLabel(t, "x"), textLabel(t, "y")}}
			return tree{row(s, textLabel(t, "beside")), func() {
				setParents(nil, s.kids[0])
				s.kids = s.kids[1:]
				Rearrange(s.kids[0])
			}}
		},
		"a child its container does not list": func(t *testing.T) tree {
			l := textLabel(t, "x")
			return tree{row(&secretive{child: l}, textLabel(t, "beside")), func() { l.SetText("a longer text") }}
		},
		"a widget an app defines around one of the kit's": func(t *testing.T) tree {
			l := textLabel(t, "x")
			return tree{row(&uncached{child: row(l)}, textLabel(t, "beside")), func() { l.SetText("a longer text") }}
		},
	} {
		// A widget deep in containers is asked more sizes than it keeps
		// answers for, and then tells its parent whatever it measures.
		for _, levels := range []int{0, 5} {
			t.Run(fmt.Sprintf("%s in %d containers", name, levels), func(t *testing.T) {
				tr := build(t)
				root, _ := deepIn(tr.root, levels)
				layFrame(root)
				layFrame(root)
				tr.change()
				layFrame(root)
				checkLaidOut(t, root)
				unchanged, _ := deepIn(build(t).root, levels)
				layFrame(unchanged)
				if laidOutAs(root) == laidOutAs(unchanged) && minimumOf(root) == minimumOf(unchanged) {
					t.Error("the change changed no layout: the case tests nothing")
				}
			})
		}
	}
}

// A container keeps answers for more sizes than the widget in it does,
// which is asked two things for each: the change shows at the size the
// widget forgot.
func TestAChangeAtASizeTheWidgetForgotReachesItsContainer(t *testing.T) {
	f := &folding{folded: 40}
	row := NewBox(Row, 0, 0)
	row.Append(f, true)
	root := NewBox(Column, 0, 0)
	root.Append(row, false)
	layFrame(root)
	for _, w := range []int{foldAt - 1, 700, 800, 900} {
		row.Measure(Column, w)
	}
	f.folded = 90
	f.InvalidateLayout()
	if got := row.Measure(Column, foldAt-1).Nat; got != 90 {
		t.Errorf("the row is %v tall where its widget folds, want the 90 it now folds to", got)
	}
}

// folding is folded tall where it is narrower than foldAt.
type folding struct {
	node
	folded int
}

const foldAt = 100

func (f *folding) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := f.measureHit(axis, forSize); ok {
		return sz
	}
	if axis == Column && forSize != Unknown && forSize < foldAt {
		return f.measureStore(axis, forSize, FixedSizes(f.folded))
	}
	return f.measureStore(axis, forSize, FixedSizes(20))
}
func (f *folding) Paint(*render.Canvas)   {}
func (f *folding) HitTest(p Point) Widget { return f.HitLeaf(f, p) }

// A host that knows its size arranges its root and measures nothing: a
// change still moves what stands beside it.
func TestAChangeInATreeOnlyArrangedMovesWhatIsBesideIt(t *testing.T) {
	label, beside := textLabel(t, "x"), textLabel(t, "beside")
	held := NewBox(Row, 0, 0)
	held.Append(label, false)
	root := NewBox(Row, 0, 0)
	root.Append(held, false)
	root.Append(beside, false)
	lay := func() { ArrangeOwn(root, render.Rect{W: relayoutW, H: relayoutH}) }
	lay()
	lay()
	label.SetText("a longer text")
	lay()
	if got, want := beside.Bounds().X, label.Measure(Row, Unknown).Nat; got != want {
		t.Errorf("the text beside stands at x %d, want %d, where the longer one ends", got, want)
	}
}

// What a container hears of the expanding of a widget deep in it holds
// before the next layout.
func TestAnExpanderShowsInItsContainersAtOnce(t *testing.T) {
	kid := NewSpacer(10, 10)
	root, _ := deepIn(kid, 1)
	root, _ = deepIn(root, 3)
	outer := NewBox(Row, 0, 0)
	outer.Append(root, false)
	layFrame(outer)
	layFrame(outer)
	if WantsExpand(outer, Row) {
		t.Fatal("the tree expands with nothing in it that does")
	}
	kid.SetHExpand(true)
	if !WantsExpand(outer, Row) {
		t.Error("the tree does not expand with a widget in it that does")
	}
}

// Each step of an animated flex basis lays out what stands beside the
// widget, which measures the same all along.
func TestAnAnimatedBasisLaysOutItsContainerEachStep(t *testing.T) {
	for name, css := range map[string]string{
		"transition": `.mover { transition: flex-basis 100ms linear; } .on { flex-basis: 80px; }`,
		"animation": `@keyframes grow { from { flex-basis: 20px; } to { flex-basis: 80px; } }
			.on { animation: grow 100ms linear; flex-basis: 80px; }`,
	} {
		t.Run(name, func(t *testing.T) {
			c := pinAnimClock(t)
			loadCSS(t, `.flexing { display: flex; } .mover { flex: 0 0 20px; }`+css)
			mover, beside := NewSpacer(20, 20), NewSpacer(20, 20)
			mover.AddClass("mover")
			root := NewBox(Row, 0, 0)
			root.Append(mover, false)
			root.Append(beside, false)
			root.AddClass("flexing")
			c.host(t, root)
			layFrame(root)
			layFrame(root)
			mover.AddClass("on")
			layFrame(root)
			steps := 0
			for last := beside.Bounds().X; c.step(); steps++ {
				layFrame(root)
				if b := beside.Bounds(); b.X != mover.Bounds().W || b.X < last {
					t.Fatalf("step %d has the widget at %v and the one beside it at %v, which was at x %d", steps, mover.Bounds(), b, last)
				}
				last = beside.Bounds().X
			}
			if steps < 3 || beside.Bounds().X != 80 {
				t.Errorf("after %d steps the widget beside stands at %v, want x 80", steps, beside.Bounds())
			}
		})
	}
}

// A change in a lazy column is measured with the scroll around it: its
// held rows stay held.
func TestAChangeInALazyColumnLaysOutNoHeldRow(t *testing.T) {
	p := newLazyPage(t, 400, true, true)
	before, _ := p.laid()
	p.rows[0].child[0].w.(*Label).SetText("row 0, with a longer text")
	p.layout()
	if rows, styled := p.laid(); rows != before || styled != 0 {
		t.Errorf("the change laid out %d rows and styled %d widgets in the others, want the %d in view and none", rows, styled, before)
	}
}

// A label that broke beside a float measures anew alone, its container
// keeping what it heard before.
func TestAChangeAfterAFloatReachesTheContainer(t *testing.T) {
	label := textLabel(t, "several words")
	label.SetWrap(true)
	row := NewBox(Row, 0, 0)
	row.Append(label, false)
	row.Append(textLabel(t, "beside"), false)
	layFrame(row)
	layFrame(row)
	label.setFlow(labelFlow{cut: 5, rows: 1})
	measureOwn(label, Column, 400)
	label.SetText("several words, some more")
	layFrame(row)
	checkLaidOut(t, row)
}

// An item hidden takes its separator with it though the group's width,
// all it was asked, stays.
func TestAGroupAskedItsWidthAloneHidesASeparatorWithItsItem(t *testing.T) {
	face := chromeFace(t)
	g := NewItemGroup()
	first := NewItem(face, "Setting", "")
	g.Append(first)
	g.Append(NewItem(face, "Setting", ""))
	lay := func() { ArrangeOwn(g, render.Rect{W: relayoutW, H: relayoutH}) }
	g.Measure(Row, Unknown)
	lay()
	lay()
	first.SetVisible(false)
	lay()
	for _, k := range g.box.Children() {
		if isSeparator(k) && ownVisible(k) {
			t.Error("a separator shows with nothing above it")
		}
	}
}

// A row that changed while its column scrolls takes its new shape where
// the scroll puts it, on the view or off it.
func TestAChangeInAScrollingColumnShowsWhereItScrolledTo(t *testing.T) {
	for name, change := range map[string]func(inner *Label){
		"nothing":               func(*Label) {},
		"a text within the row": func(l *Label) { l.SetText("another text, narrower than the row") },
		"a text wrapping":       func(l *Label) { l.SetText(strings.Repeat("a text of many rows ", 40)) },
		"an alignment":          func(l *Label) { l.SetHAlign(AlignEnd) },
	} {
		for _, at := range []int{0, 8, 9, 30} {
			t.Run(fmt.Sprintf("%s in row %d", name, at), func(t *testing.T) {
				col := NewBox(Column, 2, 0)
				var labels []*Label
				for i := range 60 {
					l := textLabel(t, fmt.Sprintf("Row %d", i))
					l.SetWrap(true)
					held := NewBox(Column, 0, 0)
					held.Append(l, false)
					row := NewBox(Row, 0, 0)
					row.Append(held, true)
					row.Append(NewSpacer(200, 30), false)
					col.Append(row, false)
					labels = append(labels, l)
				}
				s := NewScroll(col)
				root := NewBox(Column, 0, 0)
				root.Append(s, true)
				lay := func() {
					SizeWithin(root, Size{W: 500, H: 200})
					ArrangeOwn(root, render.Rect{W: 500, H: 200})
				}
				lay()
				lay()
				for _, dy := range []int{40, 40} {
					s.ScrollBy(0, dy)
					lay()
				}
				change(labels[at])
				s.ScrollBy(0, 40)
				lay()
				s.ScrollBy(0, 40)
				lay()
				got := laidOutAs(root)
				forgetLayout(root)
				lay()
				lay()
				if want := laidOutAs(root); got != want {
					t.Errorf("laid out as\n%s\nwant\n%s", got, want)
				}
			})
		}
	}
}

// A row revealed as its list is arranged scrolls the view it is in on the
// same layout, though nothing above the row was to be arranged.
func TestARowRevealedByItsArrangeIsInViewAtOnce(t *testing.T) {
	list := NewListBox()
	for range 40 {
		list.Append(NewSpacer(50, 20))
	}
	root := NewBox(Column, 0, 0)
	root.Append(NewScroll(list), true)
	layFrame(root)
	layFrame(root)
	list.revealAt = list.Len()
	Rearrange(list)
	layFrame(root)
	if row := list.RowAt(list.Len() - 1).Bounds(); row.Y+row.H > relayoutH {
		t.Errorf("the revealed row stands at %v, below the view", row)
	}
}

// A column told to arrange again as it scrolls does, rather than move
// whole with the scroll.
func TestAColumnOwedAnArrangeAsItScrollsGetsIt(t *testing.T) {
	col := NewBox(Column, 0, 0)
	for range 60 {
		col.Append(NewSpacer(200, 100), false)
	}
	s := NewScroll(col)
	root := NewBox(Column, 0, 0)
	root.Append(s, true)
	layFrame(root)
	layFrame(root)
	s.ScrollBy(0, 40)
	layFrame(root)
	col.spacing = 7
	Rearrange(col)
	s.ScrollBy(0, 40)
	layFrame(root)
	if first, second := col.child[0].w.(*Spacer).Bounds(), col.child[1].w.(*Spacer).Bounds(); second.Y-first.Y != 107 {
		t.Errorf("the first rows stand at %v and %v, want them 107 apart", first, second)
	}
}

// A menu stack laid out owes no layout more.
func TestAMenuStackAtRestOwesNoLayout(t *testing.T) {
	menu := NewMenuStack(TextFace{Font: chromeFace(t), Px: 14}, MenuItem{Label: "Open"})
	root := NewBox(Column, 0, 0)
	root.Append(menu, false)
	layFrame(root)
	layFrame(root)
	if menu.layoutOwed() {
		t.Error("the menu owes another layout with nothing changed in it")
	}
}

// pinned places itself by what lies outside its container while on, as a
// popup standing against the window does.
type pinned struct {
	node
	on bool
}

func (*pinned) Measure(Axis, int) Sizes { return FixedSizes(20) }

func (p *pinned) Arrange(r render.Rect) {
	p.node.Arrange(r)
	if p.on {
		p.scratch().volatility++
	}
}
func (*pinned) Paint(*render.Canvas)      {}
func (p *pinned) HitTest(at Point) Widget { return p.HitLeaf(p, at) }

// A widget placed by what lies outside a container, arranged in place in
// it, keeps the container from moving whole.
func TestAnArrangeInPlaceHoldsTheContainersToWhatItPlacedBy(t *testing.T) {
	for _, on := range []bool{false, true} {
		p := &pinned{}
		inner, root := NewBox(Column, 0, 0), NewBox(Column, 0, 0)
		inner.Append(p, false)
		root.Append(inner, false)
		layFrame(root)
		layFrame(root)
		p.on = on
		Rearrange(p)
		layFrame(root)
		if got := root.last.movesWhole(); got == on {
			t.Errorf("with the widget placed from outside %v, the root moves whole %v", on, got)
		}
	}
}

// meddler grows its sibling while it is measured, as a container settling
// its children in its Measure does.
type meddler struct {
	node
	grow func()
}

func (m *meddler) Measure(Axis, int) Sizes {
	if m.grow != nil {
		grow := m.grow
		m.grow = nil
		grow()
	}
	return FixedSizes(1)
}
func (m *meddler) Paint(*render.Canvas)   {}
func (m *meddler) HitTest(p Point) Widget { return m.HitLeaf(m, p) }

func TestAChangeMadeWhileMeasuringLeavesNoAnswerFromBefore(t *testing.T) {
	label := textLabel(t, "x")
	m := &meddler{}
	inner := NewBox(Row, 0, 0)
	inner.Append(label, false)
	inner.Append(m, false)
	middle, root := NewBox(Column, 0, 0), NewBox(Column, 0, 0)
	middle.AppendAligned(inner, false, AlignStart)
	root.AppendAligned(middle, false, AlignStart)
	layFrame(root)
	layFrame(root)
	m.grow = func() { label.SetText("a longer text") }
	root.Measure(Column, 5000)
	if m.grow != nil {
		t.Fatal("the measure asked nothing of the widget that changes its sibling")
	}
	layFrame(root)
	checkLaidOut(t, root)
}

// The work of a text change in a page of settings: nothing above the
// row's text column while the hint beside it is wider, and what a layout
// of the whole branch reads once the row's width changed, the counts of
// both held as they are.
func TestATextChangeInAPageCosts(t *testing.T) {
	const hint = "What this option changes, in a sentence."
	r := render.Rect{W: 1605, H: 1391}
	for _, tc := range []struct {
		name, from, to string
		want           Work
	}{
		{"narrower than its sibling", "Option 3", "Option thirty", Work{Measures: 4, Arranges: 3}},
		{"the row's width", hint, hint + " And then some more of it.", Work{Measures: 411, Arranges: 544}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := settingsTree(t)
			lay := func() {
				SizeWithin(root, Size{W: r.W, H: r.H})
				ArrangeOwn(root, r)
			}
			var label *Label
			walkWidgets(root, func(w Widget) bool {
				if l, ok := w.(*Label); ok && l.Text() == tc.from {
					label = l
				}
				return true
			})
			lay()
			lay()
			got := treeWork(root, func() {
				label.SetText(tc.to)
				lay()
			})
			if got != tc.want {
				t.Errorf("cost %+v, want %+v", got, tc.want)
			}
			Rearrange(label)
			lay()
			if allocs := testbuild.AllocsPerRun(20, func() {
				Rearrange(label)
				lay()
			}); testbuild.AllocBudgetsHold && allocs != 0 {
				t.Errorf("arranging the text again allocates %v times, want none", allocs)
			}
		})
	}
}
