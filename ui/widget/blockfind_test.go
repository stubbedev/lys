package widget

import (
	"strings"
	"testing"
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
