package editing

import (
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// Cards show who a mention of somebody means (personcard.Cards).
type Cards interface {
	Rest(from widget.Widget, over widget.Boundser, who personcard.Who)
	Leave()
	Open(from widget.Widget, over widget.Boundser, who personcard.Who)
}

// meant is the person l leads to, false for a link to anything else.
func meant(l richtext.Link) (personcard.Who, bool) {
	a, err := link.Parse(l.String())
	if err != nil || a.Kind != link.Contact {
		return nil, false
	}
	return personcard.Contact(contactsapi.CardID(a.ID)), true
}

// offerCards has a rest of the pointer on a mention show who that is.
func (n *Note) offerCards() {
	cards := n.desk.cfg.Cards
	if cards == nil {
		return
	}
	n.Text.OnLinkHovered = func(l richtext.Link, over widget.Boundser) {
		if who, ok := meant(l); ok {
			cards.Rest(n.Text, over, who)
			return
		}
		cards.Leave()
	}
}

func (n *Note) personAtCaret() (personcard.Who, widget.Boundser, bool) {
	l, over, ok := n.Text.LinkAtCaret()
	if !ok || n.desk.cfg.Cards == nil {
		return nil, nil, false
	}
	who, ok := meant(l)
	return who, over, ok
}

// OnPerson reports whether the caret is in a mention of somebody.
func (n *Note) OnPerson() bool {
	_, _, ok := n.personAtCaret()
	return ok
}

// ShowPerson opens the card of whom the mention with the caret means.
func (n *Note) ShowPerson() {
	if who, over, ok := n.personAtCaret(); ok {
		n.desk.cfg.Cards.Open(n.Text, over, who)
	}
}
