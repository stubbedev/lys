package widget

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// handled is an editor of Markdown with handles, padded wide enough for them,
// its text drawn, and the router over it.
func handled(t *testing.T, src string) (*BlockEditor, *Router, *clipboardHost) {
	t.Helper()
	e, r, h := markdownEditor(t, src)
	loadCSS(t, "textview { padding: 10px 80px; }")
	e.SetHandles(true)
	arrangeTree(t, e, 600, 600)
	return e, r, h
}

// beside is the middle of a handle once the pointer is on block i.
func beside(e *BlockEditor, r *Router, i int, handle func(*BlockEditor) *Button) Point {
	b := e.places[i].Bounds()
	r.Move(Point{X: b.X + 5, Y: b.Y + b.H - 2})
	return middle(handle(e).Bounds())
}

func grip(e *BlockEditor) *Button { return e.handles.grip }
func plus(e *BlockEditor) *Button { return e.handles.add }

func TestAGripMovesItsBlock(t *testing.T) {
	for _, tc := range []struct {
		name, src  string
		block      int
		over, down int
		right      int
		want       string
	}{
		{"down", "one\n\ntwo\n\nthree\n", 0, 1, -1, 0, "two\n\none\n\nthree\n"},
		{"up", "one\n\ntwo\n\nthree\n", 2, 0, 0, 0, "three\n\none\n\ntwo\n"},
		{"an item with what stands in it", "- a\n  - b\n- c\n", 0, 2, -1, 0, "- c\n- a\n  - b\n"},
		{"into an item", "- a\n- b\n\nend\n", 2, 0, -1, 40, "- a\n\n  end\n- b\n"},
		{"to where it is", "one\n\ntwo\n", 0, 0, 0, 0, "one\n\ntwo\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, r, _ := handled(t, tc.src)
			from := beside(e, r, tc.block, grip)
			r.Press(evdev.BTNLeft, from, 0, NoInputTime)
			b := e.places[tc.over].Bounds()
			y := b.Y + e.places[tc.over].lead + 1
			if tc.down < 0 {
				y = b.Y + b.H - 1
			}
			to := Point{X: b.X + tc.right, Y: y}
			r.Move(to)
			if e.handles.drag == nil {
				t.Fatal("nothing is dragged")
			}
			r.Release(evdev.BTNLeft, to, NoInputTime)
			if got := e.Document().Markdown(); got != tc.want {
				t.Errorf("the text is\n%s\nwant\n%s", got, tc.want)
			}
			if got, _ := e.PickedBlocks(); e.doc.Block(got.From).Text() != richtext.ReadMarkdown(tc.src).Block(tc.block).Text() {
				t.Errorf("%v is picked", got)
			}
			if tc.want != tc.src && (!e.Undo() || e.Document().Markdown() != tc.src) {
				t.Errorf("undone it is\n%s", e.Document().Markdown())
			}
		})
	}
}

func TestAPressOnTheGripPicksTheBlockAndOpensItsMenu(t *testing.T) {
	e, r, h := handled(t, "one\n\ntwo\n")
	at := beside(e, r, 1, grip)
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Release(evdev.BTNLeft, at, NoInputTime)
	if got, ok := e.PickedBlocks(); !ok || got != (richtext.Blocks{From: 1, To: 2}) {
		t.Errorf("picked are %v, %v", got, ok)
	}
	if len(h.menus) != 1 {
		t.Fatalf("%d menus are open", len(h.menus))
	}
	labels := map[string]MenuItem{}
	for _, it := range h.menus[0] {
		labels[it.Label] = it
	}
	if !labels["Move Down"].Disabled || labels["Move Up"].Disabled {
		t.Error("the last block goes down, or not up")
	}
	labels["Delete"].OnClick()
	if got := e.Document().Markdown(); got != "one\n" {
		t.Errorf("deleted, the text is %q", got)
	}
}

func TestThePlusAddsABlockBelowAndOffersWhatItCanBe(t *testing.T) {
	e, r, h := handled(t, "one\n\ntwo\n")
	e.SetCompletions(e.SlashCompletion())
	at := beside(e, r, 0, plus)
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Release(evdev.BTNLeft, at, NoInputTime)
	if got := e.Text(); got != "one\n/\ntwo" {
		t.Errorf("the text is %q", got)
	}
	arrangeTree(t, e, 600, 600)
	if len(h.popovers) == 0 {
		t.Error("nothing is offered")
	}
}

func TestTheHandlesNeedRoomAndATextToWriteIn(t *testing.T) {
	e, r, _ := handled(t, "one\n")
	e.SetReadOnly(true)
	beside(e, r, 0, grip)
	if e.handles.at >= 0 {
		t.Error("a text that is only read has handles")
	}
	e.SetReadOnly(false)
	loadCSS(t, "textview { padding: 10px; }")
	arrangeTree(t, e, 600, 600)
	beside(e, r, 0, grip)
	if e.handles.at >= 0 {
		t.Error("handles stand on the text")
	}
}

