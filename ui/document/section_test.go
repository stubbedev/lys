package document

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// said is a section named name of the paragraphs given.
func said(name string, paragraphs ...string) *Section {
	var bs []Block
	for _, p := range paragraphs {
		bs = append(bs, para(p))
	}
	return NewSection(SectionSpec{Name: name, Kind: "said", Blocks: bs})
}

// conversation is n sections, each a paragraph that wraps and one more.
func conversation(n int) []*Section {
	out := make([]*Section, n)
	for i := range out {
		out[i] = said(strconv.Itoa(i), strings.Repeat("word "+strconv.Itoa(i)+" ", 60), "the end")
	}
	return out
}

func showSections(t *testing.T, sections []*Section) *shown {
	t.Helper()
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	v.SetDocument(Compose(sections))
	s := &shown{t: t, v: v, p: v.page}
	s.settle()
	return s
}

// hidden is how much of the section named lies above the view and below.
func (s *shown) hidden(name string) (above, below int) {
	s.t.Helper()
	at, ok := s.v.Span(name)
	if !ok {
		s.t.Fatalf("no section %q", name)
	}
	return max(0, -at.Top), max(0, at.Bottom-at.View)
}

func TestAnUpdateLaysOutOnlyWhatChanged(t *testing.T) {
	sections := conversation(3)
	s := showSections(t, sections)
	before := s.v.Laid()
	for i := range 5 {
		s.v.Update(Compose(append(slices.Clone(sections[:2]), said("2", strings.Repeat("word 2 ", 60), "the end"+strings.Repeat(" grows", i)))))
		s.settle()
	}
	if got := s.v.Laid() - before; got > 5 {
		t.Errorf("five updates of the last row laid out %d rows, want one each at most", got)
	}
	if got := s.p.doc.Rows(); got != 6 {
		t.Errorf("the document has %d rows, want 6", got)
	}
}

func TestAnUpdateFollowsTheEndOnlyFromTheEnd(t *testing.T) {
	sections := conversation(12)
	s := showSections(t, sections)
	grown := func(extra int) *Document {
		return Compose(append(slices.Clone(sections), said("answer", slices.Repeat([]string{"more"}, extra)...)))
	}
	s.v.Update(grown(3))
	s.settle()
	if s.offset() != 0 {
		t.Errorf("a view at the top moved to %d as the document grew", s.offset())
	}
	s.v.End()
	s.settle()
	for i := 4; i < 9; i++ {
		s.v.Update(grown(i))
		s.settle()
		if above, below := s.hidden("answer"); below != 0 {
			t.Errorf("with %d lines the answer's end lies %d below the view, %d above", i, below, above)
		}
	}
	s.v.ScrollBy(-200)
	s.settle()
	at := s.offset()
	s.v.Update(grown(12))
	s.settle()
	if s.offset() != at {
		t.Errorf("reading above the end, the view moved from %d to %d", at, s.offset())
	}
}

func TestTheEndAskedForBeforeTheFirstLayoutShows(t *testing.T) {
	s := showSections(t, nil)
	s.v.SetDocument(nil)
	sections := conversation(12)
	s.v.Update(Compose(sections))
	s.v.End()
	s.settle()
	if _, below := s.hidden(sections[len(sections)-1].name); below != 0 {
		t.Errorf("%d of the last section lies below the view", below)
	}
	s.v.End()
	s.v.Home()
	s.settle()
	if above, _ := s.hidden(sections[0].name); above != 0 {
		t.Errorf("the top asked for last has %d of the first section above it", above)
	}
}

func TestAViewGoesBackToAPlaceBeforeItsFirstLayout(t *testing.T) {
	sections := conversation(12)
	s := showSections(t, sections)
	s.v.ScrollBy(333)
	s.settle()
	at, ok := s.v.Place()
	before, _ := s.v.Span("1")
	if !ok {
		t.Fatal("a view in the middle has no place")
	}
	open := func(sections []*Section) bool {
		s.v.SetDocument(nil)
		s.v.Update(Compose(sections))
		s.v.End()
		back := s.v.GoTo(at)
		s.settle()
		return back
	}
	if !open(sections) {
		t.Error("the place is gone")
	}
	if after, _ := s.v.Span("1"); after != before {
		t.Errorf("the section stands at %+v, and stood at %+v", after, before)
	}
	if last := sections[len(sections)-1:]; open(last) {
		t.Error("a view went to a place that is gone")
	}
	s.v.SetDocument(Compose(sections))
	s.v.End()
	s.settle()
	if _, ok := s.v.Place(); ok {
		t.Error("the end is a place, though it moves")
	}
}

