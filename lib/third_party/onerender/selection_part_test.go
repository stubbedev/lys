package onerender

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
)

// textPages are pages whose text is not shown as it is written, or not in the
// order it is written in.
var textPages = map[string]string{
	"transformed":               strings.Repeat(`<p style="text-transform:uppercase">straße und   maß<br>ﬁn</p>`, 6),
	"two directions":            strings.Repeat(`<p style="width:120px">one two שלום עולם three four مرحبا five six seven</p>`, 6),
	"right to left":             strings.Repeat(`<p dir="rtl" style="width:150px">שלום one two עולם three مرحبا four five שלום</p>`, 6),
	"three lines that run down": `<div style="writing-mode:vertical-rl;width:max-content;height:200px;line-height:14px">go<br>that<br><b style="position:relative;top:250px">words</b></div>`,
	"hyphens":                   strings.Repeat(`<p style="width:60px">extra&shy;ordi&shy;nari&shy;ly unbe&shy;liev&shy;able</p>`, 6),
	"preserved":                 `<pre>` + strings.Repeat("a\tline  of text\n\n", 30) + `</pre>`,
	"emoji":                     strings.Repeat(`<p>a 👨‍👩‍👧 family 🇩🇰🇸🇪 e&#769;e</p>`, 6),
	"not selectable":            strings.Repeat(`<p>some<i style="user-select:none">none</i><b hidden>gone</b><u style="visibility:hidden">hid</u></p>`, 6),
	"first letters":             `<style>p::first-letter{font-size:40px;float:left}</style>` + partLines,
}

func eachTextPage(t *testing.T, check func(t *testing.T, p *Page)) {
	pages := maps.Clone(partPages)
	maps.Copy(pages, textPages)
	for name, html := range pages {
		t.Run(name, func(t *testing.T) {
			p, doc := resizePage(t, `<style>*{margin:0}</style>`+html, Options{Whole: true, Scrollbars: ScrollbarsHidden})
			if n := doc.ElementByID("scrolled"); n.Valid() {
				p.ScrollTo(p.NodeOf(n), 0, 300)
			}
			check(t, p)
		})
	}
}

// positions are places in the text of a page: many in the first node, and some
// in every fifth.
func positions(p *Page) []TextPosition {
	items, _ := p.selectableItems()
	var at []TextPosition
	for i, it := range items {
		n := utf16Len(p.tree.Text(it.id))
		if it.br || i%5 != 0 {
			continue
		}
		steps := 2
		if i == 0 {
			steps = 20
		}
		for k := range steps + 1 {
			at = append(at, TextPosition{it.id, n * k / steps})
		}
	}
	return at
}

// allRects are the rectangles of a selection by a look at every fragment of its
// text and every character of that.
func allRects(p *Page, from, to TextPosition) []Rect {
	items, order := p.selectableItems()
	start, end, si, ei, ok := p.inOrder(order, from, to)
	if !ok || start == end {
		return nil
	}
	var out []Rect
	for _, it := range items[si : ei+1] {
		if it.br {
			continue
		}
		lo, hi := 0, math.MaxInt
		if it.id == start.Node {
			lo = start.Offset
		}
		if it.id == end.Node {
			hi = end.Offset
		}
		for _, fr := range p.fragIndex()[it.id] {
			b0, b1, _, _ := p.fragSegment(fr.f, lo, hi, p.segMemo())
			r, x := p.shifted(fr), 0.0
			var spans [][2]float64
			for _, run := range fr.f.Runs {
				for i, adv := range run.Advances {
					if c := run.Clusters[i]; c >= b0 && c < b1 {
						if n := len(spans); n > 0 && math.Abs(spans[n-1][1]-x) < 1e-6 {
							spans[n-1][1] = x + adv
						} else {
							spans = append(spans, [2]float64{x, x + adv})
						}
					}
					x += adv
				}
			}
			for _, s := range spans {
				out = append(out, Rect{r.X + s[0], r.Y, s[1] - s[0], r.H})
			}
		}
	}
	return out
}

