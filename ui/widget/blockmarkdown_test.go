package widget

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const editorW, editorH = 400, 600

// markdownEditor is an editor of the Markdown src, focused, in a window.
func markdownEditor(t *testing.T, src string) (*BlockEditor, *Router, *clipboardHost) {
	t.Helper()
	e := NewBlockEditor(TextFace{Font: entryFace(t), Px: 14}, 0)
	e.SetMarkdown(true)
	e.SetDocument(richtext.ReadMarkdown(src))
	host := &clipboardHost{present: true}
	SetSurfaceHost(e, host)
	r := &Router{Root: e}
	relay(t, e)
	if err := r.SetFocus(e); err != nil {
		t.Fatal(err)
	}
	return e, r, host
}

func relay(t *testing.T, e *BlockEditor) {
	t.Helper()
	arrangeTree(t, e, editorW, editorH)
}

func putCaret(t *testing.T, e *BlockEditor, part string, end bool) {
	t.Helper()
	i := strings.Index(e.Text(), part)
	if i < 0 {
		t.Fatalf("no %q in %q", part, e.Text())
	}
	at := len([]rune(e.Text()[:i]))
	if end {
		at += len([]rune(part))
	}
	e.SetCaret(at)
}

func TestMarkdownTypedFormats(t *testing.T) {
	for _, tc := range []struct{ typed, want string }{
		{"# Title", "# Title\n"},
		{"- one\ntwo", "- one\n- two\n"},
		{"1. one\ntwo\n\nafter", "1. one\n2. two\n\nafter\n"},
		{"[ ] buy", "- [ ] buy\n"},
		{"> said", "> said\n"},
		{"a **bold** word", "a **bold** word\n"},
		{"a `code` word", "a `code` word\n"},
		{"---\nx", "---\n\nx\n"},
		{"a * b", "a * b\n"},
	} {
		t.Run(tc.typed, func(t *testing.T) {
			e, r, _ := markdownEditor(t, "")
			for _, c := range tc.typed {
				if c == '\n' {
					r.KeyAction(KeyEnter, 0)
					continue
				}
				r.Type(c)
			}
			if got := e.Document().Markdown(); got != tc.want {
				t.Errorf("typing %q writes %q, want %q", tc.typed, got, tc.want)
			}
		})
	}
}

func TestMarkdownTypedStaysTextInAnEditorOfNone(t *testing.T) {
	e, r := blockEditor(t, "", editorW)
	typeText(r, "# a **b**")
	if got := e.Text(); got != "# a **b**" || e.Document().Formatted() {
		t.Errorf("the text reads %q, formatted %v", got, e.Document().Formatted())
	}
}

func TestUndoTakesBackTheFormattingBeforeTheTyping(t *testing.T) {
	e, r, _ := markdownEditor(t, "")
	typeText(r, "# ")
	if e.Document().Block(0).Kind != richtext.Heading1 {
		t.Fatal("the mark typed made no heading")
	}
	e.Undo()
	if b := e.Document().Block(0); b.Kind != richtext.Paragraph || b.Text() != "# " {
		t.Errorf("undo leaves %q of kind %d, want the mark as typed", b.Text(), b.Kind)
	}
}

func TestTabNestsItemsAndLeavesOtherTextToTheFocus(t *testing.T) {
	e, r, _ := markdownEditor(t, "- one\n- two\n\ntext\n")
	putCaret(t, e, "two", true)
	if !e.TrapTab(FocusForward) {
		t.Fatal("Tab in an item moves the focus")
	}
	if got, want := e.Document().Markdown(), "- one\n  - two\n\ntext\n"; got != want {
		t.Errorf("Tab writes %q, want %q", got, want)
	}
	e.TrapTab(FocusBackward)
	if got, want := e.Document().Markdown(), "- one\n- two\n\ntext\n"; got != want {
		t.Errorf("Shift+Tab writes %q, want %q", got, want)
	}
	putCaret(t, e, "text", true)
	if e.TrapTab(FocusForward) {
		t.Error("Tab in a paragraph stays in the editor")
	}
	_ = r
}

