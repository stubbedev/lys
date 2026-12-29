package widget

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xkb"
)

const diffBefore = `package greet

import "fmt"

// Hello greets name.
func Hello(name string) {
	fmt.Println("hello", name)
}

func unused() {}

// one
// two
// three
// four
// five
// six
// seven
func last() int {
	return 1
}
`

const diffAfter = `package greet

import "fmt"

// Hello greets name.
func Hello(name string, loud bool) {
	fmt.Println("hello there", name)
	if loud {
		fmt.Println("!")
	}
}

// one
// two
// three
// four
// five
// six
// seven
func last() int {
	return 2
}
`

type diffRig struct {
	*DiffView
	root   *Scroll
	router *Router
	host   *clipboardHost
	lines  []DiffLine
	undone []diff.Hunk
}

func newDiffRig(t *testing.T, beside bool, w int) *diffRig {
	t.Helper()
	r := &diffRig{host: &clipboardHost{present: true}}
	r.DiffView = NewDiffView(TextFace{Font: monoTestFace(t), Px: 14}, NewDiffText(diffBefore, diffAfter, nil), DiffConfig{
		Context: 2, SideBySide: beside,
		Actions: []DiffAction{{Label: "Take Back", Do: func(h diff.Hunk) { r.undone = append(r.undone, h) }}},
		OnLine:  func(l DiffLine) { r.lines = append(r.lines, l) },
	})
	r.root = NewScroll(r.DiffView)
	r.root.VerticalOnly = true
	SetSurfaceHost(r.root, r.host)
	arrangeStill(t, r.root, w, 300)
	r.router = &Router{Root: r.root}
	return r
}

func (r *diffRig) settle() {
	SizeWithin(r.root, Size{W: r.root.bounds.W, H: r.root.bounds.H})
	r.root.Arrange(r.root.bounds)
}

func (r *diffRig) buttons() (out []*Button) {
	walkTree(r.root, func(w Widget, _ int) {
		if b, ok := w.(*Button); ok && IsVisible(b) {
			out = append(out, b)
		}
	})
	return out
}

func rowText(b *diffLines) (out []string) {
	for _, row := range b.rows() {
		cell := func(side DiffSide) string {
			l, ok := b.lineAt(row, side)
			if !ok {
				return "~"
			}
			mark := " "
			if row.changed {
				mark = diffMarks[l.Side]
			}
			return mark + strings.TrimSpace(b.view.text.side[l.Side].cut(l.Line, 0, -1))
		}
		if b.split {
			out = append(out, cell(DiffOld)+" | "+cell(DiffNew))
			continue
		}
		out = append(out, cell(DiffNew))
	}
	return out
}

