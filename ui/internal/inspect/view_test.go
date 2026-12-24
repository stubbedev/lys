package inspect

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/widget"
)

const viewW, viewH = 300, 200

type viewRig struct {
	*View
	root   widget.Widget
	button *widget.Button
	// save is the button's label.
	save *widget.Label
	owed int
}

func newViewRig(t *testing.T) *viewRig {
	t.Helper()
	root, router, button := inspectTree(t)
	r := &viewRig{root: root, button: button, save: button.Children()[0].(*widget.Label)}
	r.View = NewView("window", router, func() []widget.Widget { return []widget.Widget{root} }, func() { r.owed++ })
	t.Cleanup(r.End)
	r.paint(t)
	r.Begin()
	return r
}

func canvas(w, h int, scale render.DeviceScale) *render.Canvas {
	dw, dh := w*scale.Num/scale.Denom, h*scale.Num/scale.Denom
	return render.NewScaled(make([]byte, render.Stride(dw)*dh), render.Stride(dw), dw, dh, scale)
}

func whole() render.DeviceScale { return render.FractionalScale(render.FractionalDenom) }

func (r *viewRig) paint(t *testing.T) {
	t.Helper()
	widget.ArrangeOwn(r.root, render.Rect{W: viewW, H: viewH})
	widget.CollectDamage(r.root)
	widget.PaintRoot(canvas(viewW, viewH, whole()), r.root)
}

func (r *viewRig) pass(t *testing.T, p repaint.Pass) {
	t.Helper()
	r.Painting()
	if p.Drawn {
		r.paint(t)
	}
	r.Pass(p)
}

func texts(rows []Row) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.Text
	}
	return out
}

func wantRow(t *testing.T, rows []Row, text string) {
	t.Helper()
	if !slices.Contains(texts(rows), text) {
		t.Errorf("no row %q in\n%s", text, strings.Join(texts(rows), "\n"))
	}
}

// The frame's rows say what the counters say, and a pass that did nothing
// leaves them, and the widgets' part in them, as they are.
func TestAViewShowsTheLastFrameThatDidAnything(t *testing.T) {
	r := newViewRig(t)
	counters := func() [3]int {
		return [3]int{widget.MeasureCount(r.root), widget.ArrangeCount(r.root), widget.RestyleCount(r.root)}
	}
	was := counters()
	r.save.SetText("save it all")
	damage := []render.Rect{{X: 1, Y: 2, W: 10, H: 5}, {X: 20, Y: 2, W: 3, H: 3}}
	r.pass(t, repaint.Pass{Drawn: true, Damage: damage, Pixels: 80})
	now := counters()
	rows := r.FrameRows(40)
	for k, name := range []string{"M measured", "A arranged", "S restyled"} {
		wantRow(t, rows, fmt.Sprintf("%s %d", name, now[k]-was[k]))
	}
	if now[0] == was[0] {
		t.Fatal("the change measured nothing")
	}
	wantRow(t, rows, "window: frame 1")
	wantRow(t, rows, "damage 59 px, rects 2")
	wantRow(t, rows, "repainted 80 px")
	wantRow(t, rows, "drawn on the CPU")

	clear(damage)
	owed, cost := r.owed, r.widgets[1].Work
	r.pass(t, repaint.Pass{})
	if got := r.FrameRows(40); !slices.Equal(got, rows) || r.widgets[1].Work != cost {
		t.Errorf("a pass that did nothing changed the frame shown to\n%s", strings.Join(texts(got), "\n"))
	}
	if r.owed != owed {
		t.Error("a pass that did nothing owes a redraw")
	}

	widget.Rearrange(r.button)
	widget.ArrangeOwn(r.button, r.button.Bounds())
	r.pass(t, repaint.Pass{})
	wantRow(t, r.FrameRows(40), "no pixel changed: nothing drawn")
	if r.owed == owed {
		t.Error("a pass that arranged and drew nothing is not shown")
	}
}

// What a surface cost before the inspector came on is not charged to its
// next frame.
func TestAViewBegunChargesNothingBefore(t *testing.T) {
	r := newViewRig(t)
	for _, in := range r.widgets {
		if in.Work != (widget.Work{}) {
			t.Fatalf("%T starts with %+v", in.Widget, in.Work)
		}
	}
	r.pass(t, repaint.Pass{})
	if r.owed != 0 {
		t.Error("a pass after the view began found work")
	}
}