func TestAScrollBeforeTheNextFrameLeavesThePlaceHeld(t *testing.T) {
	for name, hold := range map[string]func(*shown, Place) bool{
		"by a fold":  func(s *shown, _ Place) bool { return s.v.SetFolded("tool", !s.v.Folded("tool")) },
		"by a place": func(s *shown, at Place) bool { return s.v.GoTo(at) },
	} {
		t.Run(name, func(t *testing.T) {
			s := showSections(t, append(conversation(12), called("tool", true, 5)))
			still(t, s)
			s.v.ScrollBy(333)
			s.settle()
			at, ok := s.v.Place()
			if !ok || !hold(s, at) {
				t.Fatal("nothing holds the view")
			}
			s.settle()
			if s.offset() == 0 {
				t.Fatal("the view left its place by itself")
			}
			hold(s, at)
			s.v.Home()
			s.settle()
			if s.offset() != 0 {
				t.Errorf("the view stands at %d after Home, want its top", s.offset())
			}
		})
	}
}

func TestAViewAtTheEndStaysThereAsItGrowsShorter(t *testing.T) {
	s := showSections(t, conversation(12))
	last := s.v.Document().rows[len(s.v.Document().rows)-1].section.name
	s.v.End()
	s.settle()
	r := s.v.Scroll().Bounds()
	r.H -= 40
	s.v.Scroll().Arrange(r)
	s.v.Scroll().Arrange(r)
	if _, below := s.hidden(last); below != 0 {
		t.Errorf("%d of the last section lies below a view that stood at the end", below)
	}
	s.v.Home()
	s.v.Scroll().Arrange(r)
	r.H -= 40
	s.v.Scroll().Arrange(r)
	if above, _ := s.hidden(s.v.Document().rows[0].section.name); above != 0 {
		t.Errorf("a view at the top moved %d down as it grew shorter", above)
	}
}

func TestRevealShowsASectionWholeOrItsStart(t *testing.T) {
	sections := conversation(12)
	sections[6] = said("6", slices.Repeat([]string{"a line of a long section"}, 60)...)
	s := showSections(t, sections)
	for _, name := range []string{"9", "2", "11", "0"} {
		s.v.Reveal(Mark{Section: name, Part: WholeSection})
		s.settle()
		if above, below := s.hidden(name); above != 0 || below != 0 {
			t.Errorf("section %s revealed has %d hidden above, %d below", name, above, below)
		}
		if s.v.Reveal(Mark{Section: name, Part: WholeSection}) {
			t.Errorf("revealing section %s again moves the view", name)
		}
	}
	s.v.Reveal(Mark{Section: "6", Part: WholeSection})
	s.settle()
	if above, below := s.hidden("6"); above != 0 || below == 0 {
		t.Errorf("a section taller than the view has %d hidden above, %d below; want its start", above, below)
	}
	if s.v.Reveal(Mark{Section: "gone", Part: WholeSection}) {
		t.Error("revealing a section there is not moves the view")
	}
}

