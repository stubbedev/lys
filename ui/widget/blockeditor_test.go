package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// richEditor is an editor holding text, laid out w wide and focused.
func blockEditor(t *testing.T, text string, w int) (*BlockEditor, *Router) {
	t.Helper()
	e := NewBlockEditor(TextFace{Font: entryFace(t), Px: 14}, 0)
	e.SetText(text)
	arrangeTree(t, e, w, 400)
	r := &Router{Root: e}
	if err := r.SetFocus(e); err != nil {
		t.Fatal(err)
	}
	return e, r
}

func typeText(r *Router, s string) {
	for _, c := range s {
		r.Type(c)
	}
}

func relayoutEditor(t *testing.T, e *BlockEditor, w int) {
	t.Helper()
	SizeWithin(e, Size{W: w, H: 400})
	e.Arrange(e.Bounds())
}

func TestTypingEditsTheDocumentAndUndoTakesTheRunBack(t *testing.T) {
	e, r := blockEditor(t, "", 300)
	changes := 0
	e.OnChanged = func() { changes++ }
	typeText(r, "hello")
	r.KeyAction(KeyEnter, 0)
	typeText(r, "world")
	if got := e.Text(); got != "hello\nworld" {
		t.Fatalf("typing reads %q", got)
	}
	if changes != 11 {
		t.Errorf("typing 11 keys told %d changes", changes)
	}
	if !e.Undo() || e.Text() != "hello\n" {
		t.Errorf("undo leaves %q, want the typed word gone", e.Text())
	}
	if !e.Redo() || e.Text() != "hello\nworld" {
		t.Errorf("redo leaves %q", e.Text())
	}
	r.KeyAction(KeyBackspace, ModCtrl)
	if e.Text() != "hello\n" {
		t.Errorf("ctrl+backspace leaves %q, want the word gone", e.Text())
	}
	r.KeyAction(KeyBackspace, 0)
	if e.Text() != "hello" {
		t.Errorf("backspace at a line's start leaves %q, want the lines joined", e.Text())
	}
}

func TestBoldWithNothingSelectedBoldsWhatIsTypedNext(t *testing.T) {
	e, r := blockEditor(t, "", 300)
	typeText(r, "a")
	e.ToggleMarks(richtext.Bold)
	if !e.Marks().Has(richtext.Bold) {
		t.Fatal("bold switched on with nothing selected does not show at the caret")
	}
	typeText(r, "bc")
	e.ToggleMarks(richtext.Bold)
	typeText(r, "d")
	d := e.Document()
	want := []richtext.Span{{Text: "a"}, {Text: "bc", Style: richtext.Style{Marks: richtext.Bold}}, {Text: "d"}}
	if b := d.Block(0); len(b.Spans) != 3 || b.Spans[0] != want[0] || b.Spans[1] != want[1] || b.Spans[2] != want[2] {
		t.Errorf("the line is %+v, want %+v", b.Spans, want)
	}
}

func TestFormattingASelectionIsOneStepOfTheHistory(t *testing.T) {
	e, _ := blockEditor(t, "one two", 300)
	e.Select(4, 7)
	e.ToggleMarks(richtext.Italic)
	if got := e.Document().MarksIn(richtext.Pos{Offset: 4}, richtext.Pos{Offset: 7}); got != richtext.Italic {
		t.Fatalf("the selection holds %v, want italic", got)
	}
	if s, e2 := e.Selection(); s != (richtext.Pos{Offset: 4}) || e2 != (richtext.Pos{Offset: 7}) {
		t.Errorf("formatting moved the selection to %+v..%+v", s, e2)
	}
	if !e.Undo() || e.Document().Formatted() {
		t.Error("undo leaves the italic")
	}
	e.ToggleKind(richtext.Bullet)
	if k, ok := e.Kind(); !ok || k != richtext.Bullet {
		t.Fatalf("the line is %v after bulleting", k)
	}
	e.ToggleKind(richtext.Bullet)
	if e.Document().Formatted() {
		t.Error("bulleting a bulleted line again leaves it bulleted")
	}
}

