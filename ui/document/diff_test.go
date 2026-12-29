package document

import (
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

// A diff has a row for each hunk, whose lines go by the numbers they have in
// the file.
func TestADiffShowsItsHunks(t *testing.T) {
	before := strings.Repeat("same\n", 40)
	after := "first\n" + strings.Repeat("same\n", 30) + "between\n" + strings.Repeat("same\n", 10)
	d := Diff{Path: "a.txt", Pieces: pieces(t, before, after)}
	var named [][2]int
	v := New(widget.TextFace{Font: testFace(t), Px: textPx}, "doc")
	v.SetDiffWords(widget.DiffWords{Lines: func(first, last int) string {
		named = append(named, [2]int{first, last})
		return "lines"
	}})
	v.SetDocument(Compose([]*Section{NewSection(SectionSpec{Name: "edit", Blocks: []Block{d}})}))
	s := &shown{t: t, v: v, p: v.page}
	s.settle()
	if got := s.p.doc.Rows(); got != 2 {
		t.Fatalf("two hunks are %d rows", got)
	}
	if len(named) != 2 || named[0] != [2]int{1, 2} || named[1] != [2]int{31, 33} {
		t.Errorf("the hunks are lines %v", named)
	}
	laid := v.Laid()
	d.Pieces = pieces(t, before, after)
	v.Update(Compose([]*Section{NewSection(SectionSpec{Name: "edit", Blocks: []Block{d}})}))
	s.settle()
	if v.Laid() != laid {
		t.Errorf("the same diff was laid out again: %d rows, then %d", laid, v.Laid())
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
