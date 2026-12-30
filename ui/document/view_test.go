package document

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The view the tests show documents in: its size and its text's.
const (
	viewW  = 600
	viewH  = 400
	textPx = 14
)

func testFace(t *testing.T) *render.Typeface {
	t.Helper()
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// sections is a document of n sections, each a heading, a paragraph
// long enough to wrap and a list of two points, as a long README is.
func sections(n int) []Block {
	var bs []Block
	for i := range n {
		bs = append(bs,
			Heading{Level: 2, Text: text("Section " + strconv.Itoa(i+1))},
			Paragraph{Text: Inline{
				{Text: "A paragraph of running text in section " + strconv.Itoa(i+1) + ", long enough to wrap over the width the view gives it, with "},
				{Text: "some emphasis", Style: Emphasis},
				{Text: " and "},
				{Text: "some strength", Style: Strong},
				{Text: "."},
			}},
			List{Tight: true, Items: []Item{{Blocks: []Block{para("the first point")}}, {Blocks: []Block{para("the second point")}}}},
		)
	}
	return bs
}

// shown is a document shown in a view of viewW by viewH.
type shown struct {
	t *testing.T
	v *View
	p *page
}

func show(t *testing.T, blocks []Block) *shown {
	t.Helper()
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	v.SetDocument(Build(blocks))
	s := &shown{t: t, v: v, p: v.page}
	s.frame()
	return s
}

// frame lays the view out as a frame does.
func (s *shown) frame() {
	s.v.Widget().Arrange(render.Rect{W: viewW, H: viewH})
}

// settle lays the view out until a frame changes nothing more.
func (s *shown) settle() {
	s.t.Helper()
	for range 8 {
		before, off := s.v.Laid(), s.offset()
		s.frame()
		if s.v.Laid() == before && s.offset() == off && s.p.pending < 0 {
			return
		}
	}
	s.t.Fatal("the view still lays out after 8 frames")
}

func (s *shown) offset() int { return s.v.Scroll().AxisRange(widget.Column).Offset }

func (s *shown) scrollTo(y int) {
	x, _ := s.v.Scroll().Offset()
	s.v.Scroll().SetOffset(x, y)
}

// view is the height the view shows.
func (s *shown) view() int { return s.v.Scroll().AxisRange(widget.Column).Page }

// laidOut reports whether row i holds a layout.
func (s *shown) laidOut(i int) bool { return s.p.layouts[i] != nil }

// requireViewLaidOut fails unless every row the view shows is laid out.
func (s *shown) requireViewLaidOut(when string) {
	s.t.Helper()
	off := s.offset()
	for i := s.p.heights.at(off); i < s.p.heights.len() && s.p.heights.top(i) < off+s.view(); i++ {
		if !s.laidOut(i) {
			s.t.Errorf("%s: row %d shows at %d in the view from %d, not laid out", when, i, s.p.heights.top(i), off)
		}
	}
}

// Showing a document lays out the rows the view and its overscan reach
// and no others: as many for a document ten times as long, a small part
// of either.
func TestShowingADocumentLaysOutWhatTheViewReaches(t *testing.T) {
	short, long := show(t, sections(34)), show(t, sections(340))
	short.settle()
	long.settle()
	short.requireViewLaidOut("the short document")
	long.requireViewLaidOut("the long document")
	if a, b := short.v.Laid(), long.v.Laid(); a != b || b == 0 || b > long.p.heights.len()/10 {
		t.Errorf("showing %d rows lays out %d and %d rows lays out %d, want as many, at most a tenth of the long one's", short.p.heights.len(), a, long.p.heights.len(), b)
	}
	if long.v.Held() != long.v.Laid() {
		t.Errorf("%d rows hold a layout of the %d laid out", long.v.Held(), long.v.Laid())
	}
}

// Scrolling a view down lays out only the rows that came within reach:
// each one laid out since stands past what the view reached before.
func TestScrollingAViewLaysOutWhatCameIntoReach(t *testing.T) {
	s := show(t, sections(340))
	s.settle()
	before := make([]bool, len(s.p.layouts))
	for i := range before {
		before[i] = s.laidOut(i)
	}
	oldReach := s.offset() + s.view() + overscan(s.view())
	laid := s.v.Laid()
	if !s.v.PageDown() {
		t.Fatal("Page Down does not move the view")
	}
	s.settle()
	s.requireViewLaidOut("a page down")
	newReach := s.offset() + s.view() + overscan(s.view())
	fresh := 0
	for i := range before {
		if before[i] || !s.laidOut(i) {
			continue
		}
		fresh++
		if top, bottom := s.p.heights.top(i), s.p.heights.top(i)+s.p.heights.height(i); bottom <= oldReach || top >= newReach {
			t.Errorf("row %d at %d to %d was laid out, outside the reach from %d to %d that came into view", i, top, bottom, oldReach, newReach)
		}
	}
	if fresh == 0 || s.v.Laid()-laid != fresh {
		t.Errorf("a page down laid out %d rows, %d of them new, want some, all new", s.v.Laid()-laid, fresh)
	}
}

// The extent takes the height the rows a scroll laid out turned out to
// have by the frames the scroll owes, with nothing repainting after it,
// and the page is then arranged no more.
func TestTheExtentTakesTheLaidOutHeightOnceAScrollRests(t *testing.T) {
	var bs []Block
	for range 60 {
		bs = append(bs, para(strings.Repeat("WWW ", 80)))
	}
	s := show(t, bs)
	s.settle()
	for range 4 {
		if !s.v.PageDown() {
			t.Fatal("Page Down does not move the view")
		}
		s.frame()
	}
	laid := s.v.Laid()
	s.scrollTo(s.offset() + 1)
	s.frame()
	if s.v.Laid() != laid {
		t.Fatal("the last step laid out a row, which arranges the page again by itself")
	}
	if s.p.measured == s.p.heights.total() {
		t.Fatal("the scroll laid out rows at their estimates alone, or changed the extent under itself")
	}
	for range 3 {
		s.frame()
	}
	if s.p.measured != s.p.heights.total() {
		t.Errorf("the extent is %d after the scroll rests, want the laid-out %d", s.p.measured, s.p.heights.total())
	}
	arranged := widget.ArrangeCount(s.p)
	s.frame()
	if n := widget.ArrangeCount(s.p) - arranged; n != 0 {
		t.Errorf("a view at rest arranged %d widgets", n)
	}
}

// End shows the document's last row with the view's offset at the
// extent's end, laid out from the bottom up, and the frame after it
// lands corrects nothing.
func TestEndLandsOnTheLastRow(t *testing.T) {
	s := show(t, append(sections(340), Note{Text: "only the head shows"}))
	s.settle()
	if !s.v.End() {
		t.Fatal("End does not move the view")
	}
	s.frame()
	s.frame()
	last := s.p.heights.len() - 1
	r := s.v.Scroll().AxisRange(widget.Column)
	if !s.laidOut(last) || r.Offset != r.Total-r.Page || r.Total != s.p.heights.total() {
		t.Fatalf("End shows from %d of %d (page %d), the rows total %d and the note laid out %v", r.Offset, r.Total, r.Page, s.p.heights.total(), s.laidOut(last))
	}
	s.requireViewLaidOut("at the end")
	laid, off := s.v.Laid(), s.offset()
	s.frame()
	if s.v.Laid() != laid || s.offset() != off {
		t.Errorf("the frame after End landed laid out %d rows and moved from %d to %d", s.v.Laid()-laid, off, s.offset())
	}
	if s.v.End() {
		t.Error("End at the end moves the view")
	}
}

// A jump into rows that were estimates corrects the heights above what
// it shows, and what it shows stays where the jump put it, to the
// pixel: the row at the view's top, as far into it, on the frame that
// corrects and on the next.
func TestACorrectionAboveTheViewMovesNothingRead(t *testing.T) {
	var wide []Block
	for range 400 {
		wide = append(wide, para(strings.Repeat("WWWWWWW ", 40)))
	}
	s := show(t, wide)
	s.settle()
	target := s.p.heights.total() / 2
	anchor := s.p.heights.at(target)
	within := target - s.p.heights.top(anchor)
	estimatedTop := s.p.heights.top(anchor)
	s.scrollTo(target)
	for frame := range 3 {
		s.frame()
		if got := s.p.origin + s.p.heights.top(anchor) - s.v.Scroll().Bounds().Y; got != -within {
			t.Errorf("frame %d: the row the jump landed on stands at %d in the view, want %d", frame, got, -within)
		}
		if l := s.p.layouts[anchor]; l == nil || l.parts[0].w.(interface{ Bounds() render.Rect }).Bounds().Y != s.p.rowRect(s.v.Scroll().Bounds(), anchor).Y {
			t.Errorf("frame %d: the row the jump landed on is not placed at its slot", frame)
		}
	}
	if s.p.heights.top(anchor) == estimatedTop {
		t.Fatal("no row above the view was corrected, so nothing was tested")
	}
}

// A new width lays out again only the rows near the view, and the row
// at the view's top stays the first one shown.
func TestANewWidthLaysOutAgainNearTheView(t *testing.T) {
	s := show(t, sections(340))
	s.settle()
	s.scrollTo(s.p.heights.total() / 3)
	s.settle()
	first := s.p.heights.at(s.offset())
	laid, width := s.v.Laid(), s.p.width
	s.v.Widget().Arrange(render.Rect{W: viewW / 2, H: viewH})
	for range 4 {
		s.v.Widget().Arrange(render.Rect{W: viewW / 2, H: viewH})
	}
	if got := s.p.heights.at(s.offset()); got != first {
		t.Errorf("at half the width the view shows row %d first, want %d", got, first)
	}
	if again := s.v.Laid() - laid; again == 0 || again > 2*laid {
		t.Errorf("half the width laid out %d rows again, want those near the view, as the %d laid out before", again, laid)
	}
	if s.p.width >= width || s.p.width > viewW/2 {
		t.Errorf("the layouts hold for %d px after %d, want at most %d", s.p.width, width, viewW/2)
	}
}

// Scrolling through a long document keeps a bounded number of layouts:
// those far from the view let theirs go.
func TestScrollingThroughHoldsBoundedLayouts(t *testing.T) {
	s := show(t, sections(340))
	s.settle()
	for step := 0; s.v.PageDown(); step++ {
		s.settle()
		if held := s.v.Held(); held > heldBudget+(s.p.shownTo-s.p.shownFrom) {
			t.Fatalf("step %d: %d rows hold a layout, past the budget of %d", step, held, heldBudget)
		}
	}
	if s.v.Laid() <= heldBudget {
		t.Fatalf("scrolling through laid out %d rows, fewer than the budget lets go of", s.v.Laid())
	}
}

// An empty document shows nothing and scrolls nowhere.
func TestAnEmptyDocumentScrollsNowhere(t *testing.T) {
	for _, blocks := range [][]Block{nil, {}} {
		s := show(t, blocks)
		s.v.Scroll().ScrollBy(0, 5)
		s.settle()
		if s.v.Laid() != 0 || s.offset() != 0 || s.v.Scroll().AxisRange(widget.Column).Total > viewH || s.v.PageDown() || s.v.End() {
			t.Errorf("an empty document lays out %d rows and scrolls to %d", s.v.Laid(), s.offset())
		}
	}
	s := show(t, sections(3))
	s.v.SetDocument(nil)
	s.settle()
	if s.v.Laid() != 0 || len(s.p.AppendAccessibleChildren(nil)) != 0 {
		t.Errorf("a view whose document went lays out %d rows", s.v.Laid())
	}
}

// A block taller than the view scrolls within itself: one code block of
// many lines lays out once, and the view moves through it.
func TestABlockTallerThanTheViewScrollsWithinIt(t *testing.T) {
	s := show(t, []Block{Code{Text: strings.Repeat("line\n", 500)}})
	s.settle()
	for range 5 {
		if !s.v.PageDown() {
			t.Fatal("Page Down does not move through the block")
		}
		s.settle()
	}
	if s.v.Laid() != 1 || s.offset() == 0 || s.p.heights.at(s.offset()) != 0 {
		t.Errorf("five pages into a 500-line block, %d rows were laid out and the view stands at %d", s.v.Laid(), s.offset())
	}
}

// One paragraph of a megabyte, no block boundaries in it, still lays
// out only what the view reaches: it is laid out in stretches.
func TestOneLongParagraphLaysOutAStretchAtATime(t *testing.T) {
	s := show(t, []Block{para(strings.Repeat("word ", 200_000))})
	s.settle()
	s.requireViewLaidOut("the paragraph's head")
	if laid, rows := s.v.Laid(), s.p.heights.len(); laid == 0 || laid > 4 || rows < 400 {
		t.Errorf("a megabyte paragraph laid out %d of %d stretches", laid, rows)
	}
}

// A link reports its destination to OnLinkClick; without one links do
// nothing.
func TestALinkReportsItsDestination(t *testing.T) {
	s := show(t, []Block{Paragraph{Text: Inline{{Text: "see "}, {Text: "here", Target: Link{Destination: "https://x.org"}}}}})
	s.settle()
	label := s.p.layouts[0].parts[0].w.(*widget.RichLabel)
	label.OnLinkClick("https://x.org")
	var got string
	s.v.OnLinkClick(func(d string) { got = d })
	label.OnLinkClick("https://x.org")
	if got != "https://x.org" {
		t.Errorf("clicking the link reports %q", got)
	}
}

// The document reads to assistive technology as headings, paragraphs
// and lists of items, nested as they nest; the markers read as nothing.
func TestTheDocumentReadsAsADocument(t *testing.T) {
	s := show(t, []Block{
		Heading{Level: 2, Text: text("Title")},
		para("Body"),
		List{Items: []Item{
			{Blocks: []Block{para("a"), List{Items: []Item{{Blocks: []Block{para("b")}}}}}},
			{Blocks: []Block{para("c")}},
		}},
	})
	s.settle()
	if widget.RoleOf(s.p) != widget.RoleDocument {
		t.Errorf("the page reads as %v", widget.RoleOf(s.p))
	}
	var walk func(w widget.Widget) string
	walk = func(w widget.Widget) string {
		st := widget.Describe(w)
		out := st.Role.String()
		if st.Level > 0 {
			out += strconv.Itoa(st.Level)
		}
		if st.Text != "" {
			out += ":" + st.Text
		}
		if p, ok := w.(widget.AccessibleParent); ok {
			var kids []string
			for _, k := range p.AppendAccessibleChildren(nil) {
				kids = append(kids, walk(k))
			}
			out += "[" + strings.Join(kids, " ") + "]"
		}
		return out
	}
	want := "document[heading2:Title paragraph:Body list[list-item[paragraph:a list[list-item[paragraph:b]]] list-item[paragraph:c]]]"
	if got := walk(s.p); got != want {
		t.Errorf("the document reads as\n%s\nwant\n%s", got, want)
	}
	first := s.p.AppendAccessibleChildren(nil)[2]
	if again := s.p.AppendAccessibleChildren(nil)[2]; again != first || first.(*a11yGroup).Bounds().Empty() {
		t.Error("the list is a new object on each read, or has no bounds")
	}
}

// picture is a w x h picture shading left to right.
func picture(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(255 * x / max(w-1, 1)), G: 96, B: uint8(255 * y / max(h-1, 1)), A: 255})
		}
	}
	return img
}

