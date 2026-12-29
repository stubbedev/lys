package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const foldSource = "<details open>\n<summary>more</summary>\n\ninside\n\n- deeper\n\n</details>\n\nend\n"

func TestAFoldOpensAndCloses(t *testing.T) {
	e, r, _ := handled(t, foldSource)
	putCaret(t, e, "inside", true)
	at := middle(e.places[0].row.fold.Bounds())
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Release(evdev.BTNLeft, at, NoInputTime)
	if got, want := e.Document().Markdown(), strings.Replace(foldSource, " open", "", 1); got != want {
		t.Errorf("closed it is\n%s", got)
	}
	for i, want := range []bool{true, false, false, true} {
		if got := e.places[i].Visible(); got != want {
			t.Errorf("block %d shows: %v", i, got)
		}
	}
	if e.caret.Block != 0 {
		t.Errorf("the caret stays in block %d, which is hidden", e.caret.Block)
	}
	r.KeyAction(KeyDown, 0)
	if e.caret.Block != 3 {
		t.Errorf("Down goes to block %d", e.caret.Block)
	}
	r.KeyAction(KeyUp, 0)
	r.KeyAction(KeyEnd, 0)
	r.KeyAction(KeyDelete, 0)
	if got := e.Document().Markdown(); got != foldSource {
		t.Errorf("Delete at the end of a closed fold makes it\n%s\nwant it open and nothing gone", got)
	}
}

func TestWhatIsFoundInAClosedFoldShows(t *testing.T) {
	e, _, _ := handled(t, strings.Replace(foldSource, " open", "", 1))
	if which, of := e.Find("deeper", FindNext); which != 1 || of != 1 {
		t.Fatalf("it is found as %d of %d", which, of)
	}
	if !e.places[2].Visible() || !e.doc.Block(0).Open {
		t.Error("it stays hidden")
	}
}

func TestAClosedFoldMovesWhole(t *testing.T) {
	src := strings.Replace(foldSource, " open", "", 1)
	e, _, _ := handled(t, src)
	putCaret(t, e, "more", true)
	e.TakeKey(xkb.KeyEscape, 0)
	e.TakeKey(xkb.KeyDown, ModCtrl|ModShift)
	if got := e.Document().Markdown(); !strings.HasPrefix(got, "end\n\n<details>") || !strings.Contains(got, "- deeper\n\n</details>") {
		t.Errorf("it is\n%s", got)
	}
}

func TestACalloutIsMadeFromTheMenuAndChanged(t *testing.T) {
	e, _, _ := handled(t, "mind it\n")
	e.makeAlert(richtext.NoteAlert)
	if got := e.Document().Markdown(); got != "> [!NOTE]\n> mind it\n" {
		t.Fatalf("it is %q", got)
	}
	if e.caret.Block != 1 {
		t.Errorf("the caret is in block %d", e.caret.Block)
	}
	if c := e.places[0].callout; !c.first || c.last || c.alert != richtext.NoteAlert {
		t.Errorf("its head stands as %+v", c)
	}
	items := e.alertItems(1)
	if len(items) != 1 {
		t.Fatalf("%d items change it", len(items))
	}
	items[0].Items[3].OnClick()
	if got := e.Document().Markdown(); got != "> [!WARNING]\n> mind it\n" {
		t.Errorf("changed it is %q", got)
	}
}

func TestAContentsListFollowsTheHeadingsAndLeadsToThem(t *testing.T) {
	e, r, _ := handled(t, "# Title\n\n[TOC]\n\n## One\n\ntext\n\n### Two\n")
	list := e.places[1].row.body.(*objectBody).thing.(*contentsList)
	if len(list.headings) != 2 || list.headings[1].Under != 1 {
		t.Fatalf("it lists %+v", list.headings)
	}
	putCaret(t, e, "One", true)
	r.Type('!')
	if got := list.lines[0].Text(); got != "One!" {
		t.Errorf("after an edit it says %q", got)
	}
	arrangeTree(t, e, 600, 600)
	at := middle(list.lines[1].Bounds())
	e.HoverMove(at)
	if list.lines[0].HasClass(blockUnderPointer) || !list.lines[1].HasClass(blockUnderPointer) {
		t.Error("the line under the pointer is not the one marked")
	}
	e.SetHovered(false)
	if list.lines[1].HasClass(blockUnderPointer) {
		t.Error("the mark stays as the pointer leaves")
	}
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Release(evdev.BTNLeft, at, NoInputTime)
	if e.caret.Block != 4 {
		t.Errorf("a press on it leads to block %d", e.caret.Block)
	}
}

func TestAPlateHasTheSameAirOnBothSides(t *testing.T) {
	const code, called, card = "```\nx\n```", "> [!NOTE]\n> text", "[x](https://example.org/ \"card\")"
	for _, plate := range []string{code, called, card} {
		e, _, _ := handled(t, "one\n\n"+plate+"\n\ntwo\n\nthree\n")
		last := len(e.places) - 1
		above, below, text := e.places[1].lead, e.places[last-1].lead, e.places[last].lead
		if above != below || above <= text {
			t.Errorf("%q stands %d from the text above and %d from that below, and text %d from text", plate, above, below, text)
		}
		e, _, _ = handled(t, "# T\n\n## One\n\n"+plate+"\n")
		if got := e.places[2].lead; got != above {
			t.Errorf("%q stands %d under a heading, want %d", plate, got, above)
		}
	}
}

func TestTheSlashListShowsOnlyShortMarks(t *testing.T) {
	e, _, _ := handled(t, "")
	shown := map[string]string{}
	for _, g := range e.SlashCommands("") {
		for _, it := range g.Items {
			shown[it.Label] = it.Shortcut
		}
	}
	for word, want := range map[BlockWord]string{BlockWordHeading3: "###", BlockWordCallout: "", BlockWordContents: ""} {
		if got := shown[word.String()]; got != want {
			t.Errorf("%s shows %q, want %q", word, got, want)
		}
	}
	if found := e.SlashCommands("[!note]"); len(found) == 0 || found[0].Items[0].Label != BlockWordCallout.String() {
		t.Error("a callout is not found by its mark")
	}
}

func TestACardShowsItsTitleAndItsSite(t *testing.T) {
	e, r, _ := handled(t, "[The plan](https://www.example.org/x)\n")
	i := indexOfItem(e.menuAt(richtext.Pos{}), BlockWordCard)
	if i < 0 {
		t.Fatal("the menu of a link alone does not offer a card")
	}
	e.menuAt(richtext.Pos{})[i].OnClick()
	arrangeTree(t, e, 600, 600)
	card, ok := e.places[0].row.body.(*cardBody)
	if !ok {
		t.Fatalf("it shows as %T", e.places[0].row.body)
	}
	if got := card.site.Text(); got != "example.org" {
		t.Errorf("its site is %q", got)
	}
	r.KeyAction(KeyEnd, 0)
	r.Type('!')
	if got, want := e.Document().Markdown(), "[The plan!](https://www.example.org/x \"card\")\n"; got != want {
		t.Errorf("typed in it is %q", got)
	}
}

func indexOfItem(items []MenuItem, word BlockWord) int {
	return slices.IndexFunc(items, func(it MenuItem) bool { return it.Label == word.String() })
}
