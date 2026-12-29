package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

func TestFindGoesThroughTheMatchesAndRound(t *testing.T) {
	e, _, _ := markdownEditor(t, "one two\n\nTwo three\n\ntwo\n")
	selected := func() string {
		start, end := e.Selection()
		return e.Document().Slice(start, end).Text()
	}
	for i, step := range []struct {
		query     string
		dir       FindDirection
		which, of int
		at        int
		is        string
	}{
		{"t", FindHere, 1, 4, 4, "t"},
		{"tw", FindHere, 1, 3, 4, "tw"},
		{"two", FindHere, 1, 3, 4, "two"},
		{"two", FindNext, 2, 3, 8, "Two"},
		{"two", FindNext, 3, 3, 18, "two"},
		{"two", FindNext, 1, 3, 4, "two"},
		{"two", FindPrevious, 3, 3, 18, "two"},
		{"two", FindPrevious, 2, 3, 8, "Two"},
		{"none", FindNext, 0, 0, 8, "Two"},
		{"", FindHere, 0, 0, 8, "Two"},
	} {
		which, of := e.Find(step.query, step.dir)
		start, _ := e.Selection()
		if at := e.Document().Offset(start); which != step.which || of != step.of || at != step.at || selected() != step.is {
			t.Errorf("step %d, %q: %d of %d, %q at %d", i, step.query, which, of, selected(), at)
		}
	}
}

func TestReplaceIsUndone(t *testing.T) {
	const src = "one two\n\nTwo three\n"
	e, _, _ := markdownEditor(t, src)
	if which, of := e.ReplaceFound("two", "2"); which != 1 || of != 2 || e.Document().Markdown() != src {
		t.Errorf("with nothing found yet it goes to %d of %d, and holds %q", which, of, e.Document().Markdown())
	}
	if which, of := e.ReplaceFound("two", "2"); which != 1 || of != 1 || e.Document().Markdown() != "one 2\n\nTwo three\n" {
		t.Errorf("one replaced: at %d of %d, and it holds %q", which, of, e.Document().Markdown())
	}
	e.Undo()
	if n := e.ReplaceAllFound("two", "2"); n != 2 || e.Document().Markdown() != "one 2\n\n2 three\n" {
		t.Errorf("%d replaced, and it holds %q", n, e.Document().Markdown())
	}
	e.Undo()
	if got := e.Document().Markdown(); got != src {
		t.Errorf("undone at once it holds %q", got)
	}
	e.SetEnabled(false)
	if n := e.ReplaceAllFound("two", "2"); n != 0 || e.Document().Markdown() != src {
		t.Error("what cannot be edited was")
	}
}

func TestWhatIsFoundIsScrolledTo(t *testing.T) {
	const viewH = 120
	e, _, _ := markdownEditor(t, strings.Repeat("a line\n\n", 200)+"here\n")
	scroll := NewScroll(e)
	scroll.VerticalOnly, scroll.FillX = true, true
	lay := func() { arrangeStill(t, scroll, editorW, viewH) }
	lay()
	e.Find("here", FindHere)
	for range 4 {
		lay()
	}
	if _, top, h, ok := e.caretShown(); !ok || top < 0 || top+h > viewH {
		t.Errorf("found, it shows at %d (%t)", top, ok)
	}
}

// foundIn are the pieces of the document shown to be what is sought.
func foundIn(e *BlockEditor) (out []string) {
	of := func(l *RichLabel) {
		for _, r := range l.found {
			out = append(out, string([]rune(l.Text())[r.Start:r.End]))
		}
	}
	for _, p := range e.places {
		if p.row == nil {
			continue
		}
		switch b := p.row.body.(type) {
		case *textBody:
			of(b.label)
		case *codeBody:
			of(b.label)
		case *tableBody:
			for _, c := range b.cells {
				of(c.label)
			}
		}
	}
	return out
}

