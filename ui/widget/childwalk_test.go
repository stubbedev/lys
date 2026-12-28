package widget

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// TestChildWalkMatchesChildren pins the contract the frame's damage
// walk leans on: AppendChildren (the buffered snapshot CollectDamage
// takes) must produce exactly what Children() returns, in order, for
// every container and every visibility state that changes the answer.
// A drift would send the damage walk and the public traversal order
// out of sync.
func TestChildWalkMatchesChildren(t *testing.T) {
	face := entryFace(t)
	label := func(s string) *Label { return NewLabel(TextFace{Font: face, Px: 12}, s, Current().Text) }

	build := func() []Widget {
		box := NewBox(Column, 2, 0)
		box.Append(label("a"), false)
		box.Append(label("b"), false)

		stack := NewStack()
		stack.Add("one", label("1"))
		stack.Add("two", label("2"))
		stack.Show("one")

		overlay := NewOverlay()
		overlay.Append(label("o1"))
		overlay.Append(label("o2"))

		grid := NewGrid(2, 4)
		grid.Attach(label("g1"), 1, 0, 1, 1)
		grid.Attach(label("g2"), 0, 1, 1, 1)
		grid.Attach(label("g3"), 0, 0, 1, 1)

		notebook := NewNotebook(face)
		notebook.AppendTab("tab1", label("t1"))
		notebook.AppendTab("tab2", label("t2"))
		notebook.SelectTab("tab2")

		paned := NewPaned(Row, label("p1"), label("p2"))

		expanded := NewExpander(face, "open", label("x"))
		expanded.SetOpen(true)
		closed := NewExpander(face, "closed", label("y"))

		scrolled := NewScroll(box)
		empty := NewScroll(nil)

		cal := NewCalendar(TextFace{Font: face, Px: 12}, Date{}, Date{2026, 10, 2})

		chooser := NewColorChooser(TextFace{Font: face, Px: 12}, render.RGB(1, 2, 3))

		elevation := NewElevation(label("e"))

		list := NewList[Widget](staticRows{label("r1"), label("r2")}, 20)
		SizeWithin(list, Size{W: 100, H: 60})
		list.Arrange(render.Rect{W: 100, H: 60})

		listBox := NewListBox()
		listBox.Append(label("lb1"))
		listBox.Append(label("lb2"))

		views := diaryViews(t)
		for _, v := range views {
			SizeWithin(v, Size{W: 700, H: 500})
			v.Arrange(render.Rect{W: 700, H: 500})
		}

		return append([]Widget{
			box, stack, overlay, grid, notebook, paned,
			expanded, closed, scrolled, empty,
			cal, chooser, elevation, list, list.Children()[0],
			NewCenterBox(label("c1"), nil, label("c3")), NewProgressRing(0.5),
			NewSwipeDismiss(label("s")), listBox, listBox.Children()[0],
		}, views...)
	}

	check := func(stage string, ws []Widget) {
		t.Helper()
		for _, w := range ws {
			want := w.(childser).Children()
			got := w.(ChildAppender).AppendChildren(nil)
			if len(got) != len(want) {
				t.Errorf("%s: %T append visited %d children, Children has %d", stage, w, len(got), len(want))
				continue
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("%s: %T append[%d] = %p, Children[%d] = %p", stage, w, i, got[i], i, want[i])
				}
			}
		}
	}

	ws := build()
	check("initial", ws)
	// State flips change both views together: stack page, notebook tab,
	// expander fold, overlay additions.
	ws[1].(*Stack).Show("two")
	ws[4].(*Notebook).SelectTab("tab1")
	ws[6].(*Expander).SetOpen(false)
	ws[7].(*Expander).SetOpen(true)
	ws[2].(*Overlay).Append(label("o3"))
	check("after flips", ws)
}

// Every type in the module with Children appends them too, so no walk
// over it builds a fresh slice per container per pass, and none
// inherits the AppendChildren of a container it embeds while listing
// other children.
func TestEveryContainerAppendsItsChildren(t *testing.T) {
	containers := 0
	eachModulePackage(t, func(fset *token.FileSet, files []*ast.File) {
		found, missing := childrenWithoutAppend(fset, files)
		containers += found
		for _, at := range missing {
			t.Errorf("%s has Children but no AppendChildren: every walk over it allocates", at)
		}
	})
	if containers < 60 {
		t.Fatalf("found %d containers, want the module's 60 and more", containers)
	}
}

// The check flags a widget's Children without AppendChildren and
// passes a type with both, or with a Children of another shape.
func TestChildrenWithoutAppendFindsTheMissingMethod(t *testing.T) {
	src := `package p
import "github.com/stubbedev/lys/ui/widget"
type both struct{ kids []widget.Widget }
func (b *both) Children() []widget.Widget { return b.kids }
func (b *both) AppendChildren(buf []widget.Widget) []widget.Widget { return append(buf, b.kids...) }
type bare struct{ kid widget.Widget }
func (b bare) Children() []widget.Widget { return []widget.Widget{b.kid} }
type node struct{}
func (node) Children() ([]node, error) { return nil, nil }
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	found, missing := childrenWithoutAppend(parseSources(t, dir))
	if found != 2 || len(missing) != 1 || !strings.HasSuffix(missing[0], ":7:1 bare") {
		t.Fatalf("found %d containers, missing %v; want 2 and bare at 7:1", found, missing)
	}
}

// childrenWithoutAppend counts one package's types with a widget
// Children method and returns, by position and name, those without
// AppendChildren.
func childrenWithoutAppend(fset *token.FileSet, files []*ast.File) (int, []string) {
	children := map[string]token.Pos{}
	appends := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			typ := typeName(fn.Recv.List[0].Type)
			switch {
			case fn.Name.Name == "AppendChildren":
				appends[typ] = true
			case fn.Name.Name == "Children" && returnsWidgets(fn.Type):
				children[typ] = fn.Pos()
			}
		}
	}
	var missing []string
	for typ, at := range children {
		if !appends[typ] {
			missing = append(missing, fset.Position(at).String()+" "+typ)
		}
	}
	slices.Sort(missing)
	return len(children), missing
}

// returnsWidgets reports whether fn takes nothing and returns one
// []Widget.
func returnsWidgets(fn *ast.FuncType) bool {
	if fn.Params.NumFields() != 0 || fn.Results.NumFields() != 1 {
		return false
	}
	arr, ok := fn.Results.List[0].Type.(*ast.ArrayType)
	return ok && arr.Len == nil && typeName(arr.Elt) == "Widget"
}

func TestTheInputRegionWalkOverACenterBoxAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	face := entryFace(t)
	label := func(s string) *Label { return NewLabel(TextFace{Font: face, Px: 12}, s, Current().Text) }
	root := NewCenterBox(label("a"), label("b"), label("c"))
	if n := testbuild.SteadyMallocs(func() { InputRegionOf(root) }); n != 0 {
		t.Errorf("InputRegionOf over a CenterBox allocated %d objects, want none", n)
	}
}
