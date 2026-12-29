package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ui/widget/richtext"
)

func TestAPointerOnALinkIsTold(t *testing.T) {
	e, r, _ := handled(t, "ask [Ada](lys:contact/b/1) about it\n")
	var told []string
	e.OnLinkHovered = func(l richtext.Link, over Boundser) {
		told = append(told, l.String())
		if !l.IsZero() && (over.Bounds().W == 0 || over.Bounds().X <= e.places[0].Bounds().X) {
			t.Errorf("the link is at %v", over.Bounds())
		}
	}
	at := func(offset int) Point {
		x, top, h := e.places[0].row.body.caretAt(offset)
		return Point{X: x + 1, Y: top + h/2}
	}
	for _, offset := range []int{1, 4, 5, 9, 4} {
		r.Move(at(offset))
	}
	e.edit(e.doc, e.caret)
	if want := []string{"lys:contact/b/1", "", "lys:contact/b/1", ""}; !slices.Equal(told, want) {
		t.Errorf("it tells %q, want %q", told, want)
	}
	if _, _, ok := e.LinkAtCaret(); ok {
		t.Error("a caret at the start is in the link")
	}
	e.SetCaret(5)
	if l, over, ok := e.LinkAtCaret(); !ok || l.String() != "lys:contact/b/1" || over.Bounds().W == 0 {
		t.Errorf("the caret is in %q", l)
	}
}
