package personcard

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/ui/widget"
)

// Who is somebody whose card opens over what is no widget to wrap: a Contact or
// an Address.
type Who interface {
	// find is them as the contacts have them, or false for nobody to show.
	find(ctx context.Context, c *Cards) (somebody, bool, error)
	// turn shows their contact.
	turn(c *Cards)
}

// Contact is the person of a card in the contacts. One that is gone has no card
// to open.
type Contact contactsapi.CardID

func (id Contact) find(ctx context.Context, c *Cards) (somebody, bool, error) {
	found, err := c.cfg.Book.Persons(ctx, []contactsapi.CardID{contactsapi.CardID(id)})
	if err != nil || len(found) == 0 {
		return somebody{}, false, err
	}
	s := found[0].Summary
	return somebody{s, contactsapi.Mailbox{Name: s.Name, Address: s.Email}, contact}, true, nil
}

func (id Contact) turn(c *Cards) {
	c.ask(func(ctx context.Context) error { return c.cfg.Window.Open(ctx, contactsapi.CardID(id), "") })
}

// Address is who has an address, whether or not the contacts know them.
type Address contactsapi.Mailbox

func (a Address) find(ctx context.Context, c *Cards) (somebody, bool, error) {
	known, err := c.known(ctx, []contactsapi.Mailbox{contactsapi.Mailbox(a)})
	return seen(contactsapi.Mailbox(a), known), true, err
}

func (a Address) turn(c *Cards) { c.turnTo(contactsapi.Mailbox(a)) }

// Rest says that the pointer came to over, which stands for who in the tree of
// from: their card opens there once it rested, as it does with Over.
func (c *Cards) Rest(from widget.Widget, over widget.Boundser, who Who) {
	if c.floating != nil && c.of == who && c.floating.Showing() {
		c.asked++
		c.floating.Rest(over)
		return
	}
	c.Leave()
	c.float(from, who, func(card *widget.FloatingCard, _ widget.Widget) { card.Rest(over) })
}

// Leave says that the pointer left what it rested on.
func (c *Cards) Leave() {
	c.asked++
	if c.floating != nil {
		c.floating.Leave()
	}
}

// Open opens the card of who beside over at once, with the keyboard in it, until
// Escape closes it.
func (c *Cards) Open(from widget.Widget, over widget.Boundser, who Who) {
	c.Close()
	c.float(from, who, func(card *widget.FloatingCard, first widget.Widget) { card.Open(over, first) })
}

// Close closes the card that Rest or Open opened, or is about to.
func (c *Cards) Close() {
	c.asked++
	if c.floating != nil {
		c.floating.Close()
	}
}

// float hands then the card of who, with the first of its buttons, once the
// contacts said who that is, unless another was asked for by then.
func (c *Cards) float(from widget.Widget, who Who, then func(card *widget.FloatingCard, first widget.Widget)) {
	type answer struct {
		p     somebody
		there bool
	}
	turn := c.asked
	offloop.Call(c.cfg.Life, c.cfg.Host, dbusx.AnswerTimeout, func(ctx context.Context) (answer, error) {
		p, there, err := who.find(ctx, c)
		return answer{p, there}, err
	}, func(a answer, err error) {
		if err != nil && !errors.Is(err, dbusx.ErrNotRunning) {
			c.cfg.Log.Printf("who somebody is: %v", err)
		}
		if turn != c.asked || !a.there {
			return
		}
		if c.floating != nil {
			c.floating.Close()
		}
		content := c.newBox()
		first := c.one(content, a.p, func() { who.turn(c) }, c.Close)
		c.floating, c.of = widget.NewFloatingCard(from, content), who
		then(c.floating, first)
	})
}
