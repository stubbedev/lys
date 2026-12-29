package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/meeting"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/widget"
)

// picked are the people that an action is about: those selected in the list, or
// the one on the page.
func (c *Client) picked() []contactsapi.CardID { return c.page.people() }

func (c *Client) pickedText(one, many string) string {
	ids := c.picked()
	if len(ids) == 1 {
		return locale.T().Get(one)
	}
	return locale.T().Get(many, i18n.Int("count", int64(len(ids))))
}

// mailbox is somebody as a mail names them.
func mailbox(name, address string) string {
	return mailto.Format([]mailapi.Address{{Name: name, Addr: address}})
}

// written goes on with the people that are picked, those on the page as it has
// them.
func (c *Client) written(then func([]contactsapi.Person)) {
	if d := c.page.card(); d != nil {
		then([]contactsapi.Person{d.person})
		return
	}
	ids := c.picked()
	ask(c, func(ctx context.Context) ([]contactsapi.Person, error) {
		var all []contactsapi.Person
		for some := range slices.Chunk(ids, contactsapi.MaxPeople) {
			people, err := c.cfg.Service.Persons(ctx, some)
			if err != nil {
				return nil, err
			}
			all = append(all, people...)
		}
		return all, nil
	}, func(all []contactsapi.Person, err error) {
		if err != nil {
			c.failed(reason(err), err, func() { c.written(then) })
			return
		}
		then(all)
	})
}

// write begins a mail to the people that are picked, each at the address to use
// first.
func (c *Client) write() {
	c.written(func(all []contactsapi.Person) {
		var to []string
		for _, p := range all {
			if on := mailboxes(p); len(on) > 0 {
				to = append(to, mailbox(p.Name, on[0]))
			}
		}
		c.compose(to)
	})
}

func (c *Client) compose(to []string) {
	if len(to) == 0 {
		c.cfg.Host.Toast(locale.T().Get("contacts-no-address"), nil)
		return
	}
	c.elsewhere(func(ctx context.Context) error {
		return c.cfg.Around.MailWindow.Compose(ctx, mailapi.NewMessage{To: to}, "")
	})
}

// invite begins an event with the people that are picked.
func (c *Client) invite() {
	c.written(func(all []contactsapi.Person) {
		var guests []calendarapi.Person
		for _, p := range all {
			if on := mailboxes(p); len(on) > 0 {
				guests = append(guests, calendarapi.Person{Name: p.Name, Address: on[0]})
			}
		}
		if len(guests) == 0 {
			c.cfg.Host.Toast(locale.T().Get("contacts-no-address"), nil)
			return
		}
		c.elsewhere(func(ctx context.Context) error {
			return c.cfg.Around.EventWindow.NewEvent(ctx, calendarapi.Draft{People: guests}, "")
		})
	})
}

// doableOf is what a person has of a kind that there is something to do with.
func doableOf(k *kind, p contactsapi.Person) []said {
	return slices.DeleteFunc(saidOf(k, p.Cards), func(s said) bool { return !k.doable(s.detail) })
}

// call calls the person on the page, whose number is chosen where there are
// several.
func (c *Client) call(at widget.Widget) {
	d := c.page.card()
	if d == nil {
		return
	}
	numbers := doableOf(phoneKind, d.person)
	if len(numbers) == 1 {
		c.does(phoneKind, numbers[0].detail)
		return
	}
	items := make([]widget.MenuItem, len(numbers))
	for i, n := range numbers {
		items[i] = widget.MenuItem{Label: i18n.Detail(n.parts[0], phoneKind.purposeName(n.purpose)), OnClick: func() { c.does(phoneKind, n.detail) }}
	}
	c.menuAt(c.page.at(at), items)
}

// room is the meeting room that a person has a link to, "" for none.
func room(p contactsapi.Person) string {
	for _, s := range saidOf(linkKind, p.Cards) {
		if call := meeting.Of(s.parts[0]); call.URL != "" {
			return call.URL
		}
	}
	return ""
}

func (c *Client) video() {
	if d := c.page.card(); d != nil {
		c.cfg.Host.OpenURI(room(d.person))
	}
}

// does does what there is to do with a detail.
func (c *Client) does(k *kind, d detail) {
	if k == emailKind {
		name := ""
		if on := c.page.card(); on != nil {
			name = on.person.Name
		}
		c.compose([]string{mailbox(name, d.parts[0])})
		return
	}
	c.cfg.Host.OpenURI(k.opens(d.parts))
}

func (c *Client) delete() {
	ids := c.picked()
	if len(ids) == 0 {
		return
	}
	text := c.pickedText("contacts-deleted", "contacts-deleted-many")
	c.list.leave()
	c.change(text, func(ctx context.Context) (contactsapi.Token, error) { return c.cfg.Service.DeletePeople(ctx, ids) }, nothing)
}

func (c *Client) deleteCard(id contactsapi.CardID) {
	c.change(locale.T().Get("contacts-card-deleted"), func(ctx context.Context) (contactsapi.Token, error) { return c.cfg.Service.DeleteCard(ctx, id) }, nothing)
}

func (c *Client) moveCard(id contactsapi.CardID, to contactsapi.Book) {
	c.change(locale.T().Get("contacts-card-moved", i18n.Str("book", to.Name)), func(ctx context.Context) (contactsapi.Token, error) {
		moved, err := c.cfg.Service.MoveCard(ctx, id, to.ID)
		return moved.Undo, err
	}, nothing)
}

// part has a card be of a person of its own again.
func (c *Client) part(id contactsapi.CardID) {
	c.change(locale.T().Get("contacts-parted"), func(ctx context.Context) (contactsapi.Token, error) { return c.cfg.Service.Part(ctx, id) }, nothing)
}

// join has the people that are picked be one.
func (c *Client) join() {
	ids := c.picked()
	if len(ids) < 2 {
		return
	}
	c.change(locale.T().Get("contacts-joined"), func(ctx context.Context) (contactsapi.Token, error) { return c.cfg.Service.Join(ctx, ids) }, func() {
		c.page.open(ids[0])
	})
}

func (c *Client) keepApart(a, b contactsapi.CardID) {
	c.list.leave()
	c.change(locale.T().Get("contacts-kept-apart"), func(ctx context.Context) (contactsapi.Token, error) { return c.cfg.Service.KeepApart(ctx, a, b) }, nothing)
}

func (c *Client) settle(id int64) {
	ask(c, func(ctx context.Context) (struct{}, error) { return struct{}{}, c.cfg.Service.Settle(ctx, id) }, func(_ struct{}, err error) {
		if err != nil {
			c.failed(reason(err), err, func() { c.settle(id) })
			return
		}
		c.Changed()
	})
}

// sync has the address books looked at now.
func (c *Client) sync() {
	c.Changed()
	ask(c, func(ctx context.Context) (struct{}, error) { return struct{}{}, c.cfg.Service.Sync(ctx) }, func(_ struct{}, err error) {
		if err != nil {
			c.failed(locale.T().Get("contacts-sync-failed"), err, c.sync)
		}
	})
}
