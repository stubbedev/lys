package widgets

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

// codeOn is a code view under the shell's stylesheet for cfg's palette,
// laid out w by h.
func codeOn(t *testing.T, cfg *config.Config, text, name string, w, h int) (*widget.Box, *CodeView) {
	t.Helper()
	c := NewCodeView(treetest.Font(t), 13)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(c, true)
	root.AttachStylesheet(apptheme.New(cfg).Sheet)
	c.SetText(text, name)
	layoutAt(root, w, h)
	return root, c
}

func paletteOf(t *testing.T, cfg *config.Config) *colors.Palette {
	t.Helper()
	p, err := styling.ConfigPalette(cfg.Styling)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// rowOf is the row showing line i.
func rowOf(t *testing.T, c *CodeView, i int) *codeRow {
	t.Helper()
	for _, r := range c.bound {
		if r.line == i {
			return r
		}
	}
	t.Fatalf("line %d is not shown", i)
	return nil
}

// lineMarkup is the markup line i of the view was bound with.
func lineMarkup(t *testing.T, c *CodeView, i int) string {
	t.Helper()
	return rowOf(t, c, i).code.Markup()
}

// spanOf is the span tag the markup opens before word.
func spanOf(markup, word string) string {
	at := strings.Index(markup, ">"+word+"<")
	if at < 0 {
		return ""
	}
	return markup[strings.LastIndex(markup[:at], "<span"):at]
}

// Tokens take their colors from the theme's palette: the same Go source
// is painted in the dark palette's colors and in a light palette's, and
// each role in its own.
func TestTokensTakeThePalettesColors(t *testing.T) {
	src := "package main\n\n// greet says hello.\nfunc greet(n int) string { return \"hi\" + strconv.Itoa(42) }\n"
	dark := config.Defaults()
	light := config.Defaults()
	light.Styling.Appearance = config.AppearanceLight
	light.Styling.PaletteBaseTheme = "gruvbox-dark"
	for _, cfg := range []*config.Config{dark, light} {
		p := paletteOf(t, cfg)
		_, c := codeOn(t, cfg, src, "greet.go", 360, 400)
		line := lineMarkup(t, c, 3)
		for word, want := range map[string]render.Color{"func": p.Primary, "int": p.Blue, `&quot;hi&quot;`: p.Green, "42": p.Yellow} {
			if tag := spanOf(line, word); !strings.Contains(tag, HexColor(want)) {
				t.Errorf("%s: %q is %q, want %s", cfg.Styling.Appearance, word, tag, HexColor(want))
			}
		}
		if tag := spanOf(lineMarkup(t, c, 2), "// greet says hello."); !strings.Contains(tag, HexColor(p.FgMuted)) || !strings.Contains(tag, "italic") {
			t.Errorf("%s: the comment is %q", cfg.Styling.Appearance, tag)
		}
	}
	if paletteOf(t, dark).Primary == paletteOf(t, light).Primary {
		t.Fatal("the two palettes share their accent: the test proves nothing")
	}
}

// A text with nothing to say what it is shows plain, line numbers and
// all; copied source whose first line gives it away, and a script whose
// #! line names its interpreter, are highlighted.
func TestALanguageIsFoundByNameShebangOrNotAtAll(t *testing.T) {
	cfg := config.Defaults()
	_, plain := codeOn(t, cfg, "just some words\nand more", "", 360, 400)
	if m, num := lineMarkup(t, plain, 0), rowOf(t, plain, 1).num.Text(); strings.Contains(m, "<span") || num != "2" {
		t.Errorf("plain text: %q, gutter %q", m, num)
	}
	_, copied := codeOn(t, cfg, "package main\n\nfunc main() {}\n", "", 360, 400)
	if tag := spanOf(lineMarkup(t, copied, 2), "func"); !strings.Contains(tag, HexColor(paletteOf(t, cfg).Primary)) {
		t.Errorf("copied Go source: the keyword is %q", tag)
	}
	_, script := codeOn(t, cfg, "#!/bin/sh\nif true; then echo hi; fi\n", "", 360, 400)
	if tag := spanOf(lineMarkup(t, script, 1), "if"); !strings.Contains(tag, HexColor(paletteOf(t, cfg).Primary)) {
		t.Errorf("the shell keyword is %q", tag)
	}
}

// Only the lines that fit are found, highlighted and bound: a long file
// costs the pane's height, laying it out again costs nothing, and a
// taller pane highlights only the lines it adds.
func TestOnlyTheLinesThatFitAreHighlighted(t *testing.T) {
	root, c := codeOn(t, config.Defaults(), longSource(5000), "big.go", 360, 300)
	shown := len(c.bound)
	if shown == 0 || shown > 40 {
		t.Fatalf("%d lines shown in 300px", shown)
	}
	if c.highlighted != shown {
		t.Errorf("%d lines highlighted for %d shown", c.highlighted, shown)
	}
	if found := len(c.lines); found > shown+1 {
		t.Errorf("%d lines found for %d shown", found, shown)
	}
	allocs := testbuild.AllocsPerRun(20, func() { layoutAt(root, 360, 300) })
	if c.highlighted != shown {
		t.Errorf("laying the same text out again highlighted %d more lines", c.highlighted-shown)
	}
	if allocs > 0 {
		t.Errorf("laying the same text out again allocates %.0f times", allocs)
	}
	layoutAt(root, 360, 600)
	taller := len(c.bound)
	if taller <= shown || c.highlighted != taller {
		t.Errorf("a taller pane shows %d lines and highlighted %d in all", taller, c.highlighted)
	}
}

// A construct spanning lines carries on when the lines below it are
// first shown later.
func TestALineShownLaterCarriesTheStateAbove(t *testing.T) {
	src := "/* a comment\nstill the comment\n*/ int x;\n"
	root, c := codeOn(t, config.Defaults(), src, "a.c", 360, 1)
	layoutAt(root, 360, 400)
	if tag := spanOf(lineMarkup(t, c, 1), "still the comment"); !strings.Contains(tag, "italic") {
		t.Errorf("the second line of the comment is %q", tag)
	}
}

// Tabs advance to the next stop of four, a carriage return is dropped,
// and markup in the text stays text.
func TestLinesAreShownAsTheyRead(t *testing.T) {
	_, c := codeOn(t, config.Defaults(), "\ta\tb\r\n<i>x</i> & y\n", "", 360, 400)
	if got := rowOf(t, c, 0).code.Text(); got != "    a   b" {
		t.Errorf("line 1 reads %q", got)
	}
	if got := rowOf(t, c, 1).code.Text(); got != "<i>x</i> & y" {
		t.Errorf("line 2 reads %q", got)
	}
}

// A line longer than a pane could ever show is cut, so a minified file
// lays out a bounded amount.
func TestAHugeLineIsCut(t *testing.T) {
	_, c := codeOn(t, config.Defaults(), strings.Repeat("é", codeLineBytes), "", 360, 400)
	if got := len(rowOf(t, c, 0).code.Text()); got > codeLineBytes {
		t.Errorf("the line holds %d bytes, want at most %d", got, codeLineBytes)
	}
}

// Lines and their numbers shape in the configured monospace family from
// their first layout on: "iiii" and "MMMM" are equally wide.
func TestLinesAreMonospaced(t *testing.T) {
	widget.SetFaceResolver(apptheme.FontResolver)
	t.Cleanup(func() { widget.SetFaceResolver(nil) })
	_, c := codeOn(t, config.Defaults(), "iiii\nMMMM\n", "", 360, 400)
	narrow := rowOf(t, c, 0).code.Measure(widget.Row, -1).Nat
	wide := rowOf(t, c, 1).code.Measure(widget.Row, -1).Nat
	if narrow != wide {
		t.Errorf("iiii is %dpx and MMMM %dpx: the lines are not monospaced", narrow, wide)
	}
}

// layoutAt measures and arranges root at w x h, building the visible rows.
func layoutAt(root widget.Widget, w, h int) {
	widget.SizeWithin(root, widget.Size{W: w, H: h})
	root.Arrange(render.Rect{W: w, H: h})
}

// longSource is Go source of n short lines.
func longSource(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("x := " + strconv.Itoa(i) + " // line\n")
	}
	return b.String()
}

