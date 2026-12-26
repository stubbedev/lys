package htmlview

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// A selection redraws only the lines it passes, and leaves the document as one
// drawn afresh with it.
func TestWhatAChangeOfTheSelectionRedrawsIsAllItChanges(t *testing.T) {
	line := `<p>The quick brown fox jumps over the lazy dog, again and again.</p>`
	lines := strings.Repeat(line, 8)
	for name, html := range map[string]string{
		"paragraphs":     lines,
		"small lines":    `<div style="font-size:30px;line-height:9px">` + lines + `</div>`,
		"decorations":    `<div style="text-decoration:underline red;text-underline-offset:14px;text-shadow:0 20px blue">` + lines + `</div>`,
		"cells":          `<table border="1"><tr><td>` + line + line + `</td><td>` + lines + `</td><td>` + line + `</td></tr></table>`,
		"floats":         `<img alt="the text of a picture" style="float:left"><div style="float:right;width:90px">` + line + `</div>` + lines,
		"two directions": strings.Repeat(`<p>one two שלום עולם three four مرحبا five six seven</p>`, 8),
		"scaled":         `<div style="transform:scale(.5) translateY(-90px)">` + lines + `</div>`,
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, `<style>*{margin:0}</style>`+html, nil, Viewport{Width: 300, DPR: 1.5})
			if err := d.SetSelectionColors(render.RGB(0x40, 0, 0x80), render.RGB(0xff, 0xff, 0)); err != nil {
				t.Fatal(err)
			}
			whole(t, d)
			w, h := d.Width(), d.Height()
			for _, step := range []struct {
				name string
				do   func() error
			}{
				{"a press", func() error { return d.Press(w/2, h/2, 1, false) }},
				{"a drag down", func() error { return d.Drag(w/3, h-20) }},
				{"a drag back up past the press", func() error { return d.Drag(w/4, 20) }},
				{"a drag along the line", func() error { return d.Drag(w/2, 20) }},
				{"a release", func() error { return d.Release(w/2, 20) }},
				{"a character back", func() error { return d.Extend(ClusterBack) }},
				{"a word on", func() error { return d.Extend(WordForward) }},
				{"a line down", func() error { return d.Extend(LineDown) }},
				{"the end of the line", func() error { return d.Extend(LineEnd) }},
				{"the end", func() error { return d.Extend(DocumentEnd) }},
				{"the start", func() error { return d.Extend(DocumentStart) }},
				{"all", d.SelectAll},
				{"a word", func() error { return d.Press(w/2, h/2, 2, false) }},
				{"a paragraph", func() error { return d.Press(w/2, h/2, 3, false) }},
				{"a press beside it", func() error { return d.Press(w/2, 10, 1, true) }},
				{"another press", func() error { return d.Press(w/2, 10, 1, false) }},
			} {
				if err := step.do(); err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				got := whole(t, d)
				if err := d.restart(); err != nil {
					t.Fatal(err)
				}
				if want := whole(t, d); !slices.Equal(got.Pix, want.Pix) {
					t.Errorf("after %s the document is not as it is drawn afresh", step.name)
				}
			}
		})
	}
}

// A press, a drag and a release leave the document as one drawn afresh in the
// state they put it in, and a press redraws nothing where no rule names it.
func TestAPressShowsTheStyleOfWhatIsPressed(t *testing.T) {
	const page = `<style>*{margin:0}p{height:60px}%s</style><p>first</p><p>before <a href="#a" id="l">a link</a> after</p><p>last</p>`
	for name, c := range map[string]struct {
		rule  string
		shows bool
	}{
		"a colour":          {"#l:active{color:#c00}", true},
		"a background":      {"#l:active{background:#ff0}", true},
		"a layout":          {"#l:active{padding:0 9px}", true},
		"the paragraph":     {"p:active{background:#ff0}", true},
		"the focus":         {"#l:focus{outline:0;background:#ff0}", true},
		"what is hovered":   {"#l:hover{color:#c00}", false},
		"nothing to change": {"a{outline:0}", false},
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, strings.Replace(page, "%s", c.rule, 1), nil, Viewport{Width: 300, DPR: 1.5})
			x, y := linkCentre(t, d)
			if _, _, err := d.Hover(x, y); err != nil {
				t.Fatal(err)
			}
			hovered := whole(t, d)
			for _, step := range []struct {
				name string
				do   func() error
			}{
				{"the press", func() error { return d.Press(x, y, 1, false) }},
				{"a drag away", func() error { return d.Drag(x, 5) }},
				{"the release", func() error { return d.Release(x, 5) }},
				{"a press beside it", func() error { return d.Press(x, 5, 1, false) }},
				{"its release over the link", func() error { return d.Release(x, y) }},
			} {
				if err := step.do(); err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				got := whole(t, d)
				if step.name == "the press" && slices.Equal(got.Pix, hovered.Pix) == c.shows {
					t.Errorf("the press shows a change %t, want %t", !c.shows, c.shows)
				}
				if err := d.restart(); err != nil {
					t.Fatal(err)
				}
				if want := whole(t, d); !slices.Equal(got.Pix, want.Pix) {
					t.Errorf("after %s the document is not as it is drawn afresh", step.name)
				}
			}
		})
	}
}

func TestAPressNoRuleNamesRedrawsNothing(t *testing.T) {
	d := prepare(t, `<style>a:focus{outline:0}</style><p>before <a href="#a" id="l">a link</a> after</p>`, nil, Viewport{Width: 300, DPR: 1})
	tile, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	x, y := linkCentre(t, d)
	version := tile.shown.Version
	if err := errors.Join(d.Press(x, y, 1, false), d.Release(x, y)); err != nil {
		t.Fatal(err)
	}
	if tile.shown.Version != version {
		t.Errorf("the press redraws %v", tile.shown.Dirty)
	}
}