func TestBlocksArePickedByKeys(t *testing.T) {
	type key struct {
		sym  xkb.Keysym
		mods Mods
	}
	esc, up, down, del := key{xkb.KeyEscape, 0}, key{xkb.KeyUp, 0}, key{xkb.KeyDown, 0}, key{xkb.KeyBackSpace, 0}
	more := key{xkb.KeyDown, ModShift}
	moveUp, moveDown := key{xkb.KeyUp, ModCtrl | ModShift}, key{xkb.KeyDown, ModCtrl | ModShift}
	const src = "one\n\ntwo\n\nthree\n"
	for _, tc := range []struct {
		name string
		keys []key
		want string
		// picked is the text of the blocks that are, "" for none.
		picked string
	}{
		{"Escape picks the block", []key{esc}, src, "one"},
		{"and lets go of it", []key{esc, esc}, src, ""},
		{"arrows go to others", []key{esc, down, down, up}, src, "two"},
		{"not past the end", []key{esc, down, down, down}, src, "three"},
		{"Shift takes more", []key{esc, more}, src, "one two"},
		{"moving a picked one", []key{esc, moveDown}, "two\n\none\n\nthree\n", "one"},
		{"moving several", []key{esc, down, more, moveUp}, "two\n\nthree\n\none\n", "two three"},
		{"moving where the caret is", []key{moveDown, moveDown}, "two\n\nthree\n\none\n", ""},
		{"deleting", []key{esc, down, del}, "one\n\nthree\n", "three"},
		{"copying", []key{esc, {'d', ModCtrl}}, "one\n\none\n\ntwo\n\nthree\n", "one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, _ := handled(t, src)
			e.SetCaret(0)
			for _, k := range tc.keys {
				if !e.TakeKey(k.sym, k.mods) {
					t.Fatalf("%x is not taken", k.sym)
				}
			}
			if got := e.Document().Markdown(); got != tc.want {
				t.Errorf("the text is %q, want %q", got, tc.want)
			}
			r, _ := e.PickedBlocks()
			var picked []string
			for i := r.From; i < r.To; i++ {
				picked = append(picked, e.doc.Block(i).Text())
			}
			if got := strings.Join(picked, " "); got != tc.picked {
				t.Errorf("%q is picked, want %q", got, tc.picked)
			}
		})
	}
}

func TestTypingInPickedBlocksWritesNothing(t *testing.T) {
	e, r, h := handled(t, "one\n")
	e.TakeKey(xkb.KeyEscape, 0)
	r.Type('x')
	if got := e.Text(); got != "one" {
		t.Errorf("the text is %q", got)
	}
	if !e.TakeKey(' ', 0) || len(h.menus) != 1 {
		t.Error("Space opens no menu")
	}
}

func TestWithoutHandlesEscapeAndArrowsAreTheWindows(t *testing.T) {
	e, _, _ := markdownEditor(t, "one\n\ntwo\n")
	if e.TakeKey(xkb.KeyEscape, 0) || e.TakeKey(xkb.KeyDown, ModCtrl|ModShift) {
		t.Error("an editor without handles picks blocks")
	}
}

func TestAPageSaysWhatGoesWhere(t *testing.T) {
	titled := &BlockPage{Title: "Untitled"}
	for _, tc := range []struct {
		name   string
		page   *BlockPage
		blocks []richtext.Block
		hints  []string
	}{
		{"a new page", titled, []richtext.Block{{Kind: richtext.Heading1}, {}}, []string{"Untitled", "Write"}},
		{"one with a title", titled, []richtext.Block{{Kind: richtext.Heading1, Spans: []richtext.Span{{Text: "Plan"}}}, {}}, []string{"Untitled", "Write"}},
		{"one that says something", titled, []richtext.Block{{Kind: richtext.Heading1}, {Spans: []richtext.Span{{Text: "a"}}}}, []string{"Untitled", ""}},
		{"one with more lines", titled, []richtext.Block{{Kind: richtext.Heading1}, {}, {}}, []string{"Untitled", "", ""}},
		{"one without a title", titled, []richtext.Block{{}}, []string{"Write"}},
		{"text without a title", titled, []richtext.Block{{Kind: richtext.Bullet}}, []string{""}},
		{"what is no page", nil, []richtext.Block{{}}, []string{"Write"}},
		{"what is no page and says something", nil, []richtext.Block{{Spans: []richtext.Span{{Text: "a"}}}}, []string{""}},
		{"a heading that is no title", nil, []richtext.Block{{Kind: richtext.Heading1}, {}}, []string{"", ""}},
	} {
		e, _, _ := markdownEditor(t, "")
		if tc.page != nil {
			e.SetPage(*tc.page)
		}
		e.SetPlaceholder("Write")
		e.SetDocument(richtext.New(tc.blocks...))
		arrangeTree(t, e, 400, 400)
		for i, want := range tc.hints {
			if got := e.places[i].hint; got != want {
				t.Errorf("%s: block %d says %q, want %q", tc.name, i, got, want)
			}
			if _, hints := e.places[i].row.body.(*hintBody); hints != (want != "" && e.doc.Block(i).Len() == 0) {
				t.Errorf("%s: block %d hints: %v", tc.name, i, hints)
			}
		}
	}
}

func TestEnterInTheTitleGoesToTheLineUnderIt(t *testing.T) {
	e, r, _ := markdownEditor(t, "")
	e.SetPage(BlockPage{Title: "Untitled"})
	e.SetDocument(richtext.New(richtext.Block{Kind: richtext.Heading1}, richtext.Block{}))
	arrangeTree(t, e, 400, 400)
	for _, c := range "Plan" {
		r.Type(c)
	}
	e.KeyAction(KeyEnter, 0)
	r.Type('a')
	if got, want := e.Document().Markdown(), "# Plan\n\na\n"; got != want {
		t.Errorf("the text is %q, want %q", got, want)
	}
	e.KeyAction(KeyEnter, 0)
	if got := e.doc.Len(); got != 3 {
		t.Errorf("Enter under the title leaves %d blocks", got)
	}
}