func TestEnterAndBackspaceInAList(t *testing.T) {
	e, r := blockEditor(t, "", 300)
	e.ToggleKind(richtext.Numbered)
	typeText(r, "one")
	r.KeyAction(KeyEnter, 0)
	typeText(r, "two")
	r.KeyAction(KeyEnter, 0)
	r.KeyAction(KeyEnter, 0)
	typeText(r, "after")
	d := e.Document()
	if d.Len() != 3 || d.Block(1).Kind != richtext.Numbered || d.Block(2).Kind != richtext.Paragraph {
		t.Fatalf("the list is %v %v %v", d.Block(0).Kind, d.Block(1).Kind, d.Block(2).Kind)
	}
	relayoutEditor(t, e, 300)
	if got := e.places[1].row.bullet.Text(); got != "2." {
		t.Errorf("the second item is marked %q, want 2.", got)
	}
	e.SetCaret(4)
	r.KeyAction(KeyBackspace, 0)
	if d := e.Document(); d.Block(1).Kind != richtext.Paragraph || d.Text() != "one\ntwo\nafter" {
		t.Errorf("backspace at an item's start makes %v reading %q, want it a paragraph", d.Block(1).Kind, d.Text())
	}
}

func TestALinkIsSetOnTheSelectionOrInsertedAtTheCaret(t *testing.T) {
	e, _ := blockEditor(t, "see here", 300)
	l, err := richtext.ParseLink("example.org")
	if err != nil {
		t.Fatal(err)
	}
	e.Select(4, 8)
	e.SetLink(l)
	if got, ok := e.Link(); !ok || got != l {
		t.Fatalf("the link at the selection is %q (%v)", got, ok)
	}
	at, _ := e.Selection()
	_, from, to, _ := e.Document().LinkAt(at)
	if text := e.Document().Slice(from, to).Text(); text != "here" {
		t.Fatalf("the link at the selection covers %q", text)
	}
	e.SetCaret(5)
	e.SetLink(richtext.Link{})
	if e.Document().Formatted() {
		t.Error("unlinking at the caret leaves the link")
	}
	e.SetCaret(0)
	e.SetLink(l)
	if got := e.Document().Plain(); got != "https://example.orgsee here" {
		t.Errorf("a link set with nothing selected reads %q, want its address inserted", got)
	}
}

func TestTheCaretMovesByClusterWordRowAndBlock(t *testing.T) {
	e, r := blockEditor(t, "ab cd\nef", 300)
	e.SetCaret(0)
	r.KeyAction(KeyRight, ModCtrl)
	if e.caret != (richtext.Pos{Offset: 2}) {
		t.Errorf("ctrl+right lands at %+v", e.caret)
	}
	r.KeyAction(KeyDown, 0)
	if e.caret.Block != 1 {
		t.Errorf("down lands at %+v, want the second line", e.caret)
	}
	r.KeyAction(KeyUp, ModShift)
	if s, end := e.Selection(); s.Block != 0 || end.Block != 1 {
		t.Errorf("shift+up selects %+v..%+v", s, end)
	}
	r.KeyAction(KeyEnd, ModCtrl)
	if e.caret != e.Document().End() {
		t.Errorf("ctrl+end lands at %+v", e.caret)
	}
	r.KeyAction(KeyRight, 0)
	if e.caret != e.Document().End() {
		t.Errorf("right at the end moves to %+v", e.caret)
	}
	r.KeyAction(KeyLeft, 0)
	r.KeyAction(KeyLeft, 0)
	r.KeyAction(KeyLeft, 0)
	if e.caret != (richtext.Pos{Offset: 5}) {
		t.Errorf("left across a line's start lands at %+v, want the first line's end", e.caret)
	}
}

