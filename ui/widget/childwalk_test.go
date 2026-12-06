package widget

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// TestChildWalkMatchesChildren pins the contract the frame's damage
// walk leans on: appendChildren (the buffered snapshot CollectDamage
// takes) must produce exactly what Children() returns, in order, for
// every container and every visibility state that changes the answer.
// A drift would send the damage walk and the public traversal order
// out of sync.
func TestChildWalkMatchesChildren(t *testing.T) {
	face := entryFace(t)
	label := func(s string) *Label { return NewLabel(face, 12, s, Current().Text) }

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

		cal := NewCalendar(face, 12, Today())

		chooser := NewColorChooser(face, 12, render.RGB(1, 2, 3))

		elevation := NewElevation(label("e"))

		list := NewList[Widget](staticRows{label("r1"), label("r2")}, 20)
		SizeWithin(list, Size{W: 100, H: 60})
		list.Arrange(render.Rect{W: 100, H: 60})

		listBox := NewListBox()
		listBox.Append(label("lb1"))
		listBox.Append(label("lb2"))

		return []Widget{
			box, stack, overlay, grid, notebook, paned,
			expanded, closed, scrolled, empty,
			cal, chooser, elevation, list, list.Children()[0],
			NewCenterBox(label("c1"), nil, label("c3")), NewProgressRing(0.5),
			NewSwipeDismiss(label("s")), listBox, listBox.Children()[0],
		}
	}

	check := func(stage string, ws []Widget) {
		t.Helper()
		for _, w := range ws {
			want := w.(childser).Children()
			got := w.(childBuf).appendChildren(nil)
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

func TestEveryContainerAppendsItsChildren(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	methods := map[string]map[string]bool{}
	for _, src := range sources {
		if strings.HasSuffix(src, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, src, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			recv := fn.Recv.List[0].Type
			if star, ok := recv.(*ast.StarExpr); ok {
				recv = star.X
			}
			if index, ok := recv.(*ast.IndexExpr); ok {
				recv = index.X
			}
			name := recv.(*ast.Ident).Name
			if methods[name] == nil {
				methods[name] = map[string]bool{}
			}
			methods[name][fn.Name.Name] = true
		}
	}
	containers := 0
	for typ, ms := range methods {
		if !ms["Children"] {
			continue
		}
		containers++
		if !ms["appendChildren"] {
			t.Errorf("%s has Children but no appendChildren: every walk over it allocates", typ)
		}
	}
	if containers < 30 {
		t.Fatalf("found %d containers, want the package's 30 and more", containers)
	}
}

func TestTheInputRegionWalkOverACenterBoxAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	face := entryFace(t)
	label := func(s string) *Label { return NewLabel(face, 12, s, Current().Text) }
	root := NewCenterBox(label("a"), label("b"), label("c"))
	InputRegionOf(root)
	if n := testbuild.Mallocs(func() { InputRegionOf(root) }); n != 0 {
		t.Errorf("InputRegionOf over a CenterBox allocated %d objects, want none", n)
	}
}