func TestTabAndEnterWalkATable(t *testing.T) {
	e, r, _ := markdownEditor(t, "| a | b |\n|---|---|\n| c | d |\n")
	e.SetCaret(0)
	e.TrapTab(FocusForward)
	if got, _ := e.SelectedText(); got != "b" {
		t.Errorf("Tab selects %q, want the next cell", got)
	}
	r.KeyAction(KeyEnter, 0)
	r.Type('!')
	if got := e.Document().Block(0).Text(); got != "a\tb\nc\td!" {
		t.Errorf("Enter then typing gives %q, want the cell below typed in", got)
	}
	e.TrapTab(FocusForward)
	if got := e.Document().Block(0).Rows(); got != 3 {
		t.Errorf("Tab past the last cell leaves %d rows, want one more", got)
	}
	r.KeyAction(KeyEnter, 0)
	if e.Document().Len() != 2 || e.caret.Block != 1 {
		t.Errorf("Enter in the last row leaves %d blocks, the caret in %d", e.Document().Len(), e.caret.Block)
	}
}

func TestTheCaretMovesDownThroughATableByItsColumn(t *testing.T) {
	e, r, _ := markdownEditor(t, "top\n\n| a | b |\n|---|---|\n| c | d |\n\nend\n")
	putCaret(t, e, "b", false)
	r.KeyAction(KeyDown, 0)
	if got := string(e.runes(1)[e.caret.Offset]); got != "d" {
		t.Errorf("Down from b goes before %q", got)
	}
	r.KeyAction(KeyDown, 0)
	if e.caret.Block != 2 {
		t.Errorf("Down from the last row goes to block %d", e.caret.Block)
	}
	r.KeyAction(KeyUp, 0)
	if got := string(e.runes(1)[e.caret.Offset]); got != "d" {
		t.Errorf("Up from below goes before %q, want the last row in the same column", got)
	}
}

func TestATasksBoxAndCtrlEnterTickIt(t *testing.T) {
	e, r, _ := markdownEditor(t, "- [ ] buy\n- [ ] sell\n")
	b := e.places[0].row.check.Bounds()
	at := Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	r.Press(evdev.BTNLeft, at, 0, 0)
	r.Release(evdev.BTNLeft, at, 0)
	if got, want := e.Document().Markdown(), "- [x] buy\n- [ ] sell\n"; got != want {
		t.Fatalf("a press on the box writes %q, want %q", got, want)
	}
	if r.Focused() != Widget(e) {
		t.Error("the box took the keyboard")
	}
	putCaret(t, e, "sell", false)
	if !e.TakeKey(xkb.KeyReturn, ModCtrl) {
		t.Fatal("Ctrl+Enter in a task is not taken")
	}
	if got, want := e.Document().Markdown(), "- [x] buy\n- [x] sell\n"; got != want {
		t.Errorf("Ctrl+Enter writes %q, want %q", got, want)
	}
	e.SetEnabled(false)
	e.places[0].row.check.Toggle()
	if got, want := e.Document().Markdown(), "- [x] buy\n- [x] sell\n"; got != want || !e.places[0].row.check.Checked() {
		t.Errorf("a disabled editor's box writes %q", got)
	}
}

func TestChordsFormatAndLeaveTheOthers(t *testing.T) {
	e, _, _ := markdownEditor(t, "word\n")
	e.SelectAll()
	for _, tc := range []struct {
		sym  xkb.Keysym
		mods Mods
		want string
	}{
		{'b', ModCtrl, "**word**\n"},
		{'b', ModCtrl, "word\n"},
		{'e', ModCtrl, "`word`\n"},
		{'e', ModCtrl, "word\n"},
		{'X', ModCtrl | ModShift, "~~word~~\n"},
		{'X', ModCtrl | ModShift, "word\n"},
		{'2', ModCtrl | ModAlt, "## word\n"},
		{'0', ModCtrl | ModAlt, "word\n"},
	} {
		if !e.TakeKey(tc.sym, tc.mods) {
			t.Fatalf("%c is not taken", rune(tc.sym))
		}
		if got := e.Document().Markdown(); got != tc.want {
			t.Errorf("%c writes %q, want %q", rune(tc.sym), got, tc.want)
		}
	}
	if e.TakeKey('k', ModCtrl) {
		t.Error("Ctrl+K is taken though nothing asks for a link")
	}
	if e.TakeKey('s', ModCtrl) {
		t.Error("Ctrl+S is taken")
	}
}