func TestTheRectanglesOfARangeAreThoseOfEveryFragmentInIt(t *testing.T) {
	covered := 0
	eachTextPage(t, func(t *testing.T, p *Page) {
		at := positions(p)
		for i, from := range at {
			for _, to := range at[i:min(i+7, len(at))] {
				want := allRects(p, from, to)
				covered += len(want)
				if got := slices.Collect(p.RangeRects(from, to)); !slices.Equal(got, want) {
					t.Fatalf("from %+v to %+v there are %v, want %v", from, to, got, want)
				}
				if got := slices.Collect(p.RangeRects(to, from)); !slices.Equal(got, want) {
					t.Fatalf("from %+v back to %+v there are %v, want %v", to, from, got, want)
				}
			}
		}
	})
	if covered == 0 {
		t.Error("no range covers anything")
	}
}

// nearestOfAll is nearestTextPosition by a look at every line.
func nearestOfAll(p *Page, x, y float64) (TextPosition, bool) {
	ls := p.lines()
	defer func(across bool) { ls.across = across }(ls.across)
	ls.across = true
	return p.nearestTextPosition(x, y)
}

func TestTheTextNearestAPointIsThatOfAllTheLines(t *testing.T) {
	found := map[TextPosition]bool{}
	eachTextPage(t, func(t *testing.T, p *Page) {
		for y := -20.0; y < p.root.H+90; y += 13 {
			for _, x := range []float64{-5, 8, 47, 180, 790} {
				got, ok := p.nearestTextPosition(x, y)
				found[got] = true
				if want, some := nearestOfAll(p, x, y); got != want || ok != some {
					t.Fatalf("at %v, %v there is %+v %v, want %+v %v", x, y, got, ok, want, some)
				}
				if x < 0 || y < 0 {
					continue
				}
				caret, ok := p.CaretFromPoint(x, y)
				partial := p.facts.partial
				p.facts.partial = false
				if want, some := p.CaretFromPoint(x, y); caret != want || ok != some {
					t.Fatalf("at %v, %v the caret is %+v %v, want %+v %v", x, y, caret, ok, want, some)
				}
				p.facts.partial = partial
			}
		}
	})
	if len(found) < 100 {
		t.Errorf("only %d places in the text were found", len(found))
	}
}

// What a step of a selection takes does not follow from how much is selected,
// nor from how long the page is.
func TestAStepOfASelectionLooksOnlyAtTheTextItPasses(t *testing.T) {
	for name, html := range growingPages {
		cost := func(times int) [4]int {
			p := html.of(t, times)
			p.SelectAll()
			_, end, _ := p.Selection()
			var took [4]int
			count := func(i int, do func()) {
				do()
				p.selected, p.hit.walked = 0, 0
				do()
				took[i] = p.selected + p.hit.walked
			}
			count(0, func() {
				for range p.RangeRects(end, TextPosition{end.Node, end.Offset - 2}) {
				}
			})
			start := TextPosition{Node: p.selectable.items[0].id}
			count(3, func() {
				for range p.RangeRects(start, TextPosition{start.Node, 2}) {
				}
			})
			count(1, func() { p.nearestTextPosition(10, 340) })
			count(2, func() { p.CaretFromPoint(10, 340) })
			return took
		}
		if short, long := cost(100), cost(3000); long != short || slices.Contains(short[:], 0) {
			t.Errorf("%s: steps look at %v pieces of a long page, %v of a short one", name, long, short)
		}
	}
}

func TestTheLinesAreFoundAnewWhereAScrollMovesThem(t *testing.T) {
	p, doc := resizePage(t, `<style>*{margin:0}</style><div id="box" style="height:90px;overflow:scroll">`+partLines+partLines+`</div>`, Options{Whole: true, Scrollbars: ScrollbarsHidden})
	before, _ := p.nearestTextPosition(5, 40)
	if !p.ScrollTo(p.NodeOf(doc.ElementByID("box")), 0, 60) {
		t.Fatal("the box does not scroll")
	}
	if after, _ := p.nearestTextPosition(5, 40); after.Node <= before.Node {
		t.Errorf("a scrolled box shows %+v where %+v was", after, before)
	}
}