// codeFrames is a code view of text under the shell's stylesheet,
// hosted w x h at scale 1.5 in a frame driver drawing on the CPU, and
// its first frame.
func codeFrames(t *testing.T, text string, w, h int) (*treetest.Frames, *CodeView, treetest.FrameStat) {
	t.Helper()
	c := NewCodeView(treetest.Font(t), 13)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(c, true)
	root.AttachStylesheet(apptheme.New(config.Defaults()).Sheet)
	c.SetText(text, "big.go")
	d := treetest.NewFrames(treetest.DrawRaster)
	d.Start(t, root, w, h, 180, render.Color(0xff1e1e2e))
	return d, c, d.Frame(t)
}

// boundLines is the first line on show and how many are.
func boundLines(c *CodeView) (first, n int) {
	if len(c.bound) == 0 {
		return 0, 0
	}
	return c.bound[0].line, len(c.bound)
}

// The first frame of a 5,000-line file highlights its first screen
// alone; each wheel, touchpad and page step down and back up after it
// moves the pixels on show, highlights at most the lines it brings into
// view and paints no more than the strip it exposes (the cost of a Base
// scroll view's step, #567), the window then showing what painting it
// whole would.
func TestAScrollStepBindsAndPaintsOnlyWhatItExposes(t *testing.T) {
	d, c, first := codeFrames(t, longSource(5000), 360, 300)
	if _, n := boundLines(c); n == 0 || n > 40 || c.highlighted != n || first.Painted == 0 {
		t.Fatalf("the first frame shows %d lines, highlighted %d and painted %d device px: want the first screen's alone", n, c.highlighted, first.Painted)
	}
	wheel, page := codeWheelLines*c.lineH, c.page()
	viewW := d.DeviceRect(c.view).W
	for _, s := range []struct {
		name  string
		n, px int
		step  func()
	}{
		{"wheel down", 12, wheel, func() { c.ScrollBy(0, 1) }},
		{"touchpad down", 12, 8, func() { c.ScrollPixels(0, 7.3) }},
		{"page down", 6, page, func() { c.PageDown() }},
		{"touchpad up", 12, 8, func() { c.ScrollPixels(0, -7.3) }},
		{"wheel up", 12, wheel, func() { c.ScrollBy(0, -1) }},
		{"page up", 3, page, func() { c.PageUp() }},
	} {
		for i := range s.n {
			from, n := boundLines(c)
			before := c.highlighted
			s.step()
			st := d.Frame(t)
			to, m := boundLines(c)
			exposed := 0
			for line := to; line < to+m; line++ {
				if line < from || line >= from+n {
					exposed++
				}
			}
			if got := c.highlighted - before; got > exposed {
				t.Errorf("%s step %d highlighted %d lines bringing %d into view", s.name, i, got, exposed)
			}
			if st.Moves != 1 || st.Copied != 1 {
				t.Errorf("%s step %d copied %d of %d moves, want the one it made", s.name, i, st.Copied, st.Moves)
			}
			if strip := (s.px*180/120 + 2) * viewW; st.Painted == 0 || st.Painted > strip {
				t.Errorf("%s step %d painted %d device px bringing %d lines into view, want the strip it exposed, at most %d", s.name, i, st.Painted, exposed, strip)
			}
			d.CheckWhole(t)
		}
	}
	if from, _ := boundLines(c); from == 0 {
		t.Error("the steps left the text at its start: the test proves nothing about scrolling back")
	}
}

