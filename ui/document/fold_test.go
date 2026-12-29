package document

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/uifont"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func line(text string) Line { return Line{Parts: []LinePart{{Text: text}}} }

func called(name string, folded bool, lines int) *Section {
	bs := make([]Block, lines)
	for i := range bs {
		bs[i] = para(name + " line")
	}
	return NewSection(SectionSpec{Name: name, Kind: "call", Summary: line("ran " + name), Folded: folded, Blocks: bs})
}

func (s *shown) extent() int {
	s.t.Helper()
	s.settle()
	return s.p.heights.total()
}

func still(t *testing.T, s *shown) {
	t.Helper()
	c := anim.NewClock(time.Now)
	c.SetMotion(anim.MotionNone)
	t.Cleanup(widget.Host(s.v.Widget(), c))
}

func TestAFoldedSectionShowsItsLineAlone(t *testing.T) {
	s := showSections(t, []*Section{said("before", "one"), called("tool", true, 5), said("after", "two")})
	still(t, s)
	folded := s.extent()
	if !s.v.Folded("tool") || s.v.Folded("before") || s.v.Folded("none") {
		t.Fatal("only the section made folded is folded")
	}
	var told []bool
	s.v.OnFold(func(section string, on bool) {
		if section != "tool" {
			t.Errorf("told of %q", section)
		}
		told = append(told, on)
	})
	if !s.v.SetFolded("tool", false) || s.v.SetFolded("tool", false) {
		t.Error("SetFolded does not report the change")
	}
	open := s.extent()
	if least := folded + 4*s.p.m.lineH; open < least {
		t.Errorf("unfolded the document is %dpx tall, want %d at least", open, least)
	}
	if !s.v.SetFolded("tool", true) {
		t.Error("the section does not fold again")
	}
	if got := s.extent(); got != folded {
		t.Errorf("folded again the document is %dpx tall, was %d", got, folded)
	}
	if !slices.Equal(told, []bool{false, true}) {
		t.Errorf("OnFold ran with %v", told)
	}
	if s.v.SetFolded("before", true) || s.v.SetFolded("none", true) {
		t.Error("a section without a summary, or none, folds")
	}
}

func TestAPressFoldsAndAnUpdateKeepsIt(t *testing.T) {
	sections := []*Section{called("tool", true, 3), said("after", "two")}
	s := showSections(t, sections)
	still(t, s)
	s.settle()
	b := s.p.layouts[0].fold.Button
	if st := widget.Describe(b); st.Name != "ran tool" || st.Expansion != widget.ExpansionCollapsed {
		t.Errorf("the line reads as %q, %v", st.Name, st.Expansion)
	}
	at := b.Bounds()
	r := &widget.Router{Root: s.v.Widget()}
	p := widget.Point{X: at.X + 4, Y: at.Y + at.H/2}
	r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	r.Release(evdev.BTNLeft, p, widget.NoInputTime)
	if s.v.Folded("tool") || widget.Describe(b).Expansion != widget.ExpansionExpanded {
		t.Fatal("a press does not unfold the section")
	}
	s.v.Update(Compose(append(sections, said("more", "three"))))
	s.settle()
	if s.v.Folded("tool") {
		t.Error("an update folded the section again")
	}
}

func TestFoldedTextIsNotSelected(t *testing.T) {
	s := showSections(t, []*Section{said("before", "one"), called("tool", true, 2), said("after", "two")})
	still(t, s)
	s.settle()
	s.v.page.SelectPress(widget.Point{})
	s.v.page.SelectDrag(widget.Point{X: viewW, Y: viewH})
	if got, _ := s.v.SelectedText(); got != "one\nran tool\ntwo" {
		t.Errorf("selected %q", got)
	}
}