func TestAWrappedLineMovesRowByRow(t *testing.T) {
	e, r := blockEditor(t, "alpha bravo charlie delta echo foxtrot golf hotel india", 120)
	relayoutEditor(t, e, 120)
	rows := len(shownText(e, 0).lines)
	if rows < 3 {
		t.Fatalf("the line wraps into %d rows, the test needs 3", rows)
	}
	e.SetCaret(0)
	r.KeyAction(KeyDown, 0)
	if e.caret.Block != 0 || e.caret.Offset == 0 {
		t.Fatalf("down inside a wrapped line lands at %+v", e.caret)
	}
	l := shownText(e, 0)
	from, to := l.rowSpan(e.caret.Offset)
	if row := l.rowOf(e.caret.Offset); row != 1 {
		t.Errorf("down lands on row %d", row)
	}
	r.KeyAction(KeyEnd, 0)
	if e.caret.Offset != to {
		t.Errorf("end lands at %d, want the row's end %d", e.caret.Offset, to)
	}
	r.KeyAction(KeyHome, 0)
	if e.caret.Offset != from {
		t.Errorf("home lands at %d, want the row's start %d", e.caret.Offset, from)
	}
	x, top, _ := l.caretAt(e.caret.Offset)
	if lb := l.Bounds(); x != lb.X || top <= lb.Y {
		t.Errorf("the caret at a second row's start stands at %d,%d in %+v", x, top, lb)
	}
}

func TestAPressPlacesTheCaretAndADragSelects(t *testing.T) {
	e, _ := blockEditor(t, "first line\nsecond line", 300)
	b0, b1 := shownText(e, 0).Bounds(), shownText(e, 1).Bounds()
	e.PressAt(Point{X: b0.X + 1, Y: b0.Y + b0.H/2})
	if e.caret != (richtext.Pos{}) {
		t.Fatalf("a press at the first line's start puts the caret at %+v", e.caret)
	}
	e.DragMove(Point{X: b1.X + b1.W + 50, Y: b1.Y + b1.H/2})
	if got, ok := e.SelectedText(); !ok || got != "first line\nsecond line" {
		t.Errorf("a drag to the end selects %q (%v)", got, ok)
	}
	e.DoubleClickAt(Point{X: b1.X + 2, Y: b1.Y + b1.H/2})
	if got, _ := e.SelectedText(); got != "second" {
		t.Errorf("a double click selects %q, want the word", got)
	}
}

func TestPastedHTMLKeepsItsFormattingAndTextPastesPlain(t *testing.T) {
	e, _ := blockEditor(t, "", 300)
	if mimes := e.PasteMimes(); !slices.Equal(mimes[:2], []string{mediatype.Markdown, mediatype.HTML}) {
		t.Fatalf("the editor reads %v first, want Markdown and HTML", mimes)
	}
	e.PasteContent(mediatype.HTML, []byte("<ul><li><b>bold</b> item</li></ul>"))
	d := e.Document()
	if d.Block(0).Kind != richtext.Bullet || d.MarksIn(richtext.Pos{}, richtext.Pos{Offset: 4}) != richtext.Bold {
		t.Errorf("pasted HTML reads %+v", d.Block(0))
	}
	e.PasteContent(mediatype.UTF8Text, []byte("<b>x</b>"))
	if got := e.Text(); got != "bold item<b>x</b>" {
		t.Errorf("pasted text reads %q, want it literal", got)
	}
}

func TestComposingTextShowsAtTheCaretUntilCommitted(t *testing.T) {
	e, _ := blockEditor(t, "ab", 300)
	e.SetCaret(1)
	e.IMEPreedit("xy", 2, 2)
	if got := shownText(e, 0).Text(); got != "axyb" {
		t.Errorf("composing shows %q", got)
	}
	if e.Text() != "ab" {
		t.Errorf("composing changed the text to %q", e.Text())
	}
	e.IMECommit("z")
	if e.Text() != "azb" || shownText(e, 0).Text() != "azb" {
		t.Errorf("the commit reads %q, shown %q", e.Text(), shownText(e, 0).Text())
	}
	if s, c, a := e.IMESurrounding(100); s != "azb" || c != 2 || a != 2 {
		t.Errorf("the surrounding text is %q at %d,%d", s, c, a)
	}
}

func TestADisabledEditorTakesNoEdit(t *testing.T) {
	e, r := blockEditor(t, "x", 300)
	e.SetEnabled(false)
	typeText(r, "y")
	e.Insert("z")
	e.ToggleMarks(richtext.Bold)
	e.ToggleQuote()
	if e.Text() != "x" || e.Document().Formatted() || e.Undo() {
		t.Errorf("a disabled editor reads %q, formatted %v", e.Text(), e.Document().Formatted())
	}
}