func TestTheSlashOffersBlocksAndTakesOneAsOneStep(t *testing.T) {
	e, r, host := markdownEditor(t, "")
	e.SetCompletions(e.SlashCompletion())
	typeText(r, "/")
	if len(host.popovers) != 1 || !e.offer.open() {
		t.Fatalf("typing / opened %d lists", len(host.popovers))
	}
	typeText(r, "h2")
	if it, _ := e.offer.list.Highlighted(); it.Label != "Heading 2" {
		t.Fatalf("/h2 offers %q first", it.Label)
	}
	if !e.TakeKey(xkb.KeyReturn, 0) {
		t.Fatal("Enter does not take what is offered")
	}
	if b := e.Document().Block(0); b.Kind != richtext.Heading2 || b.Len() != 0 {
		t.Errorf("the block is of kind %d holding %q", b.Kind, b.Text())
	}
	if e.offer.open() || host.closed != 1 {
		t.Error("the list stays open")
	}
	e.Undo()
	if got := e.Text(); got != "/h2" {
		t.Errorf("undo leaves %q, want what was typed", got)
	}
}

func TestTheSlashOffersInABlockNoLayoutHasReached(t *testing.T) {
	e, r, host := markdownEditor(t, "one\n")
	e.SetCompletions(e.SlashCompletion())
	putCaret(t, e, "one", true)
	above := shownText(e, 0).Bounds()
	r.KeyAction(KeyEnter, 0)
	typeText(r, "/")
	if len(host.popovers) != 1 || !e.offer.open() {
		t.Fatalf("typing / right after Enter opened %d lists", len(host.popovers))
	}
	if at := host.popoverAnchors[0].Bounds(); at.Y < above.Y+above.H-1 {
		t.Errorf("before the layout it hangs from %v, want under %v", at, above)
	}
	relay(t, e)
	want := shownText(e, 1).Bounds()
	if at := host.popoverAnchors[0].Bounds(); at.X != want.X || at.Y != want.Y {
		t.Errorf("laid out it hangs from %v, want the block at %v", at, want)
	}
}

func TestATriggerOffersOnlyAtTheStartOfAWordAndUntilDeclined(t *testing.T) {
	picked := ""
	e, r, _ := markdownEditor(t, "")
	e.SetCompletions(BlockCompletion{Trigger: "@", Find: func(q string, show func([]CommandGroup)) {
		var items []CommandItem
		for _, name := range []string{"Ada", "Grace"} {
			if strings.HasPrefix(name, q) {
				items = append(items, CommandItem{Label: name, OnSelect: func() {
					picked = name
					l, err := richtext.LinkTo("lys:person/" + name)
					if err != nil {
						t.Fatal(err)
					}
					e.InsertLink(l, name)
				}})
			}
		}
		show([]CommandGroup{{Items: items}})
	}})
	typeText(r, "mail@")
	if e.offer.open() {
		t.Error("an address offers people")
	}
	typeText(r, " @")
	if !e.offer.open() {
		t.Fatal("@ offers no one")
	}
	if !e.TakeKey(xkb.KeyEscape, 0) || e.offer.open() {
		t.Fatal("Escape does not close the list")
	}
	typeText(r, "G")
	if e.offer.open() {
		t.Error("the list declined opens again for the same trigger")
	}
	typeText(r, " @G")
	if !e.TrapTab(FocusForward) || picked != "Grace" {
		t.Fatalf("Tab picked %q", picked)
	}
	if got, want := e.Document().Markdown(), "mail@ @G [Grace](lys:person/Grace)\n"; got != want {
		t.Errorf("the pick writes %q, want %q", got, want)
	}
	typeText(r, " @")
	r.KeyAction(KeyHome, 0)
	if e.offer.open() {
		t.Error("the list stays open though the caret left")
	}
}

