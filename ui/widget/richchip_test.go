package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const chipSource = "meet [Ada Lovelace](lys:contact/1) and [the page](https://a.example) today\n"

func withChips(t *testing.T, src string) *BlockEditor {
	t.Helper()
	e, _, _ := handled(t, src)
	e.SetLinkIcons(func(l richtext.Link) *Icon {
		if richtext.IsWeb(l.String()) {
			return nil
		}
		return NewThemeIcon("user", 14)
	})
	arrangeTree(t, e, 600, 600)
	return e
}

func TestALinkWithAnIconIsAChip(t *testing.T) {
	e := withChips(t, chipSource)
	l := shownText(e, 0)
	if len(l.chips) != 1 {
		t.Fatalf("%d chips show", len(l.chips))
	}
	icon, name := l.chips[0].Bounds(), l.SelectionBands(5, 17)
	if len(name) != 1 {
		t.Fatalf("the name is in %d parts", len(name))
	}
	if in := name[0]; icon.W != 14 || icon.X < in.X || icon.X+icon.W >= in.X+in.W {
		t.Errorf("the icon is at %v, the chip at %v", icon, in)
	}
	for at := range len([]rune(l.Text())) + 1 {
		x, top, h := l.caretAt(at)
		if got := l.RuneAt(Point{X: x, Y: top + h/2}); got != at {
			t.Errorf("a press where the caret stands before rune %d goes to %d", at, got)
		}
	}
	if got := e.Document().Markdown(); got != chipSource {
		t.Errorf("shown it is written %q", got)
	}
}

func TestAChipKeepsItsIconAndItsRowAsTextIsTyped(t *testing.T) {
	e := withChips(t, chipSource)
	icon := shownText(e, 0).chips[0]
	putCaret(t, e, "today", true)
	e.InsertRune('!')
	arrangeTree(t, e, 600, 600)
	if got := shownText(e, 0).chips; len(got) != 1 || got[0] != icon {
		t.Error("typing beside it makes the icon another")
	}
	l := shownText(e, 0)
	l.Arrange(render.Rect{W: 130, H: 200})
	if a, b := l.rowOf(6), l.rowOf(16); a != b {
		t.Errorf("a chip begins in row %d and ends in %d", a, b)
	}
}

func TestAWordThatIsATagStandsOnATintedPlate(t *testing.T) {
	const src = "go #home now [#no](https://a.example) `#no`\n"
	e, _, _ := handled(t, src)
	var asked string
	e.SetTags(func(text string) []RuneRange {
		asked = text
		return []RuneRange{{Start: 3, End: 8}}
	})
	arrangeTree(t, e, 600, 600)
	if strings.Contains(asked, "#no") {
		t.Errorf("it looks for tags in %q", asked)
	}
	l := shownText(e, 0)
	var on []string
	for _, r := range l.runs {
		if r.Style.Plate != 0 {
			on = append(on, r.Text)
		}
	}
	if !slices.Equal(on, []string{"#home"}) || len(l.chips) != 0 {
		t.Errorf("%q stand on a plate", on)
	}
	for at := range len([]rune(l.Text())) + 1 {
		x, top, h := l.caretAt(at)
		if got := l.RuneAt(Point{X: x, Y: top + h/2}); got != at {
			t.Errorf("a press where the caret stands before rune %d goes to %d", at, got)
		}
	}
	if got := e.Document().Markdown(); got != src {
		t.Errorf("shown it is written %q", got)
	}
}