// A scroll stops at the text's ends: back past the first line, and on
// past the last once its end stands at the view's, to within a device
// grid step, nothing moves, is highlighted or painted; a text shorter
// than its view does not scroll at all; touchpad motion short of a grid
// step waits for the next.
func TestAScrollStopsAtTheTextsEnds(t *testing.T) {
	d, c, _ := codeFrames(t, longSource(60), 360, 300)
	still := func(name string, step func()) {
		t.Helper()
		before, top, into := c.highlighted, c.top, c.into
		step()
		if st := d.Frame(t); st.Painted != 0 || st.Moves != 0 || c.highlighted != before || c.top != top || c.into != into {
			t.Errorf("%s moved %d,%d to %d,%d, painted %d device px in %d moves and highlighted %d lines: want nothing", name, top, into, c.top, c.into, st.Painted, st.Moves, c.highlighted-before)
		}
	}
	still("a wheel notch up at the start", func() { c.ScrollBy(0, -1) })
	still("a page up at the start", func() { c.PageUp() })
	still("a touchpad's 1.5 px", func() { c.ScrollPixels(0, 1.5) })
	c.ScrollPixels(0, 1.5)
	if st := d.Frame(t); st.Moves != 1 || c.into != 2 {
		t.Errorf("the touchpad's next 1.5 px moved %d times to %d px into the first line, want once to the grid step 2", st.Moves, c.into)
	}
	for range 100 {
		if !c.PageDown() {
			break
		}
		d.Frame(t)
	}
	last := c.bound[len(c.bound)-1]
	if last.line != 59 {
		t.Fatalf("paging down ended on line %d, want the last, 59", last.line+1)
	}
	if gap := c.view.Y + c.view.H - (last.code.Bounds().Y + last.code.Bounds().H); gap < 0 || gap >= widget.DeviceGrid(c) {
		t.Errorf("the last line ends %d px above the view's end, want within a grid step, %d", gap, widget.DeviceGrid(c))
	}
	still("a page down at the end", func() { c.PageDown() })
	still("a wheel notch down at the end", func() { c.ScrollBy(0, 1) })
	d.CheckWhole(t)

	short, cs, _ := codeFrames(t, longSource(3), 360, 300)
	if cs.PageDown() || cs.scrollBy(40) {
		t.Error("a text shorter than its view scrolled")
	}
	if st := short.Frame(t); st.Painted != 0 {
		t.Errorf("a text shorter than its view painted %d device px for a scroll", st.Painted)
	}
}

// A view told the text goes on shows its note after the last line, which
// the scroll reaches; without one the last line ends the text.
func TestTheNoteOnMoreFollowsTheLastLine(t *testing.T) {
	d, c, _ := codeFrames(t, longSource(60), 360, 300)
	c.SetMore("the file goes on")
	d.Frame(t)
	for c.PageDown() {
		d.Frame(t)
	}
	if got := c.shown[len(c.shown)-1]; got != widget.Widget(c.more) {
		t.Fatalf("the view ends on %T, want the note", got)
	}
	note, line := c.more.Bounds(), c.bound[len(c.bound)-1]
	if line.line != 59 || note.Y < line.code.Bounds().Y+line.code.Bounds().H || note.Y+note.H > c.view.Y+c.view.H {
		t.Errorf("the note lies at %v after line %d at %v in the view %v, want under the last line, in view", note, line.line+1, line.code.Bounds(), c.view)
	}
	d.CheckWhole(t)
	c.SetMore("")
	d.Frame(t)
	if got := c.shown[len(c.shown)-1]; got == widget.Widget(c.more) {
		t.Error("the note still shows after it was taken away")
	}
}