func TestALongFoldedSectionCostsItsLine(t *testing.T) {
	s := showSections(t, []*Section{called("log", true, 5000), said("after", "two")})
	still(t, s)
	s.settle()
	if got := s.v.Laid(); got > 2 {
		t.Errorf("a folded section laid out %d rows, want its line and the row after", got)
	}
	s.v.SetFolded("log", false)
	s.settle()
	if got := s.v.Laid(); got > 200 {
		t.Errorf("unfolding laid out %d rows, want those near the view", got)
	}
}

func TestRevealUnfolds(t *testing.T) {
	call := NewSection(SectionSpec{Name: "tool", Summary: line("ran"), Folded: true, Blocks: []Block{Code{Text: "x"}}})
	s := showSections(t, []*Section{said("before", strings.Repeat("word ", 2000)), call})
	still(t, s)
	s.settle()
	s.v.Reveal(Mark{Section: "tool", Part: WholeSection})
	if !s.v.Folded("tool") {
		t.Error("showing the section unfolds it")
	}
	s.v.Reveal(Mark{Section: "tool", Part: 0})
	s.settle()
	if _, below := s.hidden("tool"); s.v.Folded("tool") || below != 0 {
		t.Errorf("the part folded away does not show: folded %v, %dpx below the view", s.v.Folded("tool"), below)
	}
}

// TestAFoldSlides walks a fold over its frames: the document's height goes
// one way only and lands where a fold without motion does.
func TestAFoldSlides(t *testing.T) {
	now := time.Unix(0, 0)
	clock := anim.NewClock(func() time.Time { return now })
	s := showSections(t, []*Section{called("tool", true, 5), said("after", "two")})
	folded := s.extent()
	t.Cleanup(widget.Host(s.v.Widget(), clock))
	walk := func(on bool, way int) (last, steps int) {
		last = s.p.heights.total()
		s.v.SetFolded("tool", on)
		for range 30 {
			now = now.Add(10 * time.Millisecond)
			clock.Tick(now)
			s.frame()
			h := s.p.heights.total()
			if (h-last)*way < 0 {
				t.Errorf("folding=%v went from %dpx to %d", on, last, h)
			}
			if h != last {
				steps++
			}
			last = h
		}
		return last, steps
	}
	open, steps := walk(false, 1)
	if steps < 5 || open < folded+4*s.p.m.lineH {
		t.Errorf("unfolding took %d steps to %dpx", steps, open)
	}
	if got, steps := walk(true, -1); steps < 5 || got != folded {
		t.Errorf("folding took %d steps to %dpx, want %d", steps, got, folded)
	}
}

func TestAFoldKeepsWhatIsRead(t *testing.T) {
	sections := append([]*Section{called("tool", true, 40)}, conversation(12)...)
	s := showSections(t, sections)
	still(t, s)
	s.settle()
	s.v.ScrollBy(500)
	s.settle()
	before, _ := s.v.Span("5")
	s.v.SetFolded("tool", false)
	s.settle()
	if after, _ := s.v.Span("5"); after.Top != before.Top {
		t.Errorf("unfolding above the view moved what is read from %d to %d", before.Top, after.Top)
	}
}

// TestAllocBudgetFoldedPaint pins what a frame over a conversation of folded
// and open sections allocates once it is laid out: nothing.
func TestAllocBudgetFoldedPaint(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	s := showSections(t, []*Section{said("before", "one"), called("tool", true, 50), called("open", false, 5), said("after", "two")})
	still(t, s)
	s.settle()
	stride := render.Stride(viewW)
	cv := render.New(make([]byte, stride*viewH), stride, viewW, viewH)
	root := s.v.Widget()
	root.Paint(cv)
	if allocs := testbuild.AllocsPerRun(50, func() { root.Paint(cv) }); allocs > 0 {
		t.Errorf("painting allocates %v times", allocs)
	}
}