func TestPartsAreTheCodeThePicturesAndTheLinks(t *testing.T) {
	link := Link{Destination: "https://x.org"}
	d := Compose([]*Section{said("first", "nothing here"), NewSection(SectionSpec{Name: "second", Kind: "said", Blocks: []Block{
		Paragraph{Text: Inline{{Text: "see "}, {Text: "the ", Target: link}, {Text: "site", Style: Strong, Target: link}, {Text: "."}}},
		Code{Text: "a := 1\n", Language: "go"},
		Picture{Destination: "gone.png", Text: Inline{{Text: "not loaded"}}},
		Picture{Destination: "cat.png", Text: Inline{{Text: "a cat"}}, Image: image.NewRGBA(image.Rect(0, 0, 4, 4))},
	}})})
	if got := d.Parts("first"); len(got) != 0 {
		t.Errorf("a section of text alone has the parts %+v", got)
	}
	got := d.Parts("second")
	for i := range got {
		got[i].row, got[i].span = 0, span{}
	}
	want := []Part{
		{Kind: LinkPart, Text: "the site", Destination: "https://x.org"},
		{Kind: CodePart, Text: "a := 1\n", Language: "go"},
		{Kind: PicturePart, Text: "a cat", Destination: "cat.png"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("parts\n%+v\nwant\n%+v", got, want)
	}
	if got, want := d.PartMarks(), []Mark{{"second", 0}, {"second", 1}, {"second", 2}}; !slices.Equal(got, want) {
		t.Errorf("marks on the parts %+v, want %+v", got, want)
	}
}

func TestAMarkIsOnTheSectionAndThePartItNames(t *testing.T) {
	code := NewSection(SectionSpec{Name: "code", Kind: "said", Blocks: []Block{
		Code{Text: "one"}, Code{Text: "two"}, Paragraph{Text: Inline{{Text: "to "}, {Text: "here", Target: Link{Destination: "x:"}}}},
	}})
	s := showSections(t, []*Section{said("text", "hello"), code})
	selected := func(row int) bool { return s.p.layouts[row].plate.HasState(widget.StateSelected) }
	section := func(name string) bool { return s.p.plates[name].HasState(widget.StateSelected) }
	s.v.Mark(Mark{Section: "code", Part: WholeSection})
	if !section("code") || section("text") || selected(1) || selected(2) {
		t.Error("the marked section's plate alone is not the selected one")
	}
	s.v.Mark(Mark{Section: "code", Part: 1})
	if section("code") {
		t.Error("the section is selected with one of its parts marked")
	}
	if selected(1) || !selected(2) {
		t.Errorf("the first block selected %t, the second %t; want the second alone", selected(1), selected(2))
	}
	s.v.Mark(Mark{Section: "code", Part: 2})
	if start, end := s.p.marked.part.span.start, s.p.marked.part.span.end; selected(2) || start != 3 || end != 7 {
		t.Errorf("the link marked spans %d to %d, the code still selected %t", start, end, selected(2))
	}
	s.v.Mark(Mark{})
	if s.p.plates["code"].HasState(widget.StateSelected) {
		t.Error("the plate stays selected without a mark")
	}
}

func TestAHuggingSectionStandsAtTheEndAsWideAsItsText(t *testing.T) {
	short := NewSection(SectionSpec{Name: "short", Kind: "asked", Hug: true, Blocks: []Block{para("Hi")}})
	long := NewSection(SectionSpec{Name: "long", Kind: "asked", Hug: true, Blocks: []Block{para(strings.Repeat("many words ", 60))}})
	s := showSections(t, []*Section{short, long})
	page := s.p.Bounds()
	a, b := s.p.plates["short"].Bounds(), s.p.plates["long"].Bounds()
	if a.X+a.W != page.X+page.W || b.X+b.W != page.X+page.W {
		t.Errorf("the plates end at %d and %d, the page at %d", a.X+a.W, b.X+b.W, page.X+page.W)
	}
	if a.W > page.W/4 || b.W < page.W/2 || b.W > int(hugShare*float64(page.W)) {
		t.Errorf("a word takes %d of %d, a long text %d", a.W, page.W, b.W)
	}
}

func TestAReadingWidthHoldsTheMiddleOfTheView(t *testing.T) {
	hug := NewSection(SectionSpec{Name: "asked", Kind: "asked", Hug: true, Blocks: []Block{para("Hi")}})
	s := showSections(t, []*Section{said("text", "hello"), hug})
	whole := s.p.Bounds()
	s.v.SetReadingWidth(whole.W / 2)
	s.settle()
	page := s.p.Bounds()
	if page.W != whole.W/2 || abs(2*page.X+page.W-2*whole.X-whole.W) > 2 {
		t.Errorf("the page is at %+v in %+v", page, whole)
	}
	if b := s.p.plates["asked"].Bounds(); b.X+b.W != page.X+page.W {
		t.Errorf("the plate at the end is at %+v in %+v", b, page)
	}
	s.v.SetReadingWidth(2 * whole.W)
	s.settle()
	if got := s.p.Bounds(); got != whole {
		t.Errorf("the page is at %+v, and there is room for no more than %+v", got, whole)
	}
}

func TestSectionsStandApartAsTheySay(t *testing.T) {
	gap := func(apart Apart) int {
		next := NewSection(SectionSpec{Name: "b", Kind: "said", Apart: apart, Blocks: []Block{para("b")}})
		s := showSections(t, []*Section{said("a", "a"), next})
		a, b := s.p.plates["a"].Bounds(), s.p.plates["b"].Bounds()
		return b.Y - a.Y - a.H
	}
	none, block, turn := gap(ApartNone), gap(ApartBlock), gap(ApartTurn)
	if none != 0 || block <= 0 || turn != turnSpace*block {
		t.Errorf("they stand %d, %d and %d apart", none, block, turn)
	}
}

func TestAHuggingSectionIsAsWideAsItsPicture(t *testing.T) {
	size := image.Pt(120, 60)
	bare := NewSection(SectionSpec{Name: "bare", Kind: "asked", Hug: true, Blocks: []Block{para("Hi")}})
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	v.SetPictureLimit(100)
	v.SetDocument(Compose([]*Section{
		NewSection(SectionSpec{Name: "shown", Kind: "asked", Hug: true, Blocks: []Block{Picture{Destination: "a.png", Image: image.NewRGBA(image.Rectangle{Max: size}), Size: size}, para("Hi")}}),
		bare,
	}))
	s := &shown{t: t, v: v, p: v.page}
	s.settle()
	in := s.p.plates["bare"].Bounds().W - s.p.hugWidth(bare)
	if got := s.p.plates["shown"].Bounds().W; got != size.X+in {
		t.Errorf("the plate of a %d wide picture is %d wide, with %d around it", size.X, got, in)
	}
}

func TestAClickSaysTheSectionAndTheCodeUnderIt(t *testing.T) {
	s := showSections(t, []*Section{said("text", "hello"), NewSection(SectionSpec{Name: "code", Kind: "said", Blocks: []Block{para("before"), Code{Text: "one"}}})})
	var got []Mark
	s.v.OnSectionClick(func(m Mark) { got = append(got, m) })
	click := func(row int) {
		b := s.p.rowRect(s.p.Bounds(), row)
		at := widget.Point{X: b.X + 12, Y: b.Y + b.H/2}
		s.p.SelectPress(at)
		s.p.SelectClick(at)
	}
	click(0)
	click(2)
	if want := []Mark{{Section: "text", Part: WholeSection}, {Section: "code", Part: 0}}; !slices.Equal(got, want) {
		t.Errorf("clicks said %+v, want %+v", got, want)
	}
	got = nil
	b := s.p.rowRect(s.p.Bounds(), 0)
	s.p.SelectPress(widget.Point{X: b.X, Y: b.Y + 2})
	s.p.SelectDrag(widget.Point{X: b.X + 30, Y: b.Y + 2})
	s.p.SelectClick(widget.Point{X: b.X + 30, Y: b.Y + 2})
	if len(got) != 0 {
		t.Errorf("selecting text said %+v", got)
	}
}

func TestTheCodeBarHandsOnTheCodeAsWritten(t *testing.T) {
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	var got string
	v.SetCodeBar(CodeBar{Icon: "copy", Name: "Copy", Run: func(code string) { got = code }})
	v.SetDocument(Build([]Block{Code{Text: "if x {\n\ty()\n}\n", Language: "go"}}))
	s := &shown{t: t, v: v, p: v.page}
	s.settle()
	var button *widget.Button
	for _, w := range s.p.layouts[0].a11y {
		if b, ok := w.(*widget.Button); ok {
			button = b
		}
	}
	if button == nil {
		t.Fatal("the block has no button")
	}
	button.OnClick()
	if got != "if x {\n\ty()\n}\n" {
		t.Errorf("the button handed on %q", got)
	}
}

func TestAPictureLimitKeepsASmallPictureItsSize(t *testing.T) {
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	v.SetPictureLimit(100)
	v.SetDocument(Build([]Block{
		Picture{Image: image.NewRGBA(image.Rect(0, 0, 40, 20))},
		Picture{Image: image.NewRGBA(image.Rect(0, 0, 800, 400))},
	}))
	s := &shown{t: t, v: v, p: v.page}
	s.settle()
	for i, want := range []render.Rect{{W: 40, H: 20}, {W: 200, H: 100}} {
		if got := s.p.layouts[i].parts[0].at; got.W != want.W || got.H != want.H {
			t.Errorf("picture %d shows %d by %d, want %d by %d", i, got.W, got.H, want.W, want.H)
		}
	}
}