func TestOnlyTheBlocksThatChangedAreLaidOutAgain(t *testing.T) {
	e, r := blockEditor(t, "a\nb\nc", 300)
	first, last := shownText(e, 0), shownText(e, 2)
	e.SetCaret(2)
	typeText(r, "x")
	if shownText(e, 0) != first || shownText(e, 2) != last {
		t.Error("typing in the middle line rebuilt the lines around it")
	}
	r.KeyAction(KeyEnter, 0)
	if len(e.places) != 4 || shownText(e, 0) != first || shownText(e, 3) != last {
		t.Error("breaking the middle line rebuilt the lines around it")
	}
}

func TestBoldTextAndHeadingsSetInTheBoldWeight(t *testing.T) {
	bold := richtext.Span{Text: "b", Style: richtext.Style{Marks: richtext.Bold}}
	for _, tc := range []struct {
		kind richtext.Kind
		bold []bool
	}{{richtext.Paragraph, []bool{false, true}}, {richtext.Heading2, []bool{true, true}}} {
		e, _ := blockEditor(t, "", 300)
		e.SetDocument(richtext.New(richtext.Block{Kind: tc.kind, Spans: []richtext.Span{{Text: "a"}, bold}}))
		relayoutEditor(t, e, 300)
		runs := shownText(e, 0).runs
		if len(runs) != len(tc.bold) {
			t.Fatalf("a block of kind %d sets in %+v", tc.kind, runs)
		}
		for i, r := range runs {
			if r.Style.Bold != tc.bold[i] || (r.Style.Weight == weightBold) != tc.bold[i] {
				t.Errorf("a block of kind %d sets %q in %+v", tc.kind, r.Text, r.Style)
			}
		}
	}
}

func TestARevisionKeepsTheCaretInItsTextAndCanBeUndone(t *testing.T) {
	for name, tc := range map[string]struct{ was, is, at, after string }{
		"before it": {"one\ntwo", "zero\none\ntwo", "tw", "zero\none\ntw"},
		"after it":  {"one\ntwo", "one\ntwo\nthree", "one\ntwo", "one\ntwo"},
		"around it": {"one\ntwo three", "one\n2", "one\ntwo t", "one\n2"},
		"nothing":   {"one", "one", "on", "on"},
	} {
		t.Run(name, func(t *testing.T) {
			e, _ := blockEditor(t, tc.was, 300)
			putCaret(t, e, tc.at, true)
			e.Revise(richtext.FromPlain(tc.is))
			start, end := e.Selection()
			if got := string([]rune(e.Text())[:e.Document().Offset(end)]); e.Text() != tc.is || got != tc.after || start != end {
				t.Errorf("it holds %q with the caret after %q, want %q after %q", e.Text(), got, tc.is, tc.after)
			}
			if e.Undo(); e.Text() != tc.was {
				t.Errorf("undone it holds %q", e.Text())
			}
		})
	}
}

func TestABlockEditorThatIsOnlyReadKeepsItsText(t *testing.T) {
	const text = "- [ ] one\n- two\n"
	e, r := blockEditor(t, "", 400)
	e.SetMarkdown(true)
	e.SetDocument(richtext.ReadMarkdown(text))
	e.SetReadOnly(true)
	for _, at := range []int{0, 1, 4, 7} {
		e.SetCaret(at)
		r.Type('x')
		for _, a := range []KeyAction{KeyBackspace, KeyDelete, KeyEnter} {
			e.KeyAction(a, 0)
		}
		e.TrapTab(FocusForward)
	}
	e.PasteContent(mediatype.Markdown, []byte("no"))
	if got := e.Document().Markdown(); got != text {
		t.Errorf("the text is %q", got)
	}
	if st := e.a11yContent(A11yState{}); st.Editable {
		t.Error("a screen reader is told that it can be written in")
	}
	e.SetCaret(0)
	e.KeyAction(KeyRight, ModShift)
	if got, _ := e.SelectedText(); got == "" {
		t.Error("nothing of it can be selected")
	}
}
