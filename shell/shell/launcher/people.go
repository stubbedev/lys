package launcher

import (
	"context"
	"log"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// People is what the card of somebody the search finds asks, and what it turns
// to once the panel has gone.
type People struct {
	Book personcard.Book
	// Open shows a contact, and New begins one for somebody new.
	Open func(id contactsapi.CardID)
	New  func(who contactsapi.Mailbox)
	// Write begins a mail to somebody; nil offers none.
	Write func(who contactsapi.Mailbox)
}

// people are the cards over the rows of people, nil cards for a shell without
// contacts.
type people struct {
	list  *searchList
	cards *personcard.Cards
	// row is where the last card is, and who whose it is.
	row int
	who personcard.Who
}

func newPeople(d Deps, spawn func(func()), scale float64, v *panelViews) *people {
	p := &people{list: v.list}
	if d.People == nil {
		return p
	}
	from := d.People()
	if from == nil {
		return p
	}
	leave := func(then func()) {
		if v.p != nil {
			v.p.finish(search.CloseThen{Run: then})
		}
	}
	cfg := personcard.Config{
		Font: d.Font, Scale: scale, Book: from.Book,
		Window: peopleWindow{from: from, leave: func(then func()) { d.Invoke(func() { leave(then) }) }},
		Host:   peopleHost{invoke: d.Invoke, spawn: spawn, v: v}, Life: context.Background(), Log: log.Default(),
	}
	if from.Write != nil {
		cfg.Write = func(who contactsapi.Mailbox) { leave(func() { from.Write(who) }) }
	}
	p.cards = personcard.New(cfg)
	return p
}

// whose is who a row's preview is of, nil for nobody a card can be of.
func (p *people) whose(of engine.Preview) personcard.Who {
	switch {
	case p.cards == nil || of.Person == nil:
		return nil
	case of.Person.Contact != "":
		return personcard.Contact(of.Person.Contact)
	}
	return personcard.Address(of.Person.Mailbox)
}

// open opens the card of who beside row with the keyboard in it.
func (p *people) open(row int, who personcard.Who) {
	if over, shown := p.list.bound[row]; shown {
		p.row, p.who = row, who
		p.cards.Open(p.list, over, who)
	}
}

// rest says that the pointer came to row, which of describes, or left it.
func (p *people) rest(row *searchRow, of engine.Preview, on bool) {
	who := p.whose(of)
	switch {
	case p.cards == nil:
	case on && who != nil:
		p.row, p.who = row.index, who
		p.cards.Rest(p.list, row, who)
	default:
		p.cards.Leave()
	}
}

// keep closes the card unless rows still have who it is of where it is.
func (p *people) keep(rows []search.Row) {
	if p.who == nil || p.row < len(rows) && rows[p.row].Entry != nil && p.whose(rows[p.row].Entry.Preview) == p.who {
		return
	}
	p.close()
}

func (p *people) close() {
	p.who = nil
	if p.cards != nil {
		p.cards.Close()
	}
}

// peopleWindow is the window of the contacts as the cards ask it: the panel
// leaves the screen first.
type peopleWindow struct {
	from  *People
	leave func(then func())
}

// Open implements personcard.Window.
func (w peopleWindow) Open(_ context.Context, id contactsapi.CardID, _ string) error {
	w.leave(func() { w.from.Open(id) })
	return nil
}

// New implements personcard.Window.
func (w peopleWindow) New(_ context.Context, who contactsapi.Mailbox, _ string) error {
	w.leave(func() { w.from.New(who) })
	return nil
}

// peopleHost is the panel as the cards see it.
type peopleHost struct {
	invoke, spawn func(func())
	v             *panelViews
}

// Invoke implements personcard.Host.
func (h peopleHost) Invoke(fn func()) { h.invoke(fn) }

// Spawn implements personcard.Host.
func (h peopleHost) Spawn(fn func()) { h.spawn(fn) }

// Toast implements personcard.Host: the footer says it, and undoes nothing.
func (h peopleHost) Toast(text string, _ func()) {
	if h.v.p != nil {
		panelSink{h.v.p}.Notice(text)
	}
}