func TestASectionsLineIsCalledByItsNameOrItsText(t *testing.T) {
	parts := []LinePart{{Text: "$", Look: "shell"}, {Text: strings.Repeat("go test ", 60), Look: "command", Gives: true}, {Text: "failed"}}
	s := showSections(t, []*Section{
		NewSection(SectionSpec{Name: "text", Kind: "call", Summary: Line{Parts: parts[1:]}, Folded: true, Blocks: []Block{para("a")}}),
		NewSection(SectionSpec{Name: "name", Kind: "call", Summary: Line{Name: "Run the tests", Parts: parts}, Folded: true, Blocks: []Block{para("a")}}),
	})
	for i, want := range []string{parts[1].Text + " failed", "Run the tests"} {
		b := s.p.layouts[s.p.rowOf([]string{"text", "name"}[i], 0)].fold.Button
		if got := widget.Describe(b).Name; got != want {
			t.Errorf("line %d is called %q", i, got)
		}
		if b.Bounds().W > s.p.Bounds().W {
			t.Errorf("line %d is %d wide on a page of %d", i, b.Bounds().W, s.p.Bounds().W)
		}
	}
}

func TestGoldenFold(t *testing.T) {
	mono, err := render.LoadFont(uifont.Mono)
	if err != nil {
		t.Fatal(err)
	}
	widget.SetFaceResolver(func(family string, _ int) (render.Font, bool) { return mono, family == css.Monospace })
	t.Cleanup(func() { widget.SetFaceResolver(nil) })
	const sheet = `
.doc-said { background-color: @card_bg_color; padding: 10px 12px; border-radius: 8px; }
.doc-call { padding: 6px 8px; border-radius: 8px; background-color: alpha(@muted_bg_color, 0.6); }
.doc-code { background-color: @window_bg_color; border-radius: 6px; }
.doc-fold-code { font-family: monospace; }
.doc-block { padding-top: 10px; }
`
	was := widget.Current()
	t.Cleanup(func() { widget.SetTheme(was) })
	for _, shot := range []struct {
		name string
		th   *widget.Theme
	}{{"fold", widget.DarkTheme()}, {"fold-light", widget.LightTheme()}} {
		for _, scale := range []struct {
			suffix string
			of     render.DeviceScale
		}{{"", render.DeviceScale{Num: 1, Denom: 1}}, {"-2x", render.DeviceScale{Num: 2, Denom: 1}}} {
			widget.SetTheme(shot.th)
			s := showSections(t, []*Section{
				said("a", "Rename the flag and run the tests."),
				NewSection(SectionSpec{Name: "read", Kind: "call", Folded: true, Summary: Line{Icon: "folder", Parts: []LinePart{{Text: "Read"}, {Text: "cmd/main.go", Look: "code"}}}, Blocks: []Block{Code{Text: "package main"}}}),
				NewSection(SectionSpec{Name: "run", Kind: "call", Summary: Line{Parts: []LinePart{{Text: "Ran"}, {Text: "go test ./...", Look: "code"}}}, Blocks: []Block{Code{Text: "ok   lib/diff   0.41s\nok   lib/vt     0.77s"}}}),
				said("b", "Done: the tests pass."),
			})
			still(t, s)
			checkGolden(t, s, sheet, shot.name+scale.suffix, scale.of)
		}
	}
}

func checkGolden(t *testing.T, s *shown, sheet, name string, scale render.DeviceScale) {
	t.Helper()
	widget.LoadStylesheet(sheet)
	t.Cleanup(func() { widget.LoadStylesheet("") })
	const h = 300
	root := s.v.Widget()
	widget.SetDeviceScale(root, scale)
	for range 4 {
		root.Arrange(render.Rect{W: viewW, H: h})
	}
	w, high := viewW*scale.Num/scale.Denom, h*scale.Num/scale.Denom
	stride := render.Stride(w)
	buf := make([]byte, stride*high)
	cv := render.NewScaled(buf, stride, w, high, scale)
	cv.Clear(cv.Rect(), widget.Current().Bg)
	root.Paint(cv)
	golden.Check(t, "testdata/golden", name, render.NRGBA(buf, stride, w, high), golden.Tolerance{})
}
