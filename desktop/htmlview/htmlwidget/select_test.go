package htmlwidget

import (
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	gap        = 50 * time.Millisecond
	apart      = time.Second
	wordX      = 102
	firstLine  = 10
	secondLine = 30
)

const wordsDoc = `<body style="margin:0"><p style="margin:0;padding-left:100px;font:16px/20px sans-serif">beta.gamma delta</p><p style="margin:0;padding-left:100px;font:16px/20px sans-serif">beta line</p><a href="https://example.com/y" style="display:block;font:16px/20px sans-serif">a link</a>`

type pointer struct {
	r  *widget.Router
	at widget.InputTime
}

func routed(root widget.Widget) *pointer {
	return &pointer{r: &widget.Router{Root: root}, at: widget.InputTime(time.Hour)}
}

func (p *pointer) click(at widget.Point, after time.Duration, mods widget.Mods) {
	p.at += widget.InputTime(after)
	p.r.Press(evdev.BTNLeft, at, mods, p.at)
	p.r.Release(evdev.BTNLeft, at, p.at)
}

func (p *pointer) clicks(at widget.Point, n int) {
	p.click(at, apart, 0)
	for range n - 1 {
		p.click(at, gap, 0)
	}
}

func selected(t *testing.T, v *View) string {
	t.Helper()
	text, _ := v.SelectedText()
	return text
}

func TestPressesSelectAsAnEntrysDo(t *testing.T) {
	for _, c := range []struct {
		name  string
		press func(p *pointer)
		want  string
	}{
		{"a single press places a caret", func(p *pointer) { p.clicks(widget.Point{X: wordX, Y: firstLine}, 1) }, ""},
		{"a double press selects the word, its punctuation a gap", func(p *pointer) { p.clicks(widget.Point{X: wordX, Y: firstLine}, 2) }, "beta"},
		{"two presses out of the double-click window select nothing", func(p *pointer) {
			p.click(widget.Point{X: wordX, Y: firstLine}, apart, 0)
			p.click(widget.Point{X: wordX, Y: firstLine}, apart, 0)
		}, ""},
		{"a triple press selects the paragraph", func(p *pointer) { p.clicks(widget.Point{X: wordX, Y: firstLine}, 3) }, "beta.gamma delta"},
		{"a shift press extends from the caret", func(p *pointer) {
			p.clicks(widget.Point{X: wordX, Y: firstLine}, 2)
			p.click(widget.Point{X: wordX, Y: secondLine}, apart, widget.ModShift)
		}, "beta.gamma delta"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := &host{}
			v := newView(t, h, 1)
			shown(t, v, wordsDoc, 400)
			c.press(routed(v))
			if got := selected(t, v); strings.TrimSpace(got) != c.want {
				t.Errorf("selected %q, want %q", got, c.want)
			}
			if len(h.links) != 0 {
				t.Errorf("presses on text opened %q", h.links)
			}
		})
	}
}

func TestARoutedClickOnALinkOpensItWithoutSelecting(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, wordsDoc, 400)
	p := routed(v)
	p.clicks(widget.Point{X: 10, Y: 50}, 1)
	if len(h.links) != 1 || h.links[0] != "https://example.com/y" {
		t.Fatalf("a click on the link opened %q", h.links)
	}
	if got := selected(t, v); got != "" {
		t.Errorf("a click on the link selected %q", got)
	}
	p.clicks(widget.Point{X: 10, Y: 50}, 2)
	if len(h.links) != 2 {
		t.Errorf("a double press on the link opened it %d times, want once more", len(h.links)-1)
	}
}

func TestTheCursorIsTheTextBeamOverTextAndTheHandOverALink(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, wordsDoc, 400)
	for _, c := range []struct {
		at   widget.Point
		want string
	}{{widget.Point{X: wordX, Y: firstLine}, "text"}, {widget.Point{X: 10, Y: 50}, "pointer"}} {
		v.HoverMove(c.at)
		if got := v.CursorName(); got != c.want {
			t.Errorf("at %v the cursor is %q, want %q", c.at, got, c.want)
		}
	}
}

