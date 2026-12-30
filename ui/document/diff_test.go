package document

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/ui/widget"
)

func pieces(t *testing.T, before, after string) []diff.Piece {
	t.Helper()
	out, err := diff.ReadUnified(diff.Lines(before, after).Unified(1))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A diff stands on one plate, which tells how much came and went and copies the
// patch, and is laid out again only when it is another.
func TestADiffShowsItsHunks(t *testing.T) {
	before := strings.Repeat("same\n", 40)
	after := "first\n" + strings.Repeat("same\n", 30) + "between\n" + strings.Repeat("same\n", 10)
	d := Diff{Path: "/work/a.txt", Pieces: pieces(t, before, after), Patch: "the patch"}
	var counted [][2]int
	var left []int
	var copied []string
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	v.SetCodeBar(CodeBar{Name: "Copy", Run: func(text string) { copied = append(copied, text) }})
	v.SetDiffWords(widget.DiffWords{
		Unchanged: func(n int) string { left = append(left, n); return "left out" },
		Counts: func(added, removed int) (string, string) {
			counted = append(counted, [2]int{added, removed})
			return "+", "-"
		},
	})
	v.SetDocument(Compose([]*Section{NewSection(SectionSpec{Name: "edit", Blocks: []Block{d}})}))
	s := &shown{t: t, v: v, p: v.page}
	s.settle()
	if got := s.p.doc.Rows(); got != 1 {
		t.Fatalf("a diff is %d rows", got)
	}
	if !slices.Equal(counted, [][2]int{{2, 0}}) || !slices.Equal(left, []int{28}) {
		t.Errorf("it tells of %v changed and %v unchanged lines", counted, left)
	}
	laid := v.Laid()
	d.Pieces = pieces(t, before, after)
	v.Update(Compose([]*Section{NewSection(SectionSpec{Name: "edit", Blocks: []Block{d}})}))
	s.settle()
	if v.Laid() != laid {
		t.Errorf("the same diff was laid out again: %d rows, then %d", laid, v.Laid())
	}
	s.p.copyButton(d.Patch).OnClick()
	if !slices.Equal(copied, []string{"the patch"}) {
		t.Errorf("copied is %q", copied)
	}
}

func TestWhatIsReadStaysAsMoreComesBeforeIt(t *testing.T) {
	sections := conversation(12)
	for _, down := range []int{0, 300} {
		s := showSections(t, sections[4:])
		s.v.ScrollBy(down)
		s.settle()
		before, _ := s.v.Span("6")
		s.v.Update(Compose(sections))
		s.settle()
		if after, _ := s.v.Span("6"); after != before {
			t.Errorf("%d pixels down, what stood at %+v stands at %+v once more came before it", down, before, after)
		}
	}
}

// Pictures side by side keep to the width there is, and each of them is a part
// by itself.
func TestAGalleryFitsTheWidth(t *testing.T) {
	picture := func(name string, w, h int) Picture {
		return Picture{Destination: name, Text: Inline{{Text: name}}, Image: image.NewRGBA(image.Rect(0, 0, w, h))}
	}
	for name, tc := range map[string]struct {
		pictures []Picture
		whole    bool
	}{
		"small ones": {[]Picture{picture("a", 40, 30), picture("b", 20, 30)}, true},
		"large ones": {[]Picture{picture("a", 4000, 3000), picture("b", 2000, 3000), picture("c", 400, 300)}, false},
	} {
		s := showSections(t, []*Section{NewSection(SectionSpec{Name: "seen", Hug: true, Blocks: []Block{Gallery{Pictures: tc.pictures}}})})
		s.v.SetPictureLimit(240)
		s.v.SetDocument(s.v.Document())
		s.settle()
		parts := s.p.layouts[0].parts
		if len(parts) != len(tc.pictures) {
			t.Fatalf("%s: %d pictures show", name, len(parts))
		}
		end := 0
		for i, one := range parts {
			if one.at.X < end || one.at.X+one.at.W > s.p.width || one.at.H > 240 {
				t.Errorf("%s: picture %d stands at %+v in %d", name, i, one.at, s.p.width)
			}
			end = one.at.X + one.at.W
			size := tc.pictures[i].Image.Bounds()
			if whole := one.at.W == size.Dx() && one.at.H == size.Dy(); whole != tc.whole {
				t.Errorf("%s: picture %d is %d by %d", name, i, one.at.W, one.at.H)
			}
			b := one.w.(*widget.Image).Bounds()
			at := s.v.SectionAt(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			if part := s.v.Document().Parts("seen")[max(0, at.Part)]; at.Part != i || part.Destination != tc.pictures[i].Destination {
				t.Errorf("%s: at picture %d is part %d", name, i, at.Part)
			}
		}
	}
	lost := NewSection(SectionSpec{Name: "lost", Blocks: []Block{Gallery{Pictures: []Picture{{Text: Inline{{Text: "gone"}}}}}}})
	if got := Compose([]*Section{lost}).Rows(); got != 1 {
		t.Errorf("a picture that is lost is %d rows", got)
	}
}

// Actions show while the pointer is over what they are about, and tell which
// section they are in.
func TestActionsShowWithWhatTheyAreAbout(t *testing.T) {
	text := func(name string) *Section {
		return NewSection(SectionSpec{Name: name, Blocks: []Block{Paragraph{Text: Inline{{Text: name}}}}})
	}
	acts := func(name, from string) *Section {
		return NewSection(SectionSpec{Name: name, Hug: true, Blocks: []Block{Actions{From: from, Text: "9:30", Buttons: []Action{{ID: "copy", Name: "Copy"}}}}})
	}
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	var did [][2]string
	v.OnAction(func(section, id string) { did = append(did, [2]string{section, id}) })
	v.SetDocument(Compose([]*Section{text("before"), text("one"), text("two"), acts("did", "one"), text("after"), acts("last", "after")}))
	s := &shown{t: t, v: v, p: v.page}
	s.settle()
	for over, want := range map[string]string{"before": "", "one": "did", "two": "did", "did": "did", "after": "last", "last": "last", "": ""} {
		s.p.pointAt(over)
		var show []string
		for i, l := range s.p.layouts {
			if l != nil && l.actions != nil && l.actions.HasClass(widget.ShownClass) {
				show = append(show, s.p.rows()[i].section.name)
			}
		}
		if got := strings.Join(show, " "); got != want {
			t.Errorf("over %q the actions of %q show, want %q", over, got, want)
		}
	}
	at := widget.Point{X: 1, Y: s.p.origin + s.p.heights.top(1) + 1}
	s.p.HoverMove(at)
	if s.p.pointed != "one" {
		t.Errorf("at %v the pointer is over %q", at, s.p.pointed)
	}
	s.p.layouts[3].actions.Children()[0].(*widget.Button).OnClick()
	if !slices.Equal(did, [][2]string{{"did", "copy"}}) {
		t.Errorf("it did %v", did)
	}
}