// Every field of the GPU's stats is told, by its name in words.
func TestEveryFieldOfTheStatsIsTold(t *testing.T) {
	got := statItems(struct{ Draws, ShadedPixels int }{3, 12000})
	if want := []string{"draws 3", "shaded pixels 12000"}; !slices.Equal(got, want) {
		t.Errorf("stats read %q, want %q", got, want)
	}
	r := newViewRig(t)
	r.pass(t, repaint.Pass{Drawn: true, GPU: &gpu.FrameStats{Prims: 41, Draws: 7, TextureUploads: 2}})
	all := strings.Join(texts(r.FrameRows(40)), "\n")
	for _, want := range []string{"prims 41", "draws 7", "texture uploads 2"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	for _, line := range pack(statItems(gpu.FrameStats{}), 40) {
		if len(line) > 40 {
			t.Errorf("line %q is longer than 40", line)
		}
	}
}

// The selection says where the widget is, how it measures, what it cost
// and how it is styled; it goes with the widget.
func TestTheSelectionDescribesTheWidget(t *testing.T) {
	r := newViewRig(t)
	if rows := r.SelectionRows(40); rows != nil {
		t.Errorf("without a selection the rows are %v", texts(rows))
	}
	r.button.SetID("save")
	r.button.SetInlineStyle("padding-left: 7px")
	r.pass(t, repaint.Pass{Drawn: true})
	b := r.button.Bounds()
	r.PointAt(widget.Point{X: b.X + 1, Y: b.Y + 1})
	if !r.Select() || r.Selected() != widget.Widget(r.button) {
		t.Fatalf("%T selected, want the button", r.Selected())
	}
	rows := r.SelectionRows(40)
	wantRow(t, rows, `selected Button "toolbar:save"`)
	wantRow(t, rows, "in Box")
	wantRow(t, rows, "node button#save")
	wantRow(t, rows, "bounds "+rectText(b))
	wantRow(t, rows, "  padding-left: 7px")
	if !slices.ContainsFunc(texts(rows), func(s string) bool { return strings.Contains(s, fmt.Sprintf(": min %d, natural ", b.H)) }) {
		t.Errorf("no measure in\n%s", strings.Join(texts(rows), "\n"))
	}

	r.root.(*widget.Box).Remove(r.button)
	r.pass(t, repaint.Pass{Drawn: true})
	if r.Selected() != nil || r.SelectionRows(40) != nil {
		t.Error("a widget that left the tree stays selected")
	}
}

// The keys walk the widgets shown: to the one around, inside, before and
// after, staying where there is none.
func TestWalkingFollowsTheTree(t *testing.T) {
	r := newViewRig(t)
	kids := r.root.(*widget.Box).Children()
	r.Walk(StepParent)
	if r.pointed != r.router.Focused() {
		t.Fatalf("the walk starts at %T, want the focused widget", r.pointed)
	}
	for _, step := range []struct {
		by   Step
		want widget.Widget
	}{
		{StepNext, kids[2]},
		{StepPrevious, kids[1]},
		{StepPrevious, kids[0]},
		{StepPrevious, kids[0]},
		{StepParent, r.root},
		{StepParent, r.root},
		{StepNext, r.root},
		{StepChild, kids[0]},
	} {
		r.Walk(step.by)
		if r.pointed != step.want {
			t.Fatalf("step %d leads to %T %q, want %T", step.by, r.pointed, nameOf(r.pointed), step.want)
		}
	}
	kids[1].(*widget.Label).SetVisible(false)
	r.pass(t, repaint.Pass{Drawn: true})
	r.Walk(StepNext)
	if r.pointed != kids[2] {
		t.Errorf("the walk stops at %T, want it past the hidden label", r.pointed)
	}
}

// Drawing the view reads it alone: it leaves the widgets, their counters
// and their damage as they are, at any scale.
func TestPaintingAViewTouchesNoWidget(t *testing.T) {
	r := newViewRig(t)
	r.save.SetText("save it")
	r.pass(t, repaint.Pass{Drawn: true, Damage: []render.Rect{{W: 40, H: 40}}})
	r.PointAt(widget.Point{X: 20, Y: 20})
	r.Select()
	before := widget.DumpTree(r.root, r.router)
	was := [3]int{widget.MeasureCount(r.root), widget.ArrangeCount(r.root), widget.RestyleCount(r.root)}
	for _, num := range []int{render.FractionalDenom, 150, 240} {
		cv := canvas(viewW, viewH, render.FractionalScale(num))
		r.Paint(cv)
		if cv.Touched() == 0 {
			t.Errorf("at %d/120 the view drew nothing", num)
		}
	}
	if after := widget.DumpTree(r.root, r.router); after != before {
		t.Errorf("drawing the view changed the tree from\n%sto\n%s", before, after)
	}
	if now := [3]int{widget.MeasureCount(r.root), widget.ArrangeCount(r.root), widget.RestyleCount(r.root)}; now != was {
		t.Errorf("drawing the view moved the counters from %v to %v", was, now)
	}
	if rects, any := widget.CollectDamage(r.root); any {
		t.Errorf("drawing the view damaged %v", rects)
	}
}

// The widgets that did work are washed in its color, the ones that did
// none are left clear.
func TestTheWidgetsThatWorkedAreToldApart(t *testing.T) {
	r := newViewRig(t)
	kids := r.root.(*widget.Box).Children()
	alphaAt := func(w widget.Widget) byte {
		pix := make([]byte, render.Stride(viewW)*viewH)
		r.Paint(render.New(pix, render.Stride(viewW), viewW, viewH))
		b := w.(widget.Boundser).Bounds()
		return pix[(b.Y+b.H-3)*render.Stride(viewW)+(b.X+b.W/2)*4+3]
	}
	if got := alphaAt(kids[1]); got != 0 {
		t.Errorf("a label that did nothing is washed %d strong", got)
	}
	kids[1].(*widget.Label).SetText("a hint")
	r.pass(t, repaint.Pass{Drawn: true})
	if got := alphaAt(kids[1]); got == 0 {
		t.Error("a label that measured is not washed")
	}
	if got := costLetters(widget.Work{Measures: 2, Paints: 1}); got != "M2 P1" {
		t.Errorf("work reads %q", got)
	}
}

func TestShortType(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"*widget.Button", "Button"},
		{"*widget.Box", "Box"},
		{"*foo.Bar", "foo.Bar"},
		{"Bare", "Bare"},
	} {
		if got := shortType(c.in); got != c.want {
			t.Errorf("shortType(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