func TestShiftedMotionKeysExtendTheSelectionAsATextAreasDo(t *testing.T) {
	for _, c := range []struct {
		name string
		keys []widget.KeyAction
		mods widget.Mods
		want string
	}{
		{"shift+right takes the next character", []widget.KeyAction{widget.KeyRight}, widget.ModShift, "beta."},
		{"shift+left gives one back", []widget.KeyAction{widget.KeyLeft}, widget.ModShift, "bet"},
		{"ctrl+shift+right takes to the end of the next word", []widget.KeyAction{widget.KeyRight}, widget.ModShift | widget.ModCtrl, "beta.gamma"},
		{"shift+end takes to the end of the line", []widget.KeyAction{widget.KeyEnd}, widget.ModShift, "beta.gamma delta"},
		{"shift+down takes to the line below", []widget.KeyAction{widget.KeyDown}, widget.ModShift, "beta.gamma delta\n\nbeta"},
		{"ctrl+shift+end takes to the document's end", []widget.KeyAction{widget.KeyEnd}, widget.ModShift | widget.ModCtrl, "beta.gamma delta\n\nbeta line\n\na link"},
		{"a motion key without shift leaves the selection", []widget.KeyAction{widget.KeyRight, widget.KeyEnd}, 0, "beta"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := newView(t, &host{}, 1)
			shown(t, v, wordsDoc, 400)
			p := routed(v)
			p.clicks(widget.Point{X: wordX, Y: firstLine}, 2)
			for _, k := range c.keys {
				p.r.KeyAction(k, c.mods)
			}
			if got := selected(t, v); strings.TrimSpace(got) != c.want {
				t.Errorf("selected %q, want %q", got, c.want)
			}
		})
	}
}

func TestSelectAllSelectsTheWholeDocument(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, wordsDoc, 400)
	p := routed(v)
	p.clicks(widget.Point{X: wordX, Y: firstLine}, 1)
	p.r.SelectAll()
	if got := selected(t, v); !strings.HasPrefix(got, "beta.gamma delta") || !strings.HasSuffix(strings.TrimSpace(got), "a link") {
		t.Errorf("select all selected %q", got)
	}
}

func TestTheSelectionPaintsInTheSharedSelectionStyle(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, wordsDoc, 400)
	row := func() color.RGBA {
		buf := make([]byte, render.Stride(400)*40)
		v.Paint(render.New(buf, render.Stride(400), 400, 40))
		return commonest(buf, 400, firstLine, wordX, 200)
	}
	paper := color.RGBA{R: look.Paper.R, G: look.Paper.G, B: look.Paper.B, A: 0xff}
	if got := row(); got != paper {
		t.Fatalf("unselected, the line reads %v, want the paper %v", got, paper)
	}
	routed(v).clicks(widget.Point{X: wordX, Y: firstLine}, 3)
	fill, _ := v.selection.Colors()
	if got, want := row(), over(fill, paper); !near(got, want) {
		t.Errorf("selected, the line reads %v, want the shared selection fill over the paper, %v", got, want)
	}
	t.Cleanup(func() { widget.LoadStylesheet("") })
	widget.LoadStylesheet(`.html-view selection { background-color: #00ff00; }`)
	if got, want := row(), (color.RGBA{G: 0xff, A: 0xff}); !near(got, want) {
		t.Errorf("styled, the selection reads %v, want the stylesheet's %v", got, want)
	}
}

