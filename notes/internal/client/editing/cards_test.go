package editing

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// cardLog has what is asked of the cards.
type cardLog []string

func (c *cardLog) note(what string, who personcard.Who) {
	if id, ok := who.(personcard.Contact); ok {
		what += " " + string(id)
	}
	*c = append(*c, what)
}

func (c *cardLog) Rest(_ widget.Widget, _ widget.Boundser, who personcard.Who) {
	c.note("rest", who)
}

func (c *cardLog) Leave() { *c = append(*c, "leave") }

func (c *cardLog) Open(_ widget.Widget, _ widget.Boundser, who personcard.Who) {
	c.note("open", who)
}

func TestAMentionOfSomebodyHasTheirCard(t *testing.T) {
	const text = "# Trip\n\nask [Ada](lys:contact/b/1) about [it](https://example.org/)\n"
	h := newHarness(t)
	asked := &cardLog{}
	h.desk.cfg.Cards = asked
	n, _ := h.open(text)
	widget.ArrangeOwn(n.Root, render.Rect{W: 600, H: 400})
	for _, to := range []string{"lys:contact/b/1", "https://example.org/", "work/plan.md"} {
		l, err := richtext.LinkTo(to)
		if err != nil {
			t.Fatal(err)
		}
		n.Text.OnLinkHovered(l, n.Text)
	}
	n.Text.OnLinkHovered(richtext.Link{}, nil)
	for _, c := range []struct {
		caret  int
		person bool
	}{{len("Trip\nask A"), true}, {len("Trip\nask Ada ab"), false}, {len("Trip\nask Ada about i"), false}} {
		n.Text.SetCaret(c.caret)
		if n.OnPerson() != c.person {
			t.Errorf("at %d there is a person: %v, want %v", c.caret, !c.person, c.person)
		}
	}
	n.ShowPerson()
	n.Text.SetCaret(len("Trip\nask A"))
	n.ShowPerson()
	if want := []string{"rest b/1", "leave", "leave", "leave", "open b/1"}; !slices.Equal(*asked, want) {
		t.Errorf("the cards are asked %q, want %q", *asked, want)
	}
}

func TestWithoutContactsNobodyHasACard(t *testing.T) {
	n, _ := newHarness(t).open("ask [Ada](lys:contact/b/1)\n")
	n.Text.SetCaret(len("ask A"))
	n.ShowPerson()
	if n.OnPerson() || n.Text.OnLinkHovered != nil {
		t.Error("a card is offered without contacts")
	}
}