func TestWhatIsFoundLaterIsOfferedUnlessMoreWasTyped(t *testing.T) {
	e, r, host := markdownEditor(t, "")
	var asked []string
	var answers []func([]CommandGroup)
	e.SetCompletions(BlockCompletion{Trigger: "[[", Find: func(q string, show func([]CommandGroup)) {
		asked, answers = append(asked, q), append(answers, show)
	}})
	item := func(label string) []CommandGroup {
		return []CommandGroup{{Items: []CommandItem{{Label: label, OnSelect: func() { e.Insert(label) }}}}}
	}
	typeText(r, "[[ab")
	if want := []string{"", "a", "ab"}; !slices.Equal(asked, want) || len(host.popovers) != 0 {
		t.Fatalf("it looks for %q and opened %d lists, want %q and none", asked, len(host.popovers), want)
	}
	answers[2](item("Abbey"))
	answers[0](item("Late"))
	if it, ok := e.offer.list.Highlighted(); !ok || it.Label != "Abbey" {
		t.Fatalf("it offers %+v, want what the last text finds", it)
	}
	typeText(r, "b")
	if !e.TakeKey(xkb.KeyReturn, 0) || e.Text() != "Abbey" {
		t.Errorf("taken it is %q", e.Text())
	}
	answers[3](item("Late"))
	if e.offer.open() {
		t.Error("what comes after the pick opens a list")
	}
	typeText(r, " [[x")
	r.KeyAction(KeyHome, 0)
	answers[len(answers)-1](item("Late"))
	if e.offer.open() {
		t.Error("what comes after the caret left opens a list")
	}
}

func TestASuggestionIsTakenByTabAloneAndGoesWithTheNextEdit(t *testing.T) {
	taken := 0
	suggest := func(t *testing.T) (*BlockEditor, *Router) {
		e, r, _ := markdownEditor(t, "see this")
		r.KeyAction(KeyEnd, 0)
		e.Suggest(len("this"), CommandItem{Label: "Better", OnSelect: func() { taken++ }})
		if !e.offer.open() {
			t.Fatal("it is not offered")
		}
		return e, r
	}
	e, _ := suggest(t)
	if !e.TrapTab(FocusForward) || taken != 1 || e.offer.open() || e.Text() != "see this" {
		t.Errorf("Tab took it %d times and leaves %q", taken, e.Text())
	}
	for name, do := range map[string]func(*BlockEditor, *Router){
		"typing":  func(_ *BlockEditor, r *Router) { typeText(r, "x") },
		"a move":  func(_ *BlockEditor, r *Router) { r.KeyAction(KeyLeft, 0) },
		"Escape":  func(e *BlockEditor, _ *Router) { e.TakeKey(xkb.KeyEscape, 0) },
		"another": func(e *BlockEditor, _ *Router) { e.SetDocument(richtext.Doc{}) },
	} {
		e, r := suggest(t)
		if e.TakeKey(xkb.KeyReturn, 0) || !e.offer.open() {
			t.Fatal("Enter is taken from the text")
		}
		if do(e, r); e.offer.open() {
			t.Errorf("it stays through %s", name)
		}
	}
	if taken != 1 {
		t.Errorf("it was taken %d times", taken)
	}
}