func TestSelectedTextTakesTheInkTheSelectionStyleNames(t *testing.T) {
	red := color.RGBA{R: 0xff, A: 0xff}
	reds := func(v *View) int {
		buf := make([]byte, render.Stride(400)*40)
		v.Paint(render.New(buf, render.Stride(400), 400, 40))
		n := 0
		for y := range 20 {
			for x := wordX; x < 300; x++ {
				i := y*render.Stride(400) + x*4
				if (color.RGBA{R: buf[i+2], G: buf[i+1], B: buf[i], A: buf[i+3]}) == red {
					n++
				}
			}
		}
		return n
	}
	t.Cleanup(func() { widget.LoadStylesheet("") })
	for _, c := range []struct {
		name, sheet string
		selects     bool
		inked       bool
	}{
		{"selected, in the style's ink", `.html-view selection { color: #ff0000; }`, true, true},
		{"unselected, in its own colour", `.html-view selection { color: #ff0000; }`, false, false},
		{"selected without an ink, in its own colour", `.html-view selection { background-color: #00ff00; }`, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			widget.LoadStylesheet(c.sheet)
			v := newView(t, &host{}, 1)
			shown(t, v, wordsDoc, 400)
			if c.selects {
				routed(v).clicks(widget.Point{X: wordX, Y: firstLine}, 3)
			}
			if got := reds(v); (got > 0) != c.inked {
				t.Errorf("%d glyph pixels read the style's red ink", got)
			}
		})
	}
}

// commonest is the colour most of row y's pixels from x0 to x1 read,
// in a BGRA buffer w pixels wide: the ground under a line's glyphs.
func commonest(buf []byte, w, y, x0, x1 int) color.RGBA {
	counts := map[color.RGBA]int{}
	for x := x0; x < x1; x++ {
		i := y*render.Stride(w) + x*4
		counts[color.RGBA{R: buf[i+2], G: buf[i+1], B: buf[i], A: buf[i+3]}]++
	}
	return slices.MaxFunc(slices.Collect(maps.Keys(counts)), func(a, b color.RGBA) int {
		if counts[a] != counts[b] {
			return counts[a] - counts[b]
		}
		return int(a.R) + int(a.G) + int(a.B) - int(b.R) - int(b.G) - int(b.B)
	})
}

func over(fill render.Color, paper color.RGBA) color.RGBA {
	keep := 255 - uint32(fill.A())
	mix := func(f uint8, p uint8) uint8 { return uint8(uint32(f) + (uint32(p)*keep+127)/255) }
	return color.RGBA{R: mix(fill.R(), paper.R), G: mix(fill.G(), paper.G), B: mix(fill.B(), paper.B), A: 0xff}
}

func near(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return max(x, y)-min(x, y) <= 3 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && a.A == b.A
}

func TestADragAtTheEdgeOfItsScrollSelectsWhatScrollsIntoView(t *testing.T) {
	var doc strings.Builder
	doc.WriteString(`<body style="margin:0">`)
	for i := range 40 {
		fmt.Fprintf(&doc, `<p style="margin:0;font:16px/20px sans-serif">line %02d</p>`, i)
	}
	for _, c := range []struct {
		name     string
		at       int
		scrolled bool
	}{{"at the bottom edge", 95, true}, {"in the middle", 50, false}} {
		t.Run(c.name, func(t *testing.T) {
			v := newView(t, &host{}, 1)
			s := widget.NewScroll(v)
			s.VerticalOnly = true
			clock := anim.NewClock(time.Now)
			clock.SetMotion(anim.MotionNone)
			t.Cleanup(widget.Host(s, clock))
			v.Show(prepare(t, doc.String(), v.Viewport(300)))
			view := render.Rect{W: 300, H: 100}
			widget.SizeWithin(s, widget.Size{W: view.W, H: view.H})
			s.Arrange(view)
			r := &widget.Router{Root: s}
			r.Press(evdev.BTNLeft, widget.Point{X: 2, Y: 5}, 0, widget.NoInputTime)
			r.Move(widget.Point{X: 290, Y: c.at})
			s.Arrange(view)
			_, off := s.Offset()
			if c.scrolled != (off > 0) {
				t.Fatalf("the drag left the scroll at %d", off)
			}
			last := fmt.Sprintf("line %02d", (c.at+off)/20)
			got := selected(t, v)
			if !strings.HasSuffix(strings.TrimSpace(got), last) {
				t.Errorf("the drag selected %q, want through %q under the pointer", got, last)
			}
			r.Release(evdev.BTNLeft, widget.Point{X: 290, Y: c.at}, widget.NoInputTime)
		})
	}
}