// A picture lays out at the page's width with its aspect ratio, its
// description its alt text, as one row the view lays out near itself
// however far down the document it stands; one without pixels is its
// description alone, laid out as text.
func TestAPictureLaysOutAtThePagesWidth(t *testing.T) {
	var blocks []Block
	for range 40 {
		blocks = append(blocks, para(strings.Repeat("word ", 20)))
	}
	blocks = append(blocks, Picture{Destination: "wide.png", Text: text("a wide picture"), Image: picture(200, 100), Size: image.Pt(200, 100)})
	s := show(t, blocks)
	s.settle()
	last := s.p.heights.len() - 1
	if s.laidOut(last) {
		t.Fatalf("a picture far below the view was laid out with the rows near it")
	}
	if off := s.p.heights.top(last) - s.offset(); off >= s.view() {
		s.scrollTo(s.p.heights.total() - s.p.heights.height(last))
		s.settle()
	}
	at := s.p.layouts[last].parts[0].at
	im, ok := s.p.layouts[last].parts[0].w.(*widget.Image)
	if !ok {
		t.Fatalf("the picture lays out as %T", s.p.layouts[last].parts[0].w)
	}
	if b := im.Bounds(); b.W != at.W || b.H != at.W/2 || at.W < viewW/2 {
		t.Errorf("a 200x100 picture lays out at %v in a %d px row, want the page's width and half of it", b, at.W)
	}
	if st := widget.Describe(im); st.Role != widget.RoleImage || st.Name != "a wide picture" {
		t.Errorf("the picture reads as %#v, want an image named by its description", st)
	}
	if height, want := s.p.heights.height(last)-s.p.before(s.p.doc.rows[last]), at.H; height != want {
		t.Errorf("the picture's row is %d tall, want its layout's %d", height, want)
	}

	bare := show(t, []Block{Picture{Text: text("a picture its file lost"), Size: image.Pt(200, 100)}})
	bare.settle()
	if bare.v.Laid() != 1 || len(bare.p.layouts[0].parts) != 1 {
		t.Fatalf("a picture without pixels lays out as %#v", bare.p.layouts[0])
	}
	label, ok := bare.p.layouts[0].parts[0].w.(*widget.RichLabel)
	if !ok || label.Text() != "a picture its file lost" {
		t.Errorf("a picture without pixels shows %#v, want its description", bare.p.layouts[0].parts[0].w)
	}
}