func TestTheBarStandsOverAPointersSelectionAndFormatsIt(t *testing.T) {
	e, r, host := markdownEditor(t, "one two\n")
	b := shownText(e, 0).Bounds()
	r.Press(evdev.BTNLeft, Point{X: b.X, Y: b.Y + 5}, 0, 0)
	r.Move(Point{X: b.X + b.W, Y: b.Y + 5})
	if len(host.popovers) != 0 {
		t.Error("the bar opens before the button is let go")
	}
	r.Release(evdev.BTNLeft, Point{X: b.X + b.W, Y: b.Y + 5}, 0)
	if len(host.popovers) != 1 || !host.opts[0].NoGrab {
		t.Fatalf("the selection opened %d bars", len(host.popovers))
	}
	e.bar.marks[0].button.OnClick()
	if got := e.Document().Markdown(); got != "**one two**\n" {
		t.Errorf("the bar's first button writes %q", got)
	}
	if e.bar.close == nil || !e.bar.marks[0].button.Active() {
		t.Error("the bar went, or does not show the text bold")
	}
	e.SetCaret(0)
	if e.bar.close != nil || host.closed != 1 {
		t.Error("the bar stays without a selection")
	}
}

func TestTheBarAndTheListGoWithTheTextAsItScrolls(t *testing.T) {
	const viewH = 120
	for name, open := range map[string]func(*BlockEditor, *Router){
		"the bar": func(e *BlockEditor, _ *Router) {
			putCaret(t, e, "line 3", false)
			e.Select(e.doc.Offset(e.caret), e.doc.Offset(e.caret)+4)
			e.openBar()
		},
		"the list": func(e *BlockEditor, r *Router) {
			putCaret(t, e, "line 3", true)
			typeText(r, " /")
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, r, host := markdownEditor(t, strings.Repeat("a line\n\n", 3)+"line 3\n\n"+strings.Repeat("a line\n\n", 30))
			e.SetCompletions(e.SlashCompletion())
			scroll := NewScroll(e)
			scroll.VerticalOnly, scroll.FillX = true, true
			lay := func(y int) render.Rect {
				scroll.SetOffset(0, y)
				arrangeStill(t, scroll, editorW, viewH)
				return host.popoverAnchors[0].Bounds()
			}
			SetSurfaceHost(scroll, host)
			arrangeStill(t, scroll, editorW, viewH)
			open(e, r)
			if len(host.popoverAnchors) != 1 {
				t.Fatalf("%d popovers", len(host.popoverAnchors))
			}
			at := lay(0)
			if at.Empty() {
				t.Fatal("it hangs from nothing")
			}
			if got := lay(10); got != at.Shifted(0, -10) {
				t.Errorf("scrolled by 10 it is at %v, was at %v", got, at)
			}
			if got := lay(at.Y + 3*viewH); got.Y != 0 || got.X != at.X {
				t.Errorf("above what shows it is at %v, want the top edge", got)
			}
			if got := lay(0); got != at {
				t.Errorf("scrolled back it is at %v, was at %v", got, at)
			}
			if host.closed != 0 {
				t.Error("scrolling closed it")
			}
		})
	}
}

func TestTheSlashListShowsTheIconsItIsGiven(t *testing.T) {
	e, _, _ := markdownEditor(t, "")
	items := func() (all []CommandItem) {
		for _, g := range e.SlashCommands("") {
			all = append(all, g.Items...)
		}
		return all
	}
	for _, it := range items() {
		if it.Icon != nil {
			t.Errorf("%q has an icon nobody gave", it.Label)
		}
	}
	icons := map[Widget]BlockWord{}
	e.SetIcons(func(w BlockWord) *Icon {
		icon := NewThemeIcon("some", 16)
		icons[icon] = w
		return icon
	})
	all := items()
	for _, it := range all {
		if word, there := icons[it.Icon.(*Box).Children()[0]]; !there || word.String() != it.Label {
			t.Errorf("%q is led by the icon of %q", it.Label, word)
		}
	}
	if len(icons) != len(all) {
		t.Errorf("%d icons for %d rows", len(icons), len(all))
	}
}