func TestEveryMatchOfWhatIsSoughtShows(t *testing.T) {
	e, _, _ := markdownEditor(t, "tea and Tea\n\n| a tea | b |\n|---|---|\n| c | TEA |\n\n```\ntea()\n```\n\n---\n\nno\n")
	shows := func(when string, want ...string) {
		t.Helper()
		relayoutEditor(t, e, 400)
		if got := foundIn(e); !slices.Equal(got, want) {
			t.Errorf("%s it shows %q, want %q", when, got, want)
		}
	}
	shows("with nothing sought")
	e.SetSought("tea")
	shows("sought", "tea", "Tea", "tea", "TEA", "tea")
	e.SetSought("TEA")
	shows("in another case", "tea", "Tea", "tea", "TEA", "tea")
	e.ReplaceAllFound("tea()", "tea(tea)")
	shows("after an edit", "tea", "Tea", "tea", "TEA", "tea", "tea")
	e.SetSought("none")
	shows("with no match")
	e.SetSought("no")
	shows("with another", "no")
	e.SetSought("")
	shows("with nothing sought again")
}

func TestAMatchShowsAsItsBlockComesIntoView(t *testing.T) {
	e := NewBlockEditor(TextFace{Font: entryFace(t), Px: 14}, 0)
	e.SetMarkdown(true)
	e.SetDocument(richtext.ReadMarkdown(strings.Repeat("a line\n\n", 400) + "the end\n"))
	scroll := NewScroll(e)
	scroll.VerticalOnly = true
	arrangeTree(t, scroll, editorW, 200)
	e.SetSought("the end")
	if e.places[400].row != nil || len(foundIn(e)) != 0 {
		t.Fatal("the last block is laid out before it is seen")
	}
	e.Find("the end", FindHere)
	if got := foundIn(e); !slices.Equal(got, []string{"the end"}) {
		t.Errorf("in view it shows %q", got)
	}
}

// The match that is selected has a ring and the others a line, so that they are
// told apart without colour.
func TestTheMatchThatIsSelectedIsToldApartByItsShape(t *testing.T) {
	t.Cleanup(func() { SetTheme(nil) })
	for _, th := range []*Theme{DarkTheme(), LightTheme()} {
		SetTheme(th)
		l := NewRichLabel(TextFace{Font: goldenFace(t), Px: 16}, "tea tea", th.Text)
		l.setFound([]RuneRange{{0, 3}, {4, 7}})
		l.SetSelection(4, 7)
		arrangeTree(t, l, 100, 30)
		data := paintTree(l, 100, 30)
		line := th.markOver(th.Accent)
		edges := func(r RuneRange) (top, bottom bool) {
			b := l.SelectionBands(r.Start, r.End)[0]
			at := func(y int) bool { return pixel(data, render.Stride(100), b.X+b.W/2, y) == line }
			return at(b.Y), at(b.Y + b.H - 1)
		}
		if top, bottom := edges(l.found[0]); top || !bottom {
			t.Errorf("dark %v: a match has a line above %v and below %v", th.IsDark(), top, bottom)
		}
		if top, bottom := edges(l.found[1]); !top || !bottom {
			t.Errorf("dark %v: the selected one has a line above %v and below %v", th.IsDark(), top, bottom)
		}
	}
}

func TestAMatchAcrossRunsHasOneRing(t *testing.T) {
	got := rowBands([]render.Rect{{X: 1, Y: 2, W: 10, H: 5}, {X: 11, Y: 2, W: 4, H: 5}, {X: 0, Y: 7, W: 3, H: 5}})
	if want := []render.Rect{{X: 1, Y: 2, W: 14, H: 5}, {X: 0, Y: 7, W: 3, H: 5}}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestGoldenBlockEditorSought(t *testing.T) {
	goldenEverywhere(t, "blocks-sought", 420, 230, func() (Widget, []goldenOption) {
		e := sampleEditor(t, "Tea for **te**a time\n\n- [ ] green tea\n\n| tea | b |\n|---|---|\n| c | tea |\n\n```\ntea()\n```\n")
		return e, []goldenOption{goldenAfterArrange(func() { e.SetSought("tea"); e.Find("tea", FindNext) })}
	})
}
