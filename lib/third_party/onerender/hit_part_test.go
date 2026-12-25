package onerender

import (
	"slices"
	"testing"
)

// overAt is what is found at a point.
type overAt struct {
	under NodeID
	text  bool
	all   []NodeID
}

func foundAt(p *Page, x, y float64) overAt {
	el, text := p.Under(x, y)
	return overAt{el, text, p.ElementsFromPoint(x, y)}
}

func TestWhatLiesFromAPointIsNotLookedAtAndChangesNothingFoundThere(t *testing.T) {
	for name, html := range partPages {
		t.Run(name, func(t *testing.T) {
			p, doc := resizePage(t, `<style>*{margin:0}</style>`+html, Options{Whole: true, Scrollbars: ScrollbarsHidden})
			if n := doc.ElementByID("scrolled"); n.Valid() {
				p.ScrollTo(p.NodeOf(n), 0, 300)
			}
			partial := p.spans(p.factsOf())
			for y := 0.5; y < p.root.H+400; y += 11 {
				for _, x := range []float64{1, 14, 45, 190, 420, 780} {
					p.facts.partial, p.hit.walk = partial, nil
					got := foundAt(p, x, y)
					p.facts.partial, p.hit.walk = false, nil
					if want := foundAt(p, x, y); got.under != want.under || got.text != want.text || !slices.Equal(got.all, want.all) {
						t.Fatalf("at %v, %v there is %+v, want %+v", x, y, got, want)
					}
				}
			}
		})
	}
}

func TestAHitTestCostsAsMuchInALongPageAsInAShortOne(t *testing.T) {
	for name, html := range growingPages {
		cost := func(times int) int {
			p := html.of(t, times)
			p.Under(10, 300)
			before, spanned := p.hit.walked, p.walked
			if el, _ := p.Under(10, 600); el == NoNode {
				t.Errorf("%s: nothing is found", name)
			}
			return p.hit.walked - before + p.walked - spanned
		}
		if short, long := cost(100), cost(3000); long != short || short == 0 {
			t.Errorf("%s: a hit test goes over %d fragments of a long page, %d of a short one", name, long, short)
		}
	}
}

// A box in every hit test leaves out all beside it that the point is not in.
func TestAHitTestWithAMovedBoxHoldsNothingElseThePointIsNotIn(t *testing.T) {
	held := func(times int) int {
		p := growingPage{``, grownParagraph, `<div style="transform:translateY(9px)">moved</div>` + grownParagraph}.of(t, times)
		p.Under(10, 300)
		return len(p.hit.walk.list.items)
	}
	if short, long := held(100), held(1000); long != short || short == 0 {
		t.Errorf("a hit test holds %d boxes of a long page, %d of a short one", long, short)
	}
}

func TestTheQuestionsAboutOnePointShareAHitTest(t *testing.T) {
	const html = `<style>*{margin:0}a{display:block;height:30px}a:hover{color:red}@media(max-width:500px){#a{height:60px}}</style>` +
		`<div id="box" style="height:90px;overflow:scroll"><a id="a" href="x">first</a><a id="b" href="y">second</a><a id="c" href="z">third</a><p style="height:900px"></p></div>`
	p, doc := resizePage(t, html, Options{Whole: true, Scrollbars: ScrollbarsHidden})
	node := func(id string) NodeID { return p.NodeOf(doc.ElementByID(id)) }
	expect := func(y float64, want string, searched bool) {
		t.Helper()
		before := p.HitTestCount()
		el, _ := p.Under(5, y)
		if el != node(want) {
			t.Errorf("at %v there is %v, want %q", y, el, want)
		}
		if (p.HitTestCount() != before) != searched {
			t.Errorf("the page is searched at %v %d times, want it searched %v", y, p.HitTestCount()-before, searched)
		}
	}
	expect(10, "a", true)
	p.CursorAt(5, 10)
	p.ElementsFromPoint(5, 10)
	p.Pointer(PointerInput{Action: PointerMove, X: 5, Y: 10})
	expect(10, "a", false)
	expect(40, "b", true)
	expect(10, "a", true)
	if !p.ScrollTo(node("box"), 0, 30) {
		t.Fatal("the box does not scroll")
	}
	expect(10, "b", true)
	p.ScrollTo(node("box"), 0, 0)
	expect(70, "c", true)
	expect(40, "b", true)
	p.Resize(400, 600, 1)
	expect(40, "a", true)
}

func TestAPointIsOnTextOnlyWhereALineOfItIs(t *testing.T) {
	p, doc := resizePage(t, `<style>*{margin:0}p{padding:30px;font-size:20px}</style><p>text</p><p id="none" style="visibility:hidden">text</p>`, Options{Whole: true})
	paragraph := p.Tree().Parent(p.NodeOf(doc.ElementByID("none")))
	first := p.Tree().FirstChild(paragraph)
	for _, c := range []struct {
		x, y float64
		el   NodeID
		text bool
	}{{35, 40, first, true}, {35, 10, first, false}, {400, 40, first, false}, {35, p.root.H - 40, paragraph, false}, {35, -5, NoNode, false}} {
		if el, text := p.Under(c.x, c.y); el != c.el || text != c.text {
			t.Errorf("at %v, %v there is %v, on text %v, want %v and %v", c.x, c.y, el, text, c.el, c.text)
		}
	}
}