func TestTheSlashFindsABlockByAnyOfItsNames(t *testing.T) {
	e, _, _ := markdownEditor(t, "")
	for query, want := range map[string]string{
		"": "Text", "todo": "Checklist", "checkbox": "Checklist", "h3": "Heading 3", ">": "Quote", "hr": "Divider", "table": "Table",
		"numb": "Numbered List", "list": "Bulleted List", "zebra": "",
	} {
		got := ""
		if groups := e.SlashCommands(query); len(groups) > 0 {
			got = groups[0].Items[0].Label
		}
		if got != want {
			t.Errorf("/%s offers %q first, want %q", query, got, want)
		}
	}
}

func TestTheBarSaysWhatIsSelected(t *testing.T) {
	for text, want := range map[string]string{
		"one\n\ntwo\n": "Text", "## one\n\n## two\n": "Heading 2", "# one\n\ntwo\n": "Turn Into", "> one\n": "Quote",
	} {
		e, _, _ := markdownEditor(t, text)
		e.Select(0, len([]rune(e.Text())))
		e.newBar()
		if got := e.bar.kind.Text(); got != want {
			t.Errorf("of %q it says %q, want %q", text, got, want)
		}
	}
}

type fakeSpelling struct{}

func (fakeSpelling) Misspelled(text string) []RuneRange {
	var out []RuneRange
	for from := 0; ; {
		i := strings.Index(text[from:], "thw")
		if i < 0 {
			return out
		}
		out = append(out, RuneRange{Start: from + i, End: from + i + 3})
		from += i + 3
	}
}

func (fakeSpelling) Suggest(string) []string { return []string{"the"} }

func wavy(l *RichLabel) []string {
	var out []string
	for _, r := range l.runs {
		if r.Style.UnderlineStyle == render.DecorationWavy {
			out = append(out, r.Text)
		}
	}
	return out
}

func TestMisspelledWordsAreToldOfOnceTheCaretLeavesThem(t *testing.T) {
	e, r, host := markdownEditor(t, "thw `thw`\n")
	e.SetSpelling(fakeSpelling{})
	if got := wavy(shownText(e, 0)); !slices.Equal(got, []string{"thw"}) {
		t.Fatalf("underlined %q, want the word outside code", got)
	}
	r.KeyAction(KeyEnd, 0)
	r.KeyAction(KeyEnter, 0)
	typeText(r, "thw")
	relay(t, e)
	if got := wavy(shownText(e, 1)); got != nil {
		t.Errorf("the word being typed is underlined: %q", got)
	}
	typeText(r, " ")
	if got := wavy(shownText(e, 1)); !slices.Equal(got, []string{"thw"}) {
		t.Errorf("the word typed is not underlined: %q", got)
	}
	e.SetCaret(1)
	e.OpenContextMenu(e.ContextMenuPoint())
	items := host.menus[0]
	i := slices.IndexFunc(items, func(it MenuItem) bool { return it.Label == "the" })
	if i < 0 {
		t.Fatal("the menu suggests nothing for the misspelled word")
	}
	items[i].OnClick()
	if got := e.Document().Block(0).Text(); got != "the thw" {
		t.Errorf("the suggestion leaves %q", got)
	}
}

func TestCopyOffersMarkdownHTMLAndText(t *testing.T) {
	e, _, host := markdownEditor(t, "a **b**\n")
	if CopySelection(e, host) {
		t.Fatal("nothing selected lands on the clipboard")
	}
	if _, ok := e.SelectedContent(); ok {
		t.Fatal("nothing selected copies something")
	}
	e.SelectAll()
	c, ok := e.SelectedContent()
	if !ok {
		t.Fatal("the selection copies nothing")
	}
	for mime, want := range map[string]string{mediatype.Markdown: "a **b**", mediatype.HTML: "<b>b</b>", mediatype.Text: "a b"} {
		data, err := c.Bytes(mime)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s holds %q, want %q in it", mime, data, want)
		}
	}
	if !CopySelection(e, host) || host.held != "a b" {
		t.Errorf("the clipboard holds %q as text", host.held)
	}
}