// A sample sets in the face and size it names, one row each, and a
// specimen far taller than the view lays out only the rows near it.
func TestASampleSetsInItsOwnFaceAndSize(t *testing.T) {
	bold, err := render.LoadFont(gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	s := show(t, []Block{
		Sample{Face: bold, Px: 24, Text: text("Wide")},
		Sample{Face: testFace(t), Px: 24, Text: text("Wide")},
		Sample{Face: bold, Px: 12, Text: text("Wide")},
	})
	s.settle()
	w := func(i int) int {
		return s.p.layouts[i].parts[0].w.Measure(widget.Row, widget.Unknown).Nat
	}
	if w(0) <= w(1) {
		t.Errorf("a sample in the bold face is %d wide against the regular face's %d, want it wider", w(0), w(1))
	}
	if h := func(i int) int { return s.p.heights.height(i) }; h(0) <= h(2) {
		t.Errorf("a sample at 24 px is %d tall against 12 px's %d, want it taller", h(0), h(2))
	}

	var specimen []Block
	for i := range 200 {
		specimen = append(specimen, Sample{Face: bold, Px: float64(8 + i%40), Text: text("sample line " + strconv.Itoa(i))})
	}
	long := show(t, specimen)
	long.settle()
	if laid, rows := long.v.Laid(), long.p.heights.len(); laid == 0 || laid > rows/4 {
		t.Errorf("a specimen of %d lines lays out %d, want those near the view", rows, laid)
	}
	long.requireViewLaidOut("a long specimen")
}

// Each kind of text styles its label with the page's classes for it,
// and none of another kind's.
func TestEachKindOfTextStylesItsLabel(t *testing.T) {
	s := show(t, []Block{
		Heading{Level: 2, Text: text("Title")},
		para("Body"),
		Note{Text: "aside"},
		List{Ordered: true, Start: 1, Items: []Item{{Blocks: []Block{para("item")}}}},
		Quote{Blocks: []Block{para("quoted")}},
		Table{Align: []Align{AlignStart}, Header: []Inline{text("head")}, Rows: [][]Inline{{text("cell")}}},
		Picture{Text: text("lost"), Size: image.Pt(4, 4)},
		Sample{Face: testFace(t), Px: 20, Text: text("dim"), Dim: true},
		Sample{Face: testFace(t), Px: 20, Text: text("plain")},
	})
	s.settle()
	label := func(i, k int) *widget.RichLabel {
		t.Helper()
		lab, ok := s.p.layouts[i].parts[k].w.(*widget.RichLabel)
		if !ok {
			t.Fatalf("row %d's part %d is %T, not a label", i, k, s.p.layouts[i].parts[k].w)
		}
		return lab
	}
	cases := []struct {
		name      string
		lab       *widget.RichLabel
		has, lack []string
	}{
		{"heading", label(0, 0), []string{"doc-heading", "doc-h2"}, []string{"doc-paragraph", "doc-h1"}},
		{"paragraph", label(1, 0), []string{"doc-paragraph"}, []string{"doc-heading", "doc-quote", css.DimLabel}},
		{"note", label(2, 0), []string{css.Caption, css.DimLabel}, []string{"doc-paragraph"}},
		{"number", label(3, 1), []string{"doc-marker"}, []string{"doc-paragraph"}},
		{"quote", label(4, 0), []string{"doc-paragraph", "doc-quote", css.DimLabel}, nil},
		{"header cell", label(5, 0), []string{"doc-cell", "doc-header"}, []string{"doc-paragraph"}},
		{"body cell", label(6, 0), []string{"doc-cell"}, []string{"doc-header"}},
		{"lost picture", label(7, 0), []string{"doc-paragraph"}, nil},
		{"dim sample", label(8, 0), []string{"doc-sample", css.DimLabel}, nil},
		{"sample", label(9, 0), []string{"doc-sample"}, []string{css.DimLabel}},
	}
	for _, c := range cases {
		for _, cl := range c.has {
			if !c.lab.HasClass(cl) {
				t.Errorf("the %s's label lacks %q: %v", c.name, cl, c.lab.Classes())
			}
		}
		for _, cl := range c.lack {
			if c.lab.HasClass(cl) {
				t.Errorf("the %s's label has %q: %v", c.name, cl, c.lab.Classes())
			}
		}
	}
	if heading, body := label(0, 0).Measure(widget.Column, viewW).Nat, label(1, 0).Measure(widget.Column, viewW).Nat; heading <= body {
		t.Errorf("a level 2 heading stands %d tall against a paragraph's %d, want it taller", heading, body)
	}
}

// A font may have no bullet or box, so all that a list shows of its items but
// their numbers is drawn, and a press on the box of a task is one on the text.
func TestTheMarksOfAListAreDrawn(t *testing.T) {
	nested := func(l ...Block) Block { return List{Tight: true, Items: []Item{{Blocks: l}}} }
	s := show(t, []Block{
		nested(para("a"), nested(para("b"), nested(para("c")))),
		List{Items: []Item{{Task: TaskOpen, Blocks: []Block{para("d")}}, {Task: TaskDone, Blocks: []Block{para("e")}}}},
	})
	var symbols []widget.SymbolKind
	var done []bool
	for i, l := range s.p.layouts {
		for _, part := range l.parts {
			switch w := part.w.(type) {
			case *widget.Symbol:
				symbols = append(symbols, w.Kind())
			case *taskMark:
				done = append(done, w.box.Checked())
				b := w.Bounds()
				if hit := s.p.HitTest(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}); hit != widget.Widget(s.p) {
					t.Errorf("a press on the box of row %d goes to %T", i, hit)
				}
			}
		}
	}
	if want := []widget.SymbolKind{widget.SymbolBullet, widget.SymbolBulletRing, widget.SymbolBulletSquare}; !slices.Equal(symbols, want) {
		t.Errorf("the bullets are %v, want %v", symbols, want)
	}
	if !slices.Equal(done, []bool{false, true}) {
		t.Errorf("the tasks are done %v, want the second", done)
	}
}