func TestDiffViewRows(t *testing.T) {
	stacked := []string{
		"", " // Hello greets name.",
		"−func Hello(name string) {", "−fmt.Println(\"hello\", name)",
		"+func Hello(name string, loud bool) {", "+fmt.Println(\"hello there\", name)",
		"+if loud {", "+fmt.Println(\"!\")", "+}",
		" }", " ", "−func unused() {}", "−", " // one", " // two",
	}
	stacked[0] = " "
	for _, tc := range []struct {
		name   string
		beside bool
		width  int
		want   []string
	}{
		{"stacked", false, 1200, stacked},
		{"beside where it is too narrow", true, 300, stacked},
		{"beside", true, 1200, []string{
			"  |  ", " // Hello greets name. |  // Hello greets name.",
			"−func Hello(name string) { | +func Hello(name string, loud bool) {",
			"−fmt.Println(\"hello\", name) | +fmt.Println(\"hello there\", name)",
			"~ | +if loud {", "~ | +fmt.Println(\"!\")", "~ | +}",
			" } |  }", "  |  ", "−func unused() {} | ~", "− | ~", " // one |  // one", " // two |  // two",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newDiffRig(t, tc.beside, tc.width)
			if got := rowText(r.blocks[1]); !slices.Equal(got, tc.want) {
				t.Errorf("rows are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
			if got := r.blocks[1].bounds.H; got != len(tc.want)*r.blocks[1].lineHeight() {
				t.Errorf("the block is %dpx tall for %d rows", got, len(tc.want))
			}
		})
	}
}

func TestDiffViewUnfolds(t *testing.T) {
	r := newDiffRig(t, false, 600)
	var labels []string
	for _, b := range r.buttons() {
		labels = append(labels, Describe(b).Name)
	}
	want := []string{
		"3 unchanged lines", "Take Back, Lines 4–14",
		"4 unchanged lines", "Take Back, Lines 19–22",
	}
	if !slices.Equal(labels, want) {
		t.Fatalf("the buttons are %q, want %q", labels, want)
	}
	before := r.bounds.H
	if r.shown(0) || !r.shown(1) {
		t.Fatal("the unchanged lines are not folded, or the hunk is")
	}
	r.buttons()[0].OnClick()
	r.settle()
	fold := r.buttons()[0]
	if !r.shown(0) || r.bounds.H <= before || Describe(fold).Expansion != ExpansionExpanded {
		t.Errorf("a press on the fold shows %v, reads %v and is %dpx of height (%d before)", r.shown(0), Describe(fold).Expansion, r.bounds.H, before)
	}
	fold.OnClick()
	r.settle()
	if r.shown(0) || r.bounds.H != before || Describe(fold).Expansion != ExpansionCollapsed {
		t.Errorf("a second press shows %v, reads %v and is %dpx of height, want %d", r.shown(0), Describe(fold).Expansion, r.bounds.H, before)
	}
	r.buttons()[1].OnClick()
	if len(r.undone) != 1 || r.undone[0].Header() != "@@ -4,10 +4,11 @@" {
		t.Errorf("the action ran with %v", r.undone)
	}
}

func (r *diffRig) at(block, row, column int) Point {
	b := r.blocks[block]
	pane := b.paneAt(Point{X: b.bounds.X + b.bounds.W - 1})
	return Point{
		X: pane.text.X + int(float64(column)*b.columnWidth()+1) - r.pan.x,
		Y: b.content().Y + row*b.lineHeight() + b.lineHeight()/2,
	}
}

func (r *diffRig) drag(from, to Point) {
	r.router.Press(evdev.BTNLeft, from, 0, NoInputTime)
	r.router.Move(to)
	r.router.Release(evdev.BTNLeft, to, NoInputTime)
}

func TestDiffViewCopies(t *testing.T) {
	t.Run("stacked, across lines, without marks and numbers", func(t *testing.T) {
		r := newDiffRig(t, false, 600)
		r.drag(r.at(1, 2, 5), r.at(1, 5, 7))
		want := "Hello(name string) {\n\tfmt.Println(\"hello\", name)\nfunc Hello(name string, loud bool) {\n\tfmt"
		if got, _ := r.SelectedText(); got != want {
			t.Errorf("selected %q, want %q", got, want)
		}
	})
	t.Run("one version of two", func(t *testing.T) {
		r := newDiffRig(t, true, 1200)
		r.drag(r.at(1, 2, 0), r.at(1, 5, 14))
		want := "func Hello(name string, loud bool) {\n\tfmt.Println(\"hello there\", name)\n\tif loud {\n\t\tfmt.Pr"
		if got, _ := r.SelectedText(); got != want {
			t.Errorf("selected %q, want %q", got, want)
		}
	})
	t.Run("a click selects nothing", func(t *testing.T) {
		r := newDiffRig(t, false, 600)
		r.drag(r.at(1, 2, 5), r.at(1, 2, 5))
		if got, ok := r.SelectedText(); ok {
			t.Errorf("selected %q", got)
		}
	})
	t.Run("a word", func(t *testing.T) {
		r := newDiffRig(t, false, 600)
		at := r.at(1, 2, 6)
		r.router.Press(evdev.BTNLeft, at, 0, 1)
		r.router.Release(evdev.BTNLeft, at, 2)
		r.router.Press(evdev.BTNLeft, at, 0, 3)
		if got, _ := r.SelectedText(); got != "Hello" {
			t.Errorf("selected %q, want Hello", got)
		}
	})
	t.Run("all that is unfolded", func(t *testing.T) {
		r := newDiffRig(t, false, 600)
		r.SelectAll()
		got, _ := r.SelectedText()
		if strings.Contains(got, "package greet") || !strings.HasSuffix(got, "return 1\n\treturn 2\n}") {
			t.Errorf("selected %q", got)
		}
	})
}

func TestDiffViewLines(t *testing.T) {
	r := newDiffRig(t, false, 600)
	b := r.blocks[1]
	number := func(row int) Point {
		p := r.at(1, row, 0)
		p.X = b.bounds.X + 3
		return p
	}
	r.drag(number(2), number(2))
	r.drag(number(5), number(2))
	r.drag(r.at(1, 2, 3), r.at(1, 2, 3))
	want := []DiffLine{{DiffOld, 5}}
	if !slices.Equal(r.lines, want) {
		t.Fatalf("pressing numbers told %v, want %v", r.lines, want)
	}
	if err := r.router.SetFocus(b); err != nil {
		t.Fatal(err)
	}
	b.at = 3
	r.router.KeyAction(KeyDown, 0)
	r.router.KeyAction(KeyEnter, 0)
	if want = append(want, DiffLine{DiffNew, 5}); !slices.Equal(r.lines, want) {
		t.Errorf("Return told %v, want %v", r.lines, want)
	}
	r.router.KeyAction(KeyEnd, 0)
	r.router.KeyAction(KeyDown, 0)
	if next := r.blocks[3]; r.router.Focused() != Widget(next) || next.at != 0 {
		t.Errorf("Down from the last line went to %T at %d, want the next hunk's first", r.router.Focused(), next.at)
	}
	r.router.KeyAction(KeyUp, 0)
	if r.router.Focused() != Widget(b) || b.at != len(b.rows())-1 {
		t.Errorf("Up from the first line did not go back to the last of the hunk before")
	}
}

func TestDiffViewContextMenu(t *testing.T) {
	r := newDiffRig(t, false, 600)
	r.router.Press(evdev.BTNRight, r.at(1, 2, 3), 0, NoInputTime)
	items := lastMenu(t, &r.host.fakeSurfaceHost)
	if !items[0].Disabled || items[0].Accel != AccelLabel(xkb.Keysym('c'), ModCtrl) {
		t.Errorf("Copy with nothing selected is %+v", items[0])
	}
	items[1].OnClick()
	r.router.Press(evdev.BTNRight, r.at(1, 2, 3), 0, NoInputTime)
	lastMenu(t, &r.host.fakeSurfaceHost)[0].OnClick()
	if got, _ := r.SelectedText(); r.host.held != got || got == "" {
		t.Errorf("Copy put %q on the clipboard, want what is selected", r.host.held)
	}
}

func TestDiffViewMarksWords(t *testing.T) {
	r := newDiffRig(t, false, 600)
	got := r.changedWords(diff.Pair{Old: 5, New: 5})
	line := []rune("func Hello(name string, loud bool) {")
	if len(got[DiffOld]) != 0 || len(got[DiffNew]) != 1 || string(line[got[DiffNew][0].From:got[DiffNew][0].To]) != ", loud bool" {
		t.Errorf("changed words are %v", got)
	}
}

func TestDiffViewUnnumberedHasNoNumbers(t *testing.T) {
	shown := func(c DiffConfig) (gutter, rows int) {
		c.Context = 2
		v := NewDiffView(TextFace{Font: monoTestFace(t), Px: 13}, NewDiffText(diffBefore, diffAfter, nil), c)
		arrangeStill(t, v, 520, 460)
		panes, _ := v.blocks[0].panes()
		return panes[0].gutter, len(v.column.Children())
	}
	gutter, rows := shown(DiffConfig{})
	bare, fewer := shown(DiffConfig{Unnumbered: true})
	hunks := len(NewDiffText(diffBefore, diffAfter, nil).Diff().Hunks(2))
	if bare >= gutter || bare <= 0 || fewer != rows-hunks {
		t.Errorf("the gutter is %d wide of %d, and %d rows are left of %d with %d hunks", bare, gutter, fewer, rows, hunks)
	}
}

func TestDiffViewOfNothing(t *testing.T) {
	r := newDiffRig(t, false, 600)
	r.SetText(nil)
	r.settle()
	r.SelectAll()
	if got, ok := r.SelectedText(); ok || len(r.blocks) != 0 {
		t.Errorf("equal texts show %d blocks, %q selected", len(r.blocks), got)
	}
}

func TestDiffViewReadsToAssistiveTechnology(t *testing.T) {
	r := newDiffRig(t, true, 1200)
	st := r.blocks[3].a11yContent(A11yState{})
	if want := "// six\n// seven\nfunc last() int {\n− \treturn 1\n+ \treturn 2\n}"; !strings.HasSuffix(want, st.Text) || !strings.Contains(st.Text, "− \treturn 1\n+ \treturn 2") {
		t.Errorf("reads as %q", st.Text)
	}
}

func longDiff(lines int) *DiffText {
	var a, b strings.Builder
	for i := range lines {
		fmt.Fprintf(&a, "line %d of the text\n", i)
		if i%5 == 0 {
			fmt.Fprintf(&b, "line %d of another text\n", i)
			continue
		}
		fmt.Fprintf(&b, "line %d of the text\n", i)
	}
	return NewDiffText(a.String(), b.String(), nil)
}

// TestDiffViewPaintsWhatShows gates the work a paint of a long diff does.
func TestDiffViewPaintsWhatShows(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	v := NewDiffView(TextFace{Font: monoTestFace(t), Px: 14}, longDiff(5000), DiffConfig{Context: 3})
	const w, h = 600, 300
	root := NewScroll(v)
	root.VerticalOnly = true
	arrangeStill(t, root, w, h)
	cv := render.New(make([]byte, render.Stride(w)*h), render.Stride(w), w, h)
	frame := func() { root.Paint(cv) }
	frame()
	seen := h/v.blocks[0].lineHeight() + 2
	if got := v.cursor[DiffOld].shapes + v.cursor[DiffNew].shapes; got == 0 || got > seen {
		t.Errorf("a paint shaped %d lines, want at most the %d that show", got, seen)
	}
	if allocs := testbuild.AllocsPerRun(50, frame); allocs != 0 {
		t.Errorf("a frame at rest allocates %v times, want 0", allocs)
	}
}

func TestGoldenDiff(t *testing.T) {
	face := monoTestFace(t)
	for name, beside := range map[string]bool{"diff": false, "diff-beside": true} {
		width := 520
		if beside {
			width = 860
		}
		goldenEverywhere(t, name, width, 460, func() (Widget, []goldenOption) {
			v := NewDiffView(TextFace{Font: face, Px: 13}, NewDiffText(diffBefore, diffAfter, nil), DiffConfig{
				Context: 2, SideBySide: beside, Actions: []DiffAction{{Label: "Take Back"}},
			})
			return v, []goldenOption{goldenAfterArrange(func() {
				v.selection = diffSelection{
					side: DiffNew, on: true, anchor: diffPlace{block: 1, row: 5, column: 4}, head: diffPlace{block: 1, row: 6, column: 3},
				}
			})}
		})
	}
}