func TestAPasteTakesMarkdownPicturesAndLinks(t *testing.T) {
	e, _, _ := markdownEditor(t, "")
	e.PasteContent(mediatype.Markdown, []byte("- a\n- **b**\n"))
	if got, want := e.Document().Markdown(), "- a\n- **b**\n"; got != want {
		t.Errorf("Markdown pastes as %q, want %q", got, want)
	}
	if slices.Contains(e.PasteMimes(), mediatype.PNG) {
		t.Error("a picture is taken though nothing stores it")
	}
	var stored string
	e.OnPastePicture = func(mime string, data []byte) { stored = mime + " " + string(data) }
	if !slices.Contains(e.PasteMimes(), mediatype.PNG) {
		t.Fatal("no picture is taken")
	}
	e.PasteContent(mediatype.PNG, []byte("pixels"))
	if stored != mediatype.PNG+" pixels" {
		t.Errorf("the picture went on as %q", stored)
	}

	e.SetDocument(richtext.Doc{})
	var asked richtext.Link
	e.OnPasteLink = func(l richtext.Link) { asked = l }
	e.PasteContent(transfer.TextMimes()[0], []byte("https://a.example/x"))
	e.Insert("!")
	if asked.String() != "https://a.example/x" {
		t.Fatalf("the link told of is %q", asked)
	}
	if !e.SetLinkText(asked, "A page") {
		t.Fatal("the link is not found again")
	}
	if got, want := e.Document().Markdown(), "[A page](https://a.example/x)!\n"; got != want || e.caret.Offset != 7 {
		t.Errorf("titled, it writes %q with the caret at %d, want %q", got, e.caret.Offset, want)
	}
	if e.SetLinkText(asked, "Again") {
		t.Error("a link with a title takes another")
	}
	e.SelectAll()
	e.PasteContent(transfer.TextMimes()[0], []byte("https://b.example"))
	if got, want := e.Document().Markdown(), "[A page!](https://b.example)\n"; got != want {
		t.Errorf("a link pasted over text writes %q, want %q", got, want)
	}
}

func TestCtrlAndAPressOpenALink(t *testing.T) {
	e, _, _ := markdownEditor(t, "[link](https://a.example)\n")
	var opened []string
	e.OnOpenLink = func(l richtext.Link) { opened = append(opened, l.String()) }
	b := shownText(e, 0).Bounds()
	at := Point{X: b.X + 6, Y: b.Y + 5}
	e.HoldMods(0)
	e.PressAt(at)
	if opened != nil {
		t.Fatalf("a plain press opened %q", opened)
	}
	e.HoldMods(ModCtrl)
	e.PressAt(at)
	if !slices.Equal(opened, []string{"https://a.example"}) {
		t.Errorf("Ctrl and a press opened %q", opened)
	}
}

func TestCodeShowsItsTabsAndColoursAndKeepsTheCaret(t *testing.T) {
	e, r, _ := markdownEditor(t, "```x\n\ta\nb\n```\n")
	red := render.RGB(255, 0, 0)
	e.SetCode(CodeLook{
		Lookup: func(name string) (Highlighter, bool) { return firstRune{}, name == "x" },
		Scheme: func(*Theme) TextScheme { return TextScheme{"c": {Color: red}} },
	})
	l := e.places[0].row.body.(*codeBody).label
	if got := l.Text(); got != " a\u2028b" {
		t.Fatalf("the code shows as %q", got)
	}
	coloured := 0
	for _, run := range l.runs {
		if run.Style.Color == red {
			coloured++
		}
	}
	if coloured != 2 {
		t.Errorf("%d runs are coloured, want the first of each line", coloured)
	}
	putCaret(t, e, "b", false)
	r.KeyAction(KeyUp, 0)
	if e.caret.Offset != 0 {
		t.Errorf("Up from the second line's start goes to rune %d", e.caret.Offset)
	}
	if x, _, _ := l.caretAt(1); x-l.content.X < 3*7 {
		t.Errorf("a tab is %dpx wide", x-l.content.X)
	}
}

type firstRune struct{}

func (firstRune) Highlight([]rune, int) ([]TextSpan, int) {
	return []TextSpan{{Start: 0, End: 1, Class: "c"}}, 0
}