func TestAStepOfASelectionRedrawsTheLinesItPasses(t *testing.T) {
	d := prepare(t, `<body style="margin:0;font:14px/20px sans-serif">`+strings.Repeat(`<p style="margin:0">words</p>`, 40), nil, Viewport{Width: 300, DPR: 1})
	tile, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Press(2, 45, 1, false); err != nil {
		t.Fatal(err)
	}
	if err := d.Drag(30, 710); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name  string
		do    func() error
		lines image.Rectangle
	}{
		{"a drag up two lines", func() error { return d.Drag(30, 670) }, image.Rect(0, 660, 300, 720)},
		{"a drag along a line", func() error { return d.Drag(20, 670) }, image.Rect(0, 660, 300, 680)},
		{"a drag to where it was", func() error { return d.Drag(20, 670) }, image.Rectangle{}},
		{"a character back", func() error { return d.Extend(ClusterBack) }, image.Rect(0, 660, 300, 680)},
		{"a line down", func() error { return d.Extend(LineDown) }, image.Rect(0, 660, 300, 700)},
	} {
		version := tile.shown.Version
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		if step.lines.Empty() {
			if tile.shown.Version != version {
				t.Errorf("%s redraws %v", step.name, tile.shown.Dirty)
			}
			continue
		}
		if got := tile.shown.Dirty; tile.shown.Version != version+1 || got.Empty() || !got.In(step.lines) {
			t.Errorf("%s redraws the rows %v %d times, want those in %v once", step.name, got, tile.shown.Version-version, step.lines)
		}
	}
}

// One character more or less takes as much of a long selection as of a short
// one.
func TestAStepOfALongSelectionAllocatesAsMuchAsOfAShortOne(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const words = "some words of text on a line"
	for name, html := range map[string]func(times int) string{
		"paragraphs":        func(times int) string { return strings.Repeat(`<p>`+words+`</p>`, times) },
		"one block of text": func(times int) string { return `<pre>` + strings.Repeat(words+"\n", times) + `</pre>` },
	} {
		allocs := func(size int) float64 {
			d := prepare(t, `<style>*{margin:0}</style>`+html(size/len(words)), nil, Viewport{Width: 700, DPR: 1})
			if err := d.SelectAll(); err != nil {
				t.Fatal(err)
			}
			steps, i := []Motion{ClusterBack, ClusterForward}, 0
			return testbuild.AllocsPerRun(20, func() {
				if err := d.Extend(steps[i%2]); err != nil {
					t.Fatal(err)
				}
				if _, _, _, ok := d.Focus(); !ok {
					t.Fatal("the selection has no focus")
				}
				i++
			})
		}
		if short, long := allocs(1<<10), allocs(1<<20); long != short {
			t.Errorf("%s: a step allocates %v times with 1 MB selected, %v with 1 KB", name, long, short)
		}
	}
}

// wholeSteps are the steps through a text read whole.
var wholeSteps = map[string]func(rs []rune, r int) int{
	"to the next character":     text.NextCluster,
	"to the previous character": text.PrevCluster,
	"to the end of a word":      text.WordEnd,
	"to the start of a word":    text.WordStart,
	"over white space on":       clusterStep(1),
	"over white space back":     clusterStep(-1),
}

func TestAStepStartsFromItsOwnNode(t *testing.T) {
	d := prepare(t, `<p>👨👩👧👦</p><p>plain words</p>`, nil, Viewport{Width: 700, DPR: 1})
	texts := d.textNodes()
	for range 2 {
		for i, want := range []int{8, 5} {
			if got := d.stepped(onerender.TextPosition{Node: texts[i], Offset: 4}, text.WordEnd); got.Node != texts[i] || got.Offset != want {
				t.Errorf("a word from 4 in text %d is %+v, want %d", i, got, want)
			}
		}
	}
}

func TestAStepReadsOfALongTextWhatItGoesOver(t *testing.T) {
	filler := strings.Repeat("words and more ", 40)
	for name, s := range map[string]string{
		"prose":       filler,
		"no spaces":   strings.Repeat("x", 700),
		"white space": "a" + strings.Repeat(" \n", 300) + "b",
		"flags":       "a" + strings.Repeat("🇩🇰", 90) + "b",
		"odd flags":   "🇸" + strings.Repeat("🇩🇰", 90) + "b" + filler,
		"marks":       "e" + strings.Repeat("\u0301", 300) + "f",
		"cjk":         strings.Repeat("漢字かな", 200),
		"hangul":      strings.Repeat("한국어", 40),
		"family":      strings.Repeat("👨\u200d👩\u200d👧 ", 60),
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, `<pre>`+s+`</pre>`, nil, Viewport{Width: 700, DPR: 1})
			node := d.textNodes()[0]
			rs := []rune(d.page.Tree().Text(node))
			units := []int{0}
			for _, r := range rs {
				units = append(units, units[len(units)-1]+utf16.RuneLen(r))
			}
			for how, step := range wholeSteps {
				for r := range units {
					// The steps come from either side of the last.
					at := (r * 7919) % len(units)
					got := d.stepped(onerender.TextPosition{Node: node, Offset: units[at]}, step)
					if want := units[step(rs, at)]; got.Offset != want {
						t.Fatalf("%s from %d is %d, want %d", how, units[at], got.Offset, want)
					}
				}
			}
			if got := d.endOf(node).Offset; got != units[len(rs)] {
				t.Errorf("the text ends at %d, want %d", got, units[len(rs)])
			}
		})
	}
}