func TestAPictureIsAskedForOnceItShows(t *testing.T) {
	e := NewBlockEditor(TextFace{Font: entryFace(t), Px: 14}, 0)
	var asked []string
	e.OnPictureShown = func(p richtext.Picture) { asked = append(asked, p.URL()) }
	e.SetDocument(richtext.ReadMarkdown("![A cat](cat.png)\n"))
	if asked != nil {
		t.Fatal("the picture is asked for before it shows")
	}
	relay(t, e)
	if !slices.Equal(asked, []string{"cat.png"}) {
		t.Fatalf("asked for %q", asked)
	}
	p := e.Document().Pictures()[0]
	e.SetPictureImage(p, image.NewRGBA(image.Rect(0, 0, 40, 20)))
	relay(t, e)
	if got := shownPicture(e, 0).drawn(); got.W != 40 || got.H != 20 {
		t.Errorf("the picture shows %dx%d", got.W, got.H)
	}
}

func TestALargeDocumentBuildsOnlyWhatItsScrollReaches(t *testing.T) {
	e := NewBlockEditor(TextFace{Font: entryFace(t), Px: 14}, 0)
	e.SetMarkdown(true)
	e.SetDocument(richtext.ReadMarkdown(strings.Repeat("a line of text\n\n", 2000)))
	s := NewScroll(e)
	s.VerticalOnly = true
	arrangeTree(t, s, editorW, editorH)
	built := func() int {
		n := 0
		for _, p := range e.places {
			if p.row != nil {
				n++
			}
		}
		return n
	}
	if n := built(); n == 0 || n > 200 {
		t.Fatalf("%d of %d blocks are built", n, len(e.places))
	}
	r := &Router{Root: s}
	if err := r.SetFocus(e); err != nil {
		t.Fatal(err)
	}
	was := e.places[1].row
	r.Type('x')
	if e.places[1].row != was {
		t.Error("typing in the first block built the second anew")
	}
}

func TestAnInputMethodReadsNearTheCaretOfALargeDocument(t *testing.T) {
	e, _, _ := markdownEditor(t, strings.Repeat("ab\n\n", 200))
	e.moveTo(richtext.Pos{Block: 100, Offset: 1}, richtext.Pos{Block: 100, Offset: 1})
	s, cursor, anchor := e.IMESurrounding(8)
	if s[:cursor] != "ab\na" || cursor != anchor {
		t.Errorf("reads %q before the caret", s[:cursor])
	}
	e.moveTo(richtext.Pos{Block: 100, Offset: 1}, richtext.Pos{Block: 2})
	if s, _, anchor := e.IMESurrounding(8); anchor < 0 || anchor > len(s) {
		t.Errorf("an anchor far off is at %d of %q", anchor, s)
	}
	n := len(e.places)
	e.moveTo(richtext.Pos{Block: 100, Offset: 1}, richtext.Pos{Block: 100, Offset: 1})
	e.IMEDelete(2, 0)
	if len(e.places) != n-1 || e.caret.Block != 99 {
		t.Errorf("deleting back over a line leaves %d blocks, the caret in %d", len(e.places), e.caret.Block)
	}
}

func TestAnEditorAtRestPaintsWithoutAllocating(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	e, _, _ := markdownEditor(t, "# Title\n\nText **bold**\n\n- [ ] task\n\n| a | b |\n|---|---|\n| c | d |\n\n> quote\n")
	pix := make([]byte, render.Stride(editorW)*editorH)
	cv := render.New(pix, render.Stride(editorW), editorW, editorH)
	e.Paint(cv)
	if n := testbuild.AllocsPerRun(50, func() { e.Paint(cv) }); n != 0 {
		t.Errorf("a frame at rest allocates %v times", n)
	}
}

func shownText(e *BlockEditor, i int) *RichLabel { return e.places[i].row.body.(*textBody).label }

func shownPicture(e *BlockEditor, i int) *blockPicture {
	return e.places[i].row.body.(*objectBody).picture
}
